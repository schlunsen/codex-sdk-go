// Package appserver is a client for `codex app-server`, the bidirectional
// JSON-RPC protocol behind Codex's own clients.
//
// Unlike the codex package, which runs one `codex exec` process per turn, a
// Client keeps one process running. That allows steering and interrupting a
// turn, streaming text deltas and answering the server's approval requests.
//
// This package handles the process, the handshake and message routing. Method
// parameters and results are plain JSON values: pass any type that marshals to
// the shape the method expects. To list the methods and types of an installed
// CLI, run `codex app-server generate-json-schema --out DIR`.
//
//	client, err := appserver.Start(ctx, nil)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer client.Close()
//
//	var res struct {
//	    Thread struct{ ID string `json:"id"` } `json:"thread"`
//	}
//	err = client.Call(ctx, "thread/start", map[string]any{"cwd": dir}, &res)
//
// OpenAI marks app-server as experimental, so methods can change between CLI
// versions.
package appserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/schlunsen/codex-sdk-go/internal/config"
	"github.com/schlunsen/codex-sdk-go/internal/transport"
	"github.com/schlunsen/codex-sdk-go/types"
)

const (
	defaultStartupTimeout = 30 * time.Second
	// maxMessageSize bounds a single message from the server.
	maxMessageSize = 64 * 1024 * 1024
)

// shutdownGrace is how long the server gets to exit after its stdin is closed
// before it is killed. Closing stdin lets it save threads and stop the commands
// it is running; SIGINT ends it at once without either. Replaced in tests.
var shutdownGrace = 2 * time.Second

// ClientInfo identifies the application to Codex.
type ClientInfo struct {
	Name    string `json:"name"`
	Title   string `json:"title,omitempty"`
	Version string `json:"version"`
}

// Options configures Start. The zero value is valid.
type Options struct {
	// CodexPath is the codex executable. When empty the SDK searches
	// CODEX_PATH, PATH and common install locations.
	CodexPath string
	// Dir is the working directory of the server process. When empty it is the
	// current directory. Set a thread's directory with the "cwd" parameter of
	// thread/start instead.
	Dir string
	// Env is the full process environment as "KEY=value" strings, as in
	// os/exec. Nil inherits the current environment.
	Env []string
	// Config holds structured `--config` overrides for the whole process.
	// Other local users may be able to read command lines, so pass secrets
	// through Env or the "config" parameter of thread/start.
	Config types.ConfigObject
	// ConfigOverrides holds raw `key=value` overrides, applied after Config.
	ConfigOverrides []string
	// ClientInfo identifies the application. Name defaults to "codex_sdk_go"
	// and Version to "unknown".
	ClientInfo ClientInfo
	// ExperimentalAPI opts in to experimental methods and fields.
	ExperimentalAPI bool
	// OptOutNotifications lists notification methods the server should not send.
	OptOutNotifications []string
	// StartupTimeout bounds the handshake. Zero means 30 seconds.
	StartupTimeout time.Duration
	// OnRequest answers requests from the server, such as approvals. When nil,
	// every request is refused with CodeMethodNotFound. See RequestHandler.
	OnRequest RequestHandler
	// Stderr, when set, receives the server's unredacted stderr. It can contain
	// credentials and private configuration.
	Stderr io.Writer
}

// RequestHandler answers one request from the server. The result is marshaled
// as the response. An *RPCError is sent as is; any other error is sent with
// CodeInternalError and its message.
//
// Each request runs in its own goroutine, so a handler may block, for example
// to ask the user, and may use the Client. ctx is cancelled when the
// connection ends. Return an *RPCError with CodeMethodNotFound for methods the
// handler does not know.
//
// Requests are not ordered with notifications: a handler can run before the
// caller has read notifications that the server sent earlier.
type RequestHandler func(ctx context.Context, req Request) (any, error)

// Request is a request sent by the server.
type Request struct {
	// ID is the request's JSON id. The server's serverRequest/resolved
	// notification repeats it as requestId when an answer is no longer needed.
	ID     json.RawMessage
	Method string
	Params json.RawMessage
}

// Notification is a one-way message sent by the server.
type Notification struct {
	Method string
	Params json.RawMessage
}

// ServerInfo is the server's reply to the handshake.
type ServerInfo struct {
	UserAgent      string `json:"userAgent"`
	CodexHome      string `json:"codexHome"`
	PlatformFamily string `json:"platformFamily"`
	PlatformOS     string `json:"platformOs"`
}

