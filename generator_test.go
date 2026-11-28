package gawker

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func buildSandbox(t *testing.T) string {
	t.Helper()

	if runtime.GOOS != "linux" {
		t.Skip("sandbox uses Linux namespaces")
	}

	bin := filepath.Join(t.TempDir(), "sandbox")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/sandbox")
	cmd.Dir = "."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build sandbox: %v\n%s", err, out)
	}
	return bin
}

func TestSandboxTestsModeStillWorks(t *testing.T) {
	bin := buildSandbox(t)

	task := map[string]any{
		"job_id":   "job-tests",
		"language": "cpp",
		"code": `#include <iostream>
int main() {
    int n;
    std::cin >> n;
    std::cout << n + 1;
    return 0;
}
`,
		"tests": []map[string]string{
			{"input": "1", "expected": "2"},
		},
	}

	body, err := json.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin)
	cmd.Stdin = bytes.NewReader(body)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	if err != nil {
		t.Fatalf("run sandbox: %v\nstderr: %s", err, stderr.String())
	}

	var result struct {
		Error   string `json:"error"`
		Results []struct {
			Result bool `json:"result"`
		} `json:"results"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("decode result: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	if result.Error != "" {
		t.Fatalf("test mode error: %s", result.Error)
	}
	if len(result.Results) != 1 || !result.Results[0].Result {
		t.Fatalf("test mode did not pass: %+v", result.Results)
	}
}

func TestRunGeneratorCpp(t *testing.T) {
	old := SandboxBinary
	SandboxBinary = buildSandbox(t)
	t.Cleanup(func() { SandboxBinary = old })

	result, stderr, err := RunGenerator(&GeneratorTask{
		Mode:     "generate",
		JobID:    "job-wrapper",
		Language: "cpp",
		Code: `#include <iostream>
int main() {
    std::cout << "{\"input\":\"wrapper\",\"output\":\"5\"}";
    return 0;
}
`,
		TimeoutMS: 5000,
	})
	if err != nil {
		t.Fatalf("RunGenerator: %v\nstderr: %s", err, stderr)
	}
	if result.Error != "" {
		t.Fatalf("generator error: %s", result.Error)
	}
	if result.Stdout != `{"input":"wrapper","output":"5"}` {
		t.Fatalf("unexpected stdout: %q", result.Stdout)
	}
}

func TestSandboxGeneratorTimeout(t *testing.T) {
	bin := buildSandbox(t)

	task := map[string]any{
		"mode":       "generate",
		"job_id":     "job-timeout",
		"language":   "cpp",
		"code":       "int main() { for (;;) {} }",
		"stdin":      "",
		"timeout_ms": 250,
	}

	body, err := json.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin)
	cmd.Stdin = bytes.NewReader(body)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	if err != nil {
		t.Fatalf("run sandbox: %v\nstderr: %s", err, stderr.String())
	}

	var result struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("decode result: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	if !strings.Contains(result.Error, "time limit") {
		t.Fatalf("expected time limit error, got %q", result.Error)
	}
}

func TestSandboxGeneratorModePython(t *testing.T) {
	bin := buildSandbox(t)

	task := map[string]any{
		"mode":     "generate",
		"job_id":   "job-python",
		"language": "python",
		"code": `import json, sys
data = json.loads(sys.stdin.readline())
print(json.dumps({"input": "py", "output": "ok"}))`,
		"stdin":      `{"seed":1}`,
		"timeout_ms": 5000,
	}

	body, err := json.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin)
	cmd.Stdin = bytes.NewReader(body)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	if err != nil {
		t.Fatalf("run sandbox: %v\nstderr: %s", err, stderr.String())
	}

	var result struct {
		JobID  string `json:"job_id"`
		Stdout string `json:"stdout"`
		Stderr string `json:"stderr"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("decode result: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}

	if result.Error != "" {
		t.Fatalf("generator error: %s", result.Error)
	}
	if strings.TrimSpace(result.Stdout) != `{"input": "py", "output": "ok"}` {
		t.Fatalf("unexpected generator stdout: %q", result.Stdout)
	}
}

func TestSandboxGeneratorModeCpp(t *testing.T) {
	bin := buildSandbox(t)

	task := map[string]any{
		"mode":     "generate",
		"job_id":   "job-cpp",
		"language": "cpp",
		"code": `#include <iostream>
#include <string>
int main() {
    std::string seed;
    std::getline(std::cin, seed);
    std::cout << "{\"input\":\"seed\",\"output\":\"4\"}";
    return 0;
}
`,
		"stdin":      `{"seed":1}`,
		"timeout_ms": 5000,
	}

	body, err := json.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin)
	cmd.Stdin = bytes.NewReader(body)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	if err != nil {
		t.Fatalf("run sandbox: %v\nstderr: %s", err, stderr.String())
	}

	var result struct {
		JobID  string `json:"job_id"`
		Stdout string `json:"stdout"`
		Stderr string `json:"stderr"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("decode result: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}

	if result.Error != "" {
		t.Fatalf("generator error: %s", result.Error)
	}
	if result.Stdout != `{"input":"seed","output":"4"}` {
		t.Fatalf("unexpected generator stdout: %q", result.Stdout)
	}
}
