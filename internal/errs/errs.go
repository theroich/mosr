// Package errs defines structured CLI error types and exit codes.
package errs

import (
	"errors"
	"fmt"
	"strings"
)

const (
	// ExitOK indicates successful completion.
	ExitOK = 0
	// ExitError indicates general operational failures.
	ExitError = 1
	// ExitUsage indicates invalid arguments or input configuration.
	ExitUsage = 2
	// ExitConflict indicates a resource/ref conflict or pending changes.
	ExitConflict = 3
	// ExitGit indicates a Git or transport failure.
	ExitGit = 4
)

// CLIError represents an actionable error mapped to a deterministic CLI exit code.
type CLIError struct {
	Code     int
	Message  string
	Resource string
	Action   string
	Cause    error
}

// Error formats the CLI error including resource and suggested action when present.
func (e *CLIError) Error() string {
	var b strings.Builder
	b.WriteString(e.Message)
	if e.Resource != "" {
		fmt.Fprintf(&b, " (resource: %s)", e.Resource)
	}
	if e.Action != "" {
		fmt.Fprintf(&b, ". Action: %s", e.Action)
	}
	if e.Cause != nil {
		fmt.Fprintf(&b, ": %v", e.Cause)
	}
	return b.String()
}

// Unwrap returns the underlying cause, if any.
func (e *CLIError) Unwrap() error {
	return e.Cause
}

// ExitCode extracts the exit code for any error.
func ExitCode(err error) int {
	if err == nil {
		return ExitOK
	}
	var ce *CLIError
	if errors.As(err, &ce) && ce.Code != 0 {
		return ce.Code
	}
	return ExitError
}

// Usagef constructs an invalid-input error (exit code 2).
func Usagef(format string, args ...any) *CLIError {
	return &CLIError{Code: ExitUsage, Message: fmt.Sprintf(format, args...)}
}

// Conflictf constructs a conflict or pending-changes error (exit code 3).
func Conflictf(resource, action, format string, args ...any) *CLIError {
	return &CLIError{
		Code:     ExitConflict,
		Resource: resource,
		Action:   action,
		Message:  fmt.Sprintf(format, args...),
	}
}

// Gitf constructs a Git or transport error (exit code 4).
func Gitf(cause error, format string, args ...any) *CLIError {
	return &CLIError{
		Code:    ExitGit,
		Message: fmt.Sprintf(format, args...),
		Cause:   cause,
	}
}

// Opf constructs a general operational error (exit code 1).
func Opf(resource, action string, cause error, format string, args ...any) *CLIError {
	return &CLIError{
		Code:     ExitError,
		Resource: resource,
		Action:   action,
		Message:  fmt.Sprintf(format, args...),
		Cause:    cause,
	}
}