// Client is a connection to a running `codex app-server` process. Its methods
// are safe for concurrent use.
type Client struct {
	info      ServerInfo
	onRequest RequestHandler

	out           chan []byte       // messages for the writer goroutine
	incoming      chan Notification // from the stdout reader to deliver
	notifications chan Notification // from deliver to the caller
	delivered     chan struct{}     // closed when deliver returns
	stop          chan struct{}     // closed when shutdown begins
	done          chan struct{}     // closed once the process is reaped
	stopOnce      sync.Once
	discard       chan struct{} // closed by Close: drop queued notifications
	discardOnce   sync.Once
	killed        atomic.Bool
	handlerCtx    context.Context

	mu      sync.Mutex
	nextID  int64
	pending map[string]chan message
	cause   error // why shutdown began; nil if the process ended by itself
	err     error // terminal error; set before done is closed
}

type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *RPCError       `json:"error"`
}

// Start launches `codex app-server` and completes the handshake. Passing nil
// uses default options. ctx bounds the lifetime of the whole connection, not
// just startup: cancelling it shuts the server down. Call Close when finished.
func Start(ctx context.Context, options *Options) (*Client, error) {
	if options == nil {
		options = &Options{}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cmd, err := command(options)
	if err != nil {
		return nil, err
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("appserver: failed to create stdin pipe: %w", err)
	}

	handlerCtx, cancelHandlers := context.WithCancel(ctx)
	c := &Client{
		onRequest:     options.OnRequest,
		out:           make(chan []byte),
		incoming:      make(chan Notification),
		notifications: make(chan Notification),
		delivered:     make(chan struct{}),
		stop:          make(chan struct{}),
		done:          make(chan struct{}),
		discard:       make(chan struct{}),
		handlerCtx:    handlerCtx,
		pending:       make(map[string]chan message),
	}
	stderr := &startupStderr{forward: options.Stderr, secrets: envSecrets(cmd.Env)}
	// os/exec copies the output, so Wait returns only once it has all been
	// handled, and WaitDelay covers a grandchild that keeps a pipe open.
	cmd.Stdout = &lineWriter{handle: c.receive, fail: c.shutdown}
	cmd.Stderr = stderr
	cmd.WaitDelay = time.Second
	configureProcess(cmd)

	if err := cmd.Start(); err != nil {
		cancelHandlers()
		_ = stdin.Close()
		if errors.Is(err, exec.ErrNotFound) || os.IsNotExist(err) {
			return nil, types.NewCLINotFoundError(fmt.Sprintf("failed to start codex at %s: %v", cmd.Path, err))
		}
		return nil, fmt.Errorf("appserver: failed to start codex: %w", err)
	}

	grace := shutdownGrace
	unwatch := context.AfterFunc(ctx, func() { c.shutdown(ctx.Err()) })
	go c.write(stdin)
	go c.deliver(ctx)
	go func() {
		select {
		case <-c.done:
			return
		case <-c.stop:
		}
		select {
		case <-c.done:
		case <-time.After(grace):
			c.killed.Store(true)
			killProcess(cmd)
		}
	}()
	go func() {
		waitErr := cmd.Wait()
		unwatch()
		c.finish(waitErr, stderr.tail())
		cancelHandlers()
	}()

	if err := c.initialize(ctx, options); err != nil {
		_ = c.Close()
		var exitErr *ExitError // already includes stderr
		if text := stderr.tail(); text != "" && !errors.As(err, &exitErr) {
			return nil, fmt.Errorf("appserver: handshake failed: %w: %s", err, text)
		}
		return nil, fmt.Errorf("appserver: handshake failed: %w", err)
	}
	stderr.stopCapture()
	return c, nil
}

func command(options *Options) (*exec.Cmd, error) {
	path := options.CodexPath
	if path == "" {
		var err error
		if path, err = transport.FindCLI(); err != nil {
			return nil, err
		}
	}
	if filepath.Base(path) != path {
		// Otherwise a relative path would be resolved against Dir.
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, fmt.Errorf("appserver: failed to resolve codex path: %w", err)
		}
		path = abs
	}
	if options.Dir != "" {
		// os/exec reports a missing directory as if the executable were missing.
		if info, err := os.Stat(options.Dir); err != nil {
			return nil, fmt.Errorf("appserver: invalid working directory: %w", err)
		} else if !info.IsDir() {
			return nil, fmt.Errorf("appserver: working directory %s is not a directory", options.Dir)
		}
	}
	overrides, err := config.Flatten(options.Config)
	if err != nil {
		return nil, err
	}
	args := []string{"app-server"}
	for _, o := range append(overrides, options.ConfigOverrides...) {
		args = append(args, "--config", o)
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = options.Dir
	cmd.Env = options.Env
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	return cmd, nil
}

func (c *Client) initialize(ctx context.Context, options *Options) error {
	timeout := options.StartupTimeout
	if timeout <= 0 {
		timeout = defaultStartupTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	info := options.ClientInfo
	if info.Name == "" {
		info.Name = transport.Originator
	}
	if info.Version == "" {
		info.Version = "unknown"
	}
	capabilities := map[string]any{"experimentalApi": options.ExperimentalAPI}
	if len(options.OptOutNotifications) > 0 {
		capabilities["optOutNotificationMethods"] = options.OptOutNotifications
	}
	params := map[string]any{"clientInfo": info, "capabilities": capabilities}
	if err := c.Call(ctx, "initialize", params, &c.info); err != nil {
		return err
	}
	return c.Notify(ctx, "initialized", nil)
}

// ServerInfo returns what the server reported about itself at startup.
func (c *Client) ServerInfo() ServerInfo { return c.info }

// Call sends a request and waits for its response, which is decoded into
// result unless result is nil. A refusal by the server is an *RPCError.
//
// Nil params are left out of the request. Codex rejects that for methods that
// take parameters, even if all are optional: pass an empty map instead.
//
// Cancelling ctx stops the wait but does not undo the request: the server may
// still act on it.
func (c *Client) Call(ctx context.Context, method string, params, result any) error {
	reply := make(chan message, 1)
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	key := strconv.FormatInt(id, 10)
	c.pending[key] = reply
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, key)
		c.mu.Unlock()
	}()

	if err := c.send(ctx, outgoing{ID: id, Method: method, Params: params}); err != nil {
		return err
	}
	var m message
	select {
	case m = <-reply:
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		// The response may have been the last thing the server sent.
		select {
		case m = <-reply:
		default:
			return c.Err()
		}
	}
	if m.Error != nil {
		return m.Error
	}
	if result == nil {
		return nil
	}
	if err := json.Unmarshal(m.Result, result); err != nil {
		return fmt.Errorf("appserver: failed to decode %s result: %w", method, err)
	}
	return nil
}

