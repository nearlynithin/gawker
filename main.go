package main

import (
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

func run(args ...string) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	must(cmd.Run())
}

func runSandbox() {
	must(syscall.Mount("", "/", "", syscall.MS_PRIVATE|syscall.MS_REC, ""))

	root := "/tmp/sandbox"
	os.RemoveAll(root)
	must(os.MkdirAll(root, 0755))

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

	data, _ := io.ReadAll(os.Stdin)
	os.WriteFile("hello.cpp", data, 0644)

	run("c++", "hello.cpp", "-o", "hello")
	run("./hello")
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
	userCode, err := os.ReadFile("test/hello.cpp")
	if err != nil {
		log.Fatalf("File not found")
	}
	cmd.Stdin = strings.NewReader(string(userCode))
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

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
