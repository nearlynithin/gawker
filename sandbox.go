package gawker

import (
	"bytes"
	"encoding/json"
	"log"
	"os/exec"
)

func RunSandbox(task *ExecuteTask) (string, string, error) {
	cmd := exec.Command("./build/sandbox")
	data, err := json.Marshal(task)
	if err != nil {
		log.Println(err)
	}

	cmd.Stdin = bytes.NewReader(data)

	var outBuffer bytes.Buffer
	var errorBuffer bytes.Buffer

	cmd.Stdout = &outBuffer
	cmd.Stderr = &errorBuffer

	err = cmd.Run()
	return outBuffer.String(), errorBuffer.String(), err
}
