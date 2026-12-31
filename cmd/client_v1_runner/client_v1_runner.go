// Command client_v1_runner runs one workspace module and exits. Only the
// logical files in the request are visible to the module.
package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MoeForge/moejs"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/internal/client_v1_runner"
)

func main() {
	const maxInput = 4 << 20
	body, err := io.ReadAll(io.LimitReader(os.Stdin, maxInput+1))
	var req runner.Request
	if err != nil || len(body) > maxInput || !utf8.Valid(body) || common.Unmarshal(body, &req) != nil {
		os.Exit(1)
	}
	data, err := common.Marshal(run(req))
	if err != nil {
		os.Exit(1)
	}
	if _, err := os.Stdout.Write(data); err != nil {
		os.Exit(1)
	}
}

type console struct {
	stdout, stderr strings.Builder
	truncated      bool
}

func (c *console) write(dst *strings.Builder, text string) {
	if c.truncated {
		return
	}
	remaining := runner.OutputLimit - c.stdout.Len() - c.stderr.Len()
	if len(text) > remaining {
		for remaining > 0 && !utf8.RuneStart(text[remaining]) {
			remaining--
		}
		text = text[:remaining]
		c.truncated = true
	}
	dst.WriteString(text)
}

func (c *console) printer(dst *strings.Builder) moejs.NativeFunc {
	return func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		for i, arg := range args {
			if c.truncated {
				break
			}
			if i > 0 {
				c.write(dst, " ")
			}
			// Value.String never invokes a user-defined getter or conversion.
			c.write(dst, arg.String())
		}
		c.write(dst, "\n")
		return moejs.Undefined(), nil
	}
}

func (c *console) install(rt *moejs.Runtime, req runner.Request) error {
	stdout, stderr := c.printer(&c.stdout), c.printer(&c.stderr)
	if err := rt.SetGlobal("console", map[string]any{
		"log": stdout, "info": stdout, "warn": stderr, "error": stderr,
	}); err != nil {
		return err
	}
	if err := rt.SetGlobal("stdin", req.Stdin); err != nil {
		return err
	}
	if req.Files == nil {
		req.Files = map[string]string{}
	}
	if err := rt.SetGlobal("files", req.Files); err != nil {
		return err
	}
	// The fixed bootstrap contains no request text. Null prototype keeps
	// absent paths (including "constructor") distinct from file contents.
	setup, err := moejs.CompileScript("workspace", `
		Object.setPrototypeOf(files, null);
		Object.freeze(files);
		Object.defineProperty(globalThis, "files", { writable: false, configurable: false });
	`)
	if err != nil {
		return err
	}
	_, err = rt.RunScript(setup)
	return err
}

func (c *console) failure(err error) string {
	var syntax *moejs.SyntaxError
	var exception *moejs.Exception
	var internal *moejs.InternalError
	switch {
	case errors.As(err, &internal):
		return "runtime_error"
	case errors.Is(err, moejs.ErrMemoryLimit):
		return "memory_limit"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &syntax):
		c.write(&c.stderr, syntax.Error()+"\n")
		return "compile_error"
	case errors.As(err, &exception):
		c.write(&c.stderr, exception.Error()+"\n")
	case errors.Is(err, moejs.ErrModulePending):
		c.write(&c.stderr, "Unresolved top-level await\n")
	}
	return "runtime_error"
}

func (c *console) execute(req runner.Request) string {
	ctx, cancel := context.WithTimeout(context.Background(), runner.Timeout)
	defer cancel()
	ext := strings.ToLower(path.Ext(req.Path))
	if ext != ".js" && ext != ".ts" {
		c.write(&c.stderr, "Expected a .js or .ts module\n")
		return "compile_error"
	}
	module, err := moejs.CompileWith(req.Path, req.Source, moejs.CompileOptions{TypeScript: ext == ".ts", Context: ctx})
	if err != nil {
		return c.failure(err)
	}
	if len(module.Requests()) != 0 {
		c.write(&c.stderr, req.Path+": SyntaxError: Module imports are not supported\n")
		return "compile_error"
	}
	rt := moejs.NewRuntime(moejs.Options{DisableDynamicCode: true, MemoryLimit: 16 << 20, TimeZone: time.UTC})
	stop := context.AfterFunc(ctx, func() { rt.Interrupt(ctx.Err()) })
	defer stop()
	if err := c.install(rt, req); err != nil {
		return c.failure(err)
	}
	// Load drains the module's microtasks. Keep at most one rejection for
	// diagnostics, counting it against the runtime heap until handled.
	pending := 0
	latest := moejs.Undefined()
	rt.AddLiveRoots(func(add func(moejs.Value)) { add(latest) })
	rt.SetPromiseRejectionTracker(func(p moejs.Value, op moejs.PromiseRejectionOperation) {
		if op == moejs.PromiseRejectionReject {
			pending++
			latest = p
		} else {
			pending--
			if latest.IsObject() && latest.AsObject() == p.AsObject() {
				latest = moejs.Undefined()
			}
		}
	})
	if err := rt.Load(module); err != nil {
		return c.failure(err)
	}
	if pending > 0 {
		c.write(&c.stderr, "Unhandled promise rejection")
		if state, reason, ok := moejs.PromiseResult(latest); ok && state == moejs.PromiseRejected {
			c.write(&c.stderr, ": ")
			return c.failure(&moejs.Exception{Value: reason})
		}
		c.write(&c.stderr, "\n")
		return "runtime_error"
	}
	return "ok"
}

func run(req runner.Request) (result runner.Result) {
	var c console
	defer func() {
		if recover() != nil {
			result.Status = "runtime_error"
		}
		result.Stdout = c.stdout.String()
		result.Stderr = c.stderr.String()
		result.Truncated = c.truncated
	}()
	result.Status = c.execute(req)
	return result
}
