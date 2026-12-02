// Package git provides safe, non-interactive wrappers around the git CLI.
package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/theroich/mosr/internal/errs"
)

// Result holds raw stdout/stderr from a git invocation.
type Result struct {
	Stdout []byte
	Stderr []byte
}

// Run executes git with explicit directory, optional extra environment variables, and optional stdin.
// GIT_TERMINAL_PROMPT=0 is always set so git never hangs waiting for interactive input inside the TUI.
func Run(ctx context.Context, dir string, extraEnv []string, stdin []byte, args ...string) (Result, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if len(extraEnv) > 0 {
		env = append(env, extraEnv...)
	}
	cmd.Env = env
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()},
			errs.Gitf(err, "git %s failed: %s", strings.Join(args, " "), msg)
	}
	return Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}, nil
}

// RunString executes git and returns trimmed stdout.
func RunString(ctx context.Context, dir string, extraEnv []string, args ...string) (string, error) {
	res, err := Run(ctx, dir, extraEnv, nil, args...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// FormatCommand formats a git command invocation for display.
func FormatCommand(args ...string) string {
	return fmt.Sprintf("git %s", strings.Join(args, " "))
}
