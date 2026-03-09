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
	"syscall"
	"time"
	"unsafe"
)

func setLimits() {
	syscall.Setrlimit(syscall.RLIMIT_CPU, &syscall.Rlimit{
		Cur: 2,
		Max: 2,
	})
	syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{
		Cur: 10 * 1024 * 1024,
		Max: 10 * 1024 * 1024,
	})
	syscall.Setrlimit(syscall.RLIMIT_NOFILE, &syscall.Rlimit{
		Cur: 64,
		Max: 64,
	})
}

func run(args ...string) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	must(cmd.Run())
}

func runSandbox() {
	setLimits()

	must(syscall.Mount("", "/", "", syscall.MS_PRIVATE|syscall.MS_REC, ""))

	root, err := os.MkdirTemp("/tmp", "sandbox-")
	must(err)
	defer func() {
		syscall.Unmount(root, 0)
		os.RemoveAll(root)
	}()

	must(syscall.Mount("tmpfs", root, "tmpfs", 0, ""))

	dirs := []string{"usr", "lib", "lib64", "bin", "proc"}
	for _, d := range dirs {
		must(os.MkdirAll(root+"/"+d, 0755))
	}

	// making sandox dir for code
	os.MkdirAll(root+"/sandbox", 0755)

	must(syscall.Mount("/usr", root+"/usr", "", syscall.MS_BIND|syscall.MS_REC, ""))
	must(syscall.Mount("/lib", root+"/lib", "", syscall.MS_BIND|syscall.MS_REC, ""))
	must(syscall.Mount("/lib64", root+"/lib64", "", syscall.MS_BIND|syscall.MS_REC, ""))
	must(syscall.Mount("/bin", root+"/bin", "", syscall.MS_BIND|syscall.MS_REC, ""))

	must(syscall.Mount("proc", root+"/proc", "proc", 0, ""))

	must(syscall.Chroot(root))
	must(syscall.Chdir("/sandbox"))

	data, err := io.ReadAll(os.Stdin)
	must(err)

	var payload gawker.ExecuteTask
	must(json.Unmarshal(data, &payload))

	// write code to file
	// TODO: handle different file formats
	must(os.WriteFile("main.cpp", []byte(payload.Code), 0644))

	// compile code
	run("c++", "main.cpp", "-o", "out")
	must(err)
	must(os.Chmod("out", 0755))

	// run Code with given test cases
	runTests(payload.Tests)
}

func main() {
	// child process
	if os.Getenv("SANDBOX") == "1" {
		runSandbox()
		return
	}

	// parent process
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
	must(cmd.Run())
}

func runTests(tests []string) {
	for i, test := range tests {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		cmd := exec.CommandContext(ctx, "./out")
		cmd.Stdin = bytes.NewReader([]byte(test))
		cmd.SysProcAttr = &syscall.SysProcAttr{
			Pdeathsig: syscall.SIGKILL,
		}

		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		// Set limits on child after fork but before exec
		cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL

		err := runWithLimits(cmd)
		cancel()

		log.Println("test:", i)
		log.Println("stdout:", stdout.String())
		log.Println("stderr:", stderr.String())
		if err != nil {
			log.Println("error:", err)
		}
	}
}

func runWithLimits(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}

	pid := cmd.Process.Pid

	prlimit := func(resource int, cur, max uint64) {
		rlim := syscall.Rlimit{Cur: cur, Max: max}
		syscall.Syscall6(
			302, // SYS_PRLIMIT64
			uintptr(pid),
			uintptr(resource),
			uintptr(unsafe.Pointer(&rlim)),
			0, 0, 0,
		)
	}

	prlimit(syscall.RLIMIT_AS, 256*1024*1024, 256*1024*1024)
	prlimit(syscall.RLIMIT_CPU, 2, 2)
	prlimit(syscall.RLIMIT_FSIZE, 10*1024*1024, 10*1024*1024)

	return cmd.Wait()
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
