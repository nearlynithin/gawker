package gawker

import (
	"bytes"
	"encoding/json"
	"os/exec"
)

func RunSandbox(task *ExecuteTask) (JobResult, string, error) {
	cmd := exec.Command("./build/sandbox")

	data, err := json.Marshal(task)
	if err != nil {
		return JobResult{}, "", err
	}

	cmd.Stdin = bytes.NewReader(data)

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()

	var jobResult JobResult
	if stdout.Len() > 0 {
		if e := json.Unmarshal(stdout.Bytes(), &jobResult); e == nil {
			return jobResult, stderr.String(), nil
		}
	}

	return JobResult{}, stderr.String(), err
}
