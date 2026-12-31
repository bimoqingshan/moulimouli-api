// Package runner defines the private, single-invocation protocol between
// the cloud API and the workspace script process.
package runner

import "time"

const (
	Timeout     = 5 * time.Second
	OutputLimit = 64 << 10
)

type Request struct {
	Path   string            `json:"path"`
	Source string            `json:"source"`
	Stdin  string            `json:"stdin"`
	Files  map[string]string `json:"files"`
}

type Result struct {
	Status    string `json:"status"`
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr"`
	Truncated bool   `json:"truncated"`
}
