package gawker

import (
	"bytes"
	"encoding/json"
	"os/exec"
)

var SandboxBinary = "./build/sandbox"

func RunSandbox(task *ExecuteTask) (JobResult, string, error) {
	data, err := json.Marshal(task)
	if err != nil {
		return JobResult{}, "", err
	}

	stdout, stderr, err := runSandboxBinary(data)

	var jobResult JobResult
	if stdout.Len() > 0 {
		if e := json.Unmarshal(stdout.Bytes(), &jobResult); e == nil {
			return jobResult, stderr, nil
		}
	}

	return JobResult{}, stderr, err
}

func RunGenerator(task *GeneratorTask) (GeneratorResult, string, error) {
	data, err := json.Marshal(task)
	if err != nil {
		return GeneratorResult{}, "", err
	}

	stdout, stderr, err := runSandboxBinary(data)

	var result GeneratorResult
	if stdout.Len() > 0 {
		if e := json.Unmarshal(stdout.Bytes(), &result); e == nil {
			return result, stderr, nil
		}
	}

	return GeneratorResult{}, stderr, err
}

func runSandboxBinary(data []byte) (bytes.Buffer, string, error) {
	cmd := exec.Command(SandboxBinary)
	cmd.Stdin = bytes.NewReader(data)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	return stdout, stderr.String(), err
}
