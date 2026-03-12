package gawker

type ExecuteTask struct {
	Language string     `json:"language"`
	JobID    string     `json:"job_id"`
	Code     string     `json:"code"`
	Tests    []TestCase `json:"tests"`
}

type TestCase struct {
	Input    string `json:"input"`
	Expected string `json:"expected"`
}

type TestResult struct {
	Test   int    `json:"test"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
	Error  string `json:"error"`
	Result bool   `json:"result"`
}

type JobResult struct {
	JobID   string       `json:"job_id"`
	Results []TestResult `json:"results"`
	Error   string       `json:"error"`
}
