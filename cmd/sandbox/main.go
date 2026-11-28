package main

import (
	"bytes"
	"context"
	"encoding/json"
	"gawker"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const maxGeneratorOutput = 1024 * 1024

func setLimits() {
	syscall.Setrlimit(syscall.RLIMIT_CPU, &syscall.Rlimit{Cur: 10, Max: 10})
	syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 10 * 1024 * 1024, Max: 10 * 1024 * 1024})
	syscall.Setrlimit(syscall.RLIMIT_NOFILE, &syscall.Rlimit{Cur: 64, Max: 64})
}

func writeResult(result gawker.JobResult) {
	json.NewEncoder(os.Stdout).Encode(result)
	os.Exit(0)
}

func writeGeneratorResult(result gawker.GeneratorResult) {
	json.NewEncoder(os.Stdout).Encode(result)
	os.Exit(0)
}

func must(err error, msg string) {
	if err != nil {
		log.Fatalf("%s: %v", msg, err)
	}
}

func runSandbox() {
	setLimits()

	must(syscall.Mount("", "/", "", syscall.MS_PRIVATE|syscall.MS_REC, ""), "mount private")

	root, err := os.MkdirTemp("/tmp", "sandbox-")
	must(err, "mkdirtemp")

	must(syscall.Mount("tmpfs", root, "tmpfs", 0, ""), "mount tmpfs")

	dirs := []string{"usr", "usr/bin", "lib", "lib64", "bin", "proc", "sandbox", "dev"}
	for _, d := range dirs {
		must(os.MkdirAll(root+"/"+d, 0755), "mkdir "+d)
	}

	for _, d := range []string{"/usr", "/lib", "/lib64", "/bin", "/dev"} {
		must(syscall.Mount(d, root+d, "", syscall.MS_BIND|syscall.MS_REC, ""), "bind "+d)
	}

	// /proc cannot be mounted when the sandbox runs inside another container.
	// Python and C++ generators do not need it.
	if err := syscall.Mount("proc", root+"/proc", "proc", 0, ""); err != nil {
		log.Printf("proc mount skipped: %v", err)
	}
	must(syscall.Chroot(root), "chroot")
	must(syscall.Chdir("/sandbox"), "chdir")

	data, err := io.ReadAll(os.Stdin)
	must(err, "read stdin")

	var header struct {
		Mode string `json:"mode"`
	}
	must(json.Unmarshal(data, &header), "unmarshal mode")

	if header.Mode == "generate" {
		var payload gawker.GeneratorTask
		must(json.Unmarshal(data, &payload), "unmarshal generator task")
		writeGeneratorResult(runGenerator(&payload))
	}

	var payload gawker.ExecuteTask
	must(json.Unmarshal(data, &payload), "unmarshal")
	runTestsTask(&payload)
}

func runTestsTask(payload *gawker.ExecuteTask) {
	must(os.WriteFile("main.cpp", []byte(payload.Code), 0644), "write source")

	var cerr bytes.Buffer
	compile := exec.Command("c++", "main.cpp", "-o", "out")
	compile.Stderr = &cerr

	if err := compile.Run(); err != nil {
		writeResult(gawker.JobResult{
			JobID: payload.JobID,
			Error: cerr.String(),
		})
	}

	must(os.Chmod("out", 0755), "chmod")

	writeResult(gawker.JobResult{
		JobID:   payload.JobID,
		Results: runTests(payload),
	})
}

func generatorTimeout(ms int) time.Duration {
	if ms <= 0 {
		return 5 * time.Second
	}
	if ms > 10000 {
		return 10 * time.Second
	}
	return time.Duration(ms) * time.Millisecond
}

func runGenerator(payload *gawker.GeneratorTask) gawker.GeneratorResult {
	result := gawker.GeneratorResult{JobID: payload.JobID}

	var program string
	var args []string

	switch payload.Language {
	case "cpp":
		must(os.WriteFile("main.cpp", []byte(payload.Code), 0644), "write source")

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		var cerr limitedBuffer
		cerr.limit = 64 * 1024
		compile := exec.CommandContext(ctx, "c++", "main.cpp", "-O2", "-o", "out")
		compile.Stderr = &cerr
		if err := compile.Run(); err != nil {
			if ctx.Err() == context.DeadlineExceeded {
				result.Error = "compile timed out"
			} else {
				result.Error = "compile error: " + err.Error() + ": " + cerr.String()
			}
			return result
		}
		must(os.Chmod("out", 0755), "chmod")
		program = "./out"
	case "python":
		must(os.WriteFile("main.py", []byte(payload.Code), 0644), "write source")
		program = "python3"
		args = []string{"main.py"}
	default:
		result.Error = "unsupported language: " + payload.Language
		return result
	}

	cmd := exec.Command(program, args...)
	cmd.Stdin = strings.NewReader(payload.Stdin)

	var stdout, stderr limitedBuffer
	stdout.limit = maxGeneratorOutput
	stderr.limit = maxGeneratorOutput
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := runWithLimitsTimeout(cmd, generatorTimeout(payload.TimeoutMS))
	result.Stdout = stdout.String()
	result.Stderr = stderr.String()

	if stdout.exceeded || stderr.exceeded {
		result.Error = "output limit exceeded"
	} else if err == context.DeadlineExceeded {
		result.Error = "time limit exceeded"
	} else if err != nil {
		result.Error = "runtime error: " + err.Error()
	}

	return result
}

