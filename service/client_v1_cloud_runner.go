package service

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/internal/client_v1_runner"
)

var (
	ErrCloudRunBusy        = errors.New("workspace runner busy")
	ErrCloudRunUnavailable = errors.New("workspace runner unavailable")
	ErrCloudRunFailed      = errors.New("workspace runner failed")
)

var cloudRunSlots = struct {
	sync.Mutex
	active map[int]bool
}{active: make(map[int]bool)}

func claimCloudRun(userID int) bool {
	cloudRunSlots.Lock()
	defer cloudRunSlots.Unlock()
	if len(cloudRunSlots.active) >= 4 || cloudRunSlots.active[userID] {
		return false
	}
	cloudRunSlots.active[userID] = true
	return true
}

func releaseCloudRun(userID int) {
	cloudRunSlots.Lock()
	defer cloudRunSlots.Unlock()
	delete(cloudRunSlots.active, userID)
}

// Only the operator selects this local executable. Never resolve a command
// relative to the workspace or search the service's PATH.
func cloudRunnerPath() string {
	path := os.Getenv("CLIENT_V1_WORKSPACE_RUNNER")
	if !filepath.IsAbs(path) {
		return ""
	}
	bin, err := exec.LookPath(path)
	if err != nil {
		return ""
	}
	return bin
}

func ClientCloudRunnerEnabled() bool { return cloudRunnerPath() != "" }

// JSON can expand one byte of console output to a six-byte escape.
type cloudRunResponse struct{ data bytes.Buffer }

func (r *cloudRunResponse) Write(p []byte) (int, error) {
	if len(p) > 512<<10-r.data.Len() {
		return 0, ErrCloudRunFailed
	}
	return r.data.Write(p)
}

func (r *cloudRunResponse) result() (runner.Result, error) {
	var reply runner.Result
	raw := r.data.Bytes()
	if !utf8.Valid(raw) || common.Unmarshal(raw, &reply) != nil || len(reply.Stdout)+len(reply.Stderr) > runner.OutputLimit {
		return runner.Result{}, ErrCloudRunFailed
	}
	switch reply.Status {
	case "ok", "compile_error", "runtime_error", "memory_limit", "timeout":
		return reply, nil
	default:
		return runner.Result{}, ErrCloudRunFailed
	}
}

func ExecuteClientCloudScript(ctx context.Context, userID int, input runner.Request) (runner.Result, error) {
	path := cloudRunnerPath()
	if path == "" {
		return runner.Result{}, ErrCloudRunUnavailable
	}
	if !claimCloudRun(userID) {
		return runner.Result{}, ErrCloudRunBusy
	}
	defer releaseCloudRun(userID)
	payload, err := common.Marshal(input)
	if err != nil {
		return runner.Result{}, ErrCloudRunFailed
	}
	dir, err := os.MkdirTemp("", "mouli-run-*")
	if err != nil {
		return runner.Result{}, ErrCloudRunUnavailable
	}
	defer os.RemoveAll(dir)
	// The worker interrupts JavaScript at five seconds. Allow one second for
	// startup and structured diagnostics, then reap even an unresponsive worker.
	runCtx, cancel := context.WithTimeout(ctx, runner.Timeout+time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, path)
	cmd.Dir = dir
	cmd.Env = []string{"GOMAXPROCS=1", "GOMEMLIMIT=64MiB", "GOTRACEBACK=none"}
	cmd.Stdin = bytes.NewReader(payload)
	var response cloudRunResponse
	cmd.Stdout = &response
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return runner.Result{}, ctx.Err()
		}
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return runner.Result{Status: "timeout"}, nil
		}
		if cmd.Process == nil {
			return runner.Result{}, ErrCloudRunUnavailable
		}
		return runner.Result{}, ErrCloudRunFailed
	}
	return response.result()
}
