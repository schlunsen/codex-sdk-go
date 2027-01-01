package appserver

import (
	"encoding/json"
	"errors"
	"fmt"
)

// JSON-RPC error codes.
const (
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603
)

// ErrClosed is reported by a Client that was shut down with Close.
var ErrClosed = errors.New("appserver: client closed")

// RPCError is an error response, either received from the server or returned by
// a RequestHandler.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("codex app-server error %d: %s", e.Code, e.Message)
}

// ExitError is reported when the server process exits by itself.
type ExitError struct {
	// ExitCode is the process exit code, or -1 if a signal ended it.
	ExitCode int
	// Stderr is the end of the server's stderr when it failed during startup,
	// with recognizable credentials removed. It is empty after startup, when
	// stderr can include private data; use Options.Stderr to record it.
	Stderr string
	// Err is the underlying error from os/exec; nil if the exit code was 0.
	Err error
}

func (e *ExitError) Error() string {
	msg := fmt.Sprintf("codex app-server exited with code %d", e.ExitCode)
	if e.ExitCode < 0 && e.Err != nil {
		msg = "codex app-server exited: " + e.Err.Error()
	}
	if e.Stderr != "" {
		msg += ": " + e.Stderr
	}
	return msg
}

func (e *ExitError) Unwrap() error { return e.Err }

// writeError marks a failed write to the server's stdin.
type writeError struct{ err error }

func (e *writeError) Error() string { return "appserver: failed to write to server: " + e.err.Error() }
func (e *writeError) Unwrap() error { return e.err }
