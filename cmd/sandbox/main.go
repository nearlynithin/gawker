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

func setLimits() {
	syscall.Setrlimit(syscall.RLIMIT_CPU, &syscall.Rlimit{Cur: 1, Max: 1})
	syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 10 * 1024 * 1024, Max: 10 * 1024 * 1024})
	syscall.Setrlimit(syscall.RLIMIT_NOFILE, &syscall.Rlimit{Cur: 64, Max: 64})
}

func run(args ...string) error {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func writeResult(result gawker.JobResult) {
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

	must(syscall.Mount("proc", root+"/proc", "proc", 0, ""), "mount proc")
	must(syscall.Chroot(root), "chroot")
	must(syscall.Chdir("/sandbox"), "chdir")

	data, err := io.ReadAll(os.Stdin)
	must(err, "read stdin")

	var payload gawker.ExecuteTask
	must(json.Unmarshal(data, &payload), "unmarshal")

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
		Results: runTests(&payload),
	})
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
	if err := cmd.Start(); err != nil {
		return err
	}

	pid := cmd.Process.Pid

	prlimit := func(resource int, cur, max uint64) {
		rlim := syscall.Rlimit{Cur: cur, Max: max}
		syscall.Syscall6(302, uintptr(pid), uintptr(resource), uintptr(unsafe.Pointer(&rlim)), 0, 0, 0)
	}

	prlimit(syscall.RLIMIT_AS, 256*1024*1024, 256*1024*1024)
	prlimit(syscall.RLIMIT_CPU, 1, 1)
	prlimit(syscall.RLIMIT_FSIZE, 10*1024*1024, 10*1024*1024)

	done := make(chan error, 1)

	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		return err

	case <-time.After(1 * time.Second):
		syscall.Kill(-pid, syscall.SIGKILL)
		return context.DeadlineExceeded
	}
}
