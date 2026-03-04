package wire

type Request struct {
	Args    []string `json:"args"`
	Cwd     string   `json:"cwd"`
	Timeout int      `json:"timeout"` // seconds, 0 → default 60
}

type Response struct {
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	ExitCode int    `json:"exitCode"`
}