// Notify sends a one-way message. params may be nil.
func (c *Client) Notify(ctx context.Context, method string, params any) error {
	return c.send(ctx, outgoing{Method: method, Params: params})
}

// Notifications yields the server's notifications in order. Unread ones are
// queued without limit, so that a slow reader never blocks Call; keep reading.
// The channel is closed after the connection has ended and the queue has been
// read; Err then says why it ended. Close and cancelling the context passed to
// Start drop whatever is still queued.
func (c *Client) Notifications() <-chan Notification { return c.notifications }

// Done is closed once the connection has ended and the process has exited.
func (c *Client) Done() <-chan struct{} { return c.done }

// Err returns nil until Done is closed, and then why the connection ended:
// ErrClosed after Close, the context's error after cancellation, an *ExitError
// if the process exited by itself, or another error if communication failed.
func (c *Client) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Close shuts the server down and waits for it to exit. The server gets a
// moment to finish cleanly, then it is killed. Close returns nil unless the
// connection had already failed or been cancelled. It is safe to call more than once.
func (c *Client) Close() error {
	c.discardOnce.Do(func() { close(c.discard) })
	c.shutdown(ErrClosed)
	<-c.done
	if err := c.Err(); !errors.Is(err, ErrClosed) {
		return err
	}
	return nil
}

// shutdown begins ending the connection. Only the first cause counts.
func (c *Client) shutdown(cause error) {
	c.stopOnce.Do(func() {
		c.mu.Lock()
		c.cause = cause
		c.mu.Unlock()
		close(c.stop)
	})
}