func runTests(p *gawker.ExecuteTask) []gawker.TestResult {
	results := []gawker.TestResult{}
	for i, test := range p.Tests {
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		cmd := exec.CommandContext(ctx, "./out")
		cmd.Stdin = bytes.NewReader([]byte(test.Input))
		cmd.SysProcAttr = &syscall.SysProcAttr{
			Pdeathsig: syscall.SIGKILL,
		}

		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		err := runWithLimits(cmd)
		cancel()

		r := gawker.TestResult{
			Test:   i,
			Stdout: stdout.String(),
			Stderr: stderr.String(),
			Result: strings.TrimSpace(stdout.String()) == strings.TrimSpace(test.Expected),
		}

		if ctx.Err() == context.DeadlineExceeded {
			r.Error = "time limit exceeded"
		} else if stderr.Len() > 0 {
			r.Error = "runtime error: " + stderr.String()
		} else if err != nil {
			r.Error = "runtime error: " + err.Error()
		}

		log.Printf("test %d | stdout: %q | expected: %q | pass: %v", i, stdout.String(), test.Expected, r.Result)
		results = append(results, r)
	}
	return results
}

func runWithLimits(cmd *exec.Cmd) error {
	return runWithLimitsTimeout(cmd, time.Second)
}

func runWithLimitsTimeout(cmd *exec.Cmd, timeout time.Duration) error {
	if err := cmd.Start(); err != nil {
		return err
	}

	pid := cmd.Process.Pid

	prlimit := func(resource int, cur, max uint64) {
		rlim := syscall.Rlimit{Cur: cur, Max: max}
		syscall.Syscall6(302, uintptr(pid), uintptr(resource), uintptr(unsafe.Pointer(&rlim)), 0, 0, 0)
	}

	cpuSeconds := uint64(timeout / time.Second)
	if timeout%time.Second != 0 {
		cpuSeconds++
	}
	if cpuSeconds == 0 {
		cpuSeconds = 1
	}

	prlimit(syscall.RLIMIT_AS, 256*1024*1024, 256*1024*1024)
	prlimit(syscall.RLIMIT_CPU, cpuSeconds, cpuSeconds)
	prlimit(syscall.RLIMIT_FSIZE, 10*1024*1024, 10*1024*1024)

	done := make(chan error, 1)

	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		return err

	case <-time.After(timeout):
		syscall.Kill(-pid, syscall.SIGKILL)
		return context.DeadlineExceeded
	}
}

type limitedBuffer struct {
	bytes.Buffer
	limit    int
	exceeded bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.limit <= 0 {
		return b.Buffer.Write(p)
	}

	remaining := b.limit - b.Len()
	if remaining <= 0 {
		b.exceeded = true
		return len(p), nil
	}
	if len(p) > remaining {
		_, _ = b.Buffer.Write(p[:remaining])
		b.exceeded = true
		return len(p), nil
	}
	return b.Buffer.Write(p)
}

func main() {
	if os.Getenv("SANDBOX") == "1" {
		runSandbox()
		return
	}

	cmd := exec.Command("/proc/self/exe")
	cmd.Env = append(os.Environ(), "SANDBOX=1")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWNS |
			syscall.CLONE_NEWPID |
			syscall.CLONE_NEWUSER |
			syscall.CLONE_NEWNET,
		UidMappings: []syscall.SysProcIDMap{
			{ContainerID: 0, HostID: os.Getuid(), Size: 1},
		},
		GidMappings: []syscall.SysProcIDMap{
			{ContainerID: 0, HostID: os.Getgid(), Size: 1},
		},
		GidMappingsEnableSetgroups: false,
	}
	if err := cmd.Run(); err != nil {
		log.Printf("sandbox process error: %v", err)
	}
}
