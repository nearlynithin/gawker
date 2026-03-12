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
	syscall.Setrlimit(syscall.RLIMIT_CPU, &syscall.Rlimit{Cur: 2, Max: 2})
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

func runSandbox() {
	setLimits()

	if err := syscall.Mount("", "/", "", syscall.MS_PRIVATE|syscall.MS_REC, ""); err != nil {
		log.Fatalf("mount private: %v", err)
	}

	root, err := os.MkdirTemp("/tmp", "sandbox-")
	if err != nil {
		log.Fatalf("mkdirtemp: %v", err)
	}
	defer func() {
	}()

	if err := syscall.Mount("tmpfs", root, "tmpfs", 0, ""); err != nil {
		log.Fatalf("mount tmpfs: %v", err)
	}

	for _, d := range []string{"usr", "usr/bin", "lib", "lib64", "bin", "proc", "sandbox", "dev"} {
		if err := os.MkdirAll(root+"/"+d, 0755); err != nil {
			log.Fatalf("mkdir %s: %v", d, err)
		}
	}

	for _, bind := range []string{"/usr", "/lib", "/lib64", "/bin", "/dev"} {
		if err := syscall.Mount(bind, root+bind, "", syscall.MS_BIND|syscall.MS_REC, ""); err != nil {
			log.Fatalf("bind mount %s: %v", bind, err)
		}
	}

	if err := syscall.Mount("proc", root+"/proc", "proc", 0, ""); err != nil {
		log.Fatalf("mount proc: %v", err)
	}

	if err := syscall.Chroot(root); err != nil {
		log.Fatalf("chroot: %v", err)
	}
	if err := syscall.Chdir("/sandbox"); err != nil {
		log.Fatalf("chdir: %v", err)
	}

	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		log.Fatalf("read stdin: %v", err)
	}

	var payload gawker.ExecuteTask
	if err := json.Unmarshal(data, &payload); err != nil {
		log.Fatalf("unmarshal task: %v", err)
	}

	// Write source file
	if err := os.WriteFile("main.cpp", []byte(payload.Code), 0644); err != nil {
		writeResult(gawker.JobResult{
			JobID: payload.JobID,
			Error: "failed to write source: " + err.Error(),
		})
	}

	var compileStderr bytes.Buffer
	compileCmd := exec.Command("c++", "main.cpp", "-o", "out")
	compileCmd.Stderr = &compileStderr
	if err := compileCmd.Run(); err != nil {
		msg := compileStderr.String()
		log.Printf("compilation failed | err: %v | stderr: %q", err, msg)
		writeResult(gawker.JobResult{
			JobID: payload.JobID,
			Error: "compilation error: " + err.Error() + " | " + msg,
		})
	}

	if err := os.Chmod("out", 0755); err != nil {
		writeResult(gawker.JobResult{
			JobID: payload.JobID,
			Error: "chmod failed: " + err.Error(),
		})
	}

	results := runTests(&payload)
	writeResult(gawker.JobResult{
		JobID:   payload.JobID,
		Results: results,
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
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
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
	prlimit(syscall.RLIMIT_CPU, 2, 2)
	prlimit(syscall.RLIMIT_FSIZE, 10*1024*1024, 10*1024*1024)

	return cmd.Wait()
}
