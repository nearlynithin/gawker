package main

type ExecuteTask struct {
	JobID string `json:"job_id"`
	Code  string `json:"code"`
	Stdin string `json:"stdin"`
}
