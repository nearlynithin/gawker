package gawker

type ExecuteTask struct {
	Language string   `json:"language"`
	JobID    string   `json:"job_id"`
	Code     string   `json:"code"`
	Tests    []string `json:"tests"`
}