func (c *Client) finish(waitErr error, stderr string) {
	if errors.Is(waitErr, exec.ErrWaitDelay) {
		waitErr = nil // a grandchild held a pipe open; codex itself exited cleanly
	}
	c.mu.Lock()
	c.err = c.cause
	var writeErr *writeError
	if c.cause == nil || (errors.As(c.cause, &writeErr) && !c.killed.Load()) {
		// A failed write is usually just the first sign that the process died.
		code := 0
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			code = exitErr.ExitCode()
		}
		c.err = &ExitError{ExitCode: code, Stderr: stderr, Err: waitErr}
	}
	c.mu.Unlock()
	close(c.done)
	close(c.incoming)
}

type outgoing struct {
	ID     any    `json:"id,omitempty"`
	Method string `json:"method,omitempty"`
	Params any    `json:"params,omitempty"`
}

type response struct {
	ID     json.RawMessage `json:"id"`
	Result any             `json:"result"`
}

type errorResponse struct {
	ID    json.RawMessage `json:"id"`
	Error *RPCError       `json:"error"`
}

// send hands v to the writer goroutine. A nil error means it will be written
// before stdin is closed, unless the server stops reading.
func (c *Client) send(ctx context.Context, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("appserver: failed to encode message: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-c.stop: // takes priority over a writer that is still accepting
		return c.ended(ctx)
	default:
	}
	select {
	case c.out <- append(data, '\n'):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-c.stop:
		return c.ended(ctx)
	case <-c.done:
		return c.Err()
	}
}

// ended waits for the connection that is shutting down and returns Err.
func (c *Client) ended(ctx context.Context) error {
	select {
	case <-c.done:
		return c.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// write owns stdin. A separate goroutine lets send give up on a server that
// has stopped reading.
func (c *Client) write(stdin io.WriteCloser) {
	defer func() { _ = stdin.Close() }()
	for {
		select {
		case data := <-c.out:
			if _, err := stdin.Write(data); err != nil {
				c.shutdown(&writeError{err})
				return
			}
		case <-c.stop:
			return
		case <-c.done:
			return
		}
	}
}

// receive handles one line from the server.
func (c *Client) receive(line []byte) error {
	var m message
	if err := json.Unmarshal(line, &m); err != nil {
		// Leave the content out: it can hold private data.
		return fmt.Errorf("appserver: invalid message from server: %w", err)
	}
	hasID := len(m.ID) > 0 && string(m.ID) != "null"
	switch {
	case m.Method == "" && hasID:
		c.mu.Lock()
		reply := c.pending[string(m.ID)]
		delete(c.pending, string(m.ID))
		c.mu.Unlock()
		if reply != nil { // nil if the caller gave up waiting
			reply <- m
		}
	case m.Method != "" && hasID:
		go c.answer(m)
	case m.Method != "":
		select {
		case c.incoming <- Notification{Method: m.Method, Params: m.Params}:
		case <-c.delivered:
		}
	}
	return nil
}

func (c *Client) answer(m message) {
	var result any
	var err error = &RPCError{Code: CodeMethodNotFound, Message: "client does not support " + m.Method}
	if c.onRequest != nil {
		result, err = c.onRequest(c.handlerCtx, Request{ID: m.ID, Method: m.Method, Params: m.Params})
	}
	if err == nil {
		// Encode here so that a bad result still gets the server an answer.
		var data []byte
		if data, err = json.Marshal(result); err == nil {
			_ = c.send(c.handlerCtx, response{ID: m.ID, Result: json.RawMessage(data)})
			return
		}
	}
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) {
		rpcErr = &RPCError{Code: CodeInternalError, Message: err.Error()}
	}
	_ = c.send(c.handlerCtx, errorResponse{ID: m.ID, Error: rpcErr})
}

// deliver queues notifications so that reading responses never waits for the
// caller to read notifications. If the connection fails, what was received
// before that is still delivered: it may explain the failure.
func (c *Client) deliver(ctx context.Context) {
	defer func() {
		close(c.delivered) // first, as the reader may be waiting to hand over more
		<-c.done           // so that Err is set once the channel is closed
		close(c.notifications)
	}()
	var queue []Notification
	incoming := c.incoming
	for incoming != nil || len(queue) > 0 {
		var out chan Notification
		var next Notification
		if len(queue) > 0 {
			out, next = c.notifications, queue[0]
		}
		select {
		case n, ok := <-incoming:
			if !ok {
				incoming = nil
				continue
			}
			queue = append(queue, n)
		case out <- next:
			queue[0] = Notification{} // release it for garbage collection
			queue = queue[1:]
		case <-c.discard:
			return
		case <-ctx.Done():
			return
		}
	}
}
