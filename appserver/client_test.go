package appserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/schlunsen/codex-sdk-go/types"
)

const fakeEnv = "APPSERVER_FAKE_MODE"

// TestMain turns the test binary into a fake `codex app-server` when fakeEnv is
// set, so the tests also run on Windows.
func TestMain(m *testing.M) {
	if mode := os.Getenv(fakeEnv); mode != "" {
		os.Exit(fakeServer(mode))
	}
	os.Exit(m.Run())
}

func fakeServer(mode string) int {
	emit := func(format string, args ...any) { fmt.Printf(format+"\n", args...) }
	switch mode {
	case "badstart":
		fmt.Fprintln(os.Stderr, "Error: bad config, key="+os.Getenv("TEST_API_KEY")+" Authorization: Bearer abcdefghijkl")
		return 3
	case "mute":
		fmt.Fprintln(os.Stderr, "waiting for a lock")
		time.Sleep(time.Minute)
	}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, maxMessageSize)
	for in.Scan() {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(in.Bytes(), &m); err != nil {
			return 9
		}
		params := orNull(m.Params)
		switch m.Method {
		case "initialize":
			emit(`{"id":%s,"result":{"userAgent":"fake/1","codexHome":"/h","platformFamily":"unix","platformOs":"macos"}}`, m.ID)
			emit(`{"method":"seen","params":{"args":%s,"init":%s}}`, mustJSON(os.Args[1:]), params)
			if mode == "stubborn" {
				time.Sleep(time.Minute)
			}
		case "initialized":
		case "echo":
			emit(`{"id":%s,"result":%s}`, m.ID, params)
		case "refuse":
			emit(`{"id":%s,"error":{"code":-32600,"message":"no active turn","data":{"a":1}}}`, m.ID)
		case "burst":
			for i := 0; i < 5000; i++ {
				emit(`{"method":"tick","params":%d}`, i)
			}
			emit(`{"id":%s,"result":null}`, m.ID)
		case "ask":
			emit(`{"id":"q1","method":"item/commandExecution/requestApproval","params":%s}`, params)
			emit(`{"id":%s,"result":null}`, m.ID)
		case "ignore":
		case "dying":
			// Stop reading, then exit after the client has had time to write.
			_ = os.Stdin.Close()
			for i := 0; i < 100; i++ {
				emit(`{"method":"tick","params":%d}`, i)
			}
			time.Sleep(300 * time.Millisecond)
			return 5
		case "garbage":
			emit("not json")
		case "crash":
			fmt.Fprintln(os.Stderr, "private runtime detail")
			return 4
		case "last":
			emit(`{"id":%s,"result":"bye"}`, m.ID)
			emit(`{"method":"final"}`)
			return 0
		case "": // a response from the client
			emit(`{"method":"answered","params":{"id":%s,"result":%s,"error":%s}}`, m.ID, orNull(m.Result), orNull(m.Error))
		}
	}
	if path := os.Getenv("FAKE_EOF_FILE"); path != "" {
		_ = os.WriteFile(path, []byte("clean"), 0o600) //nolint:gosec // G703: the path is set by the test
	}
	return 0
}

func orNull(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "null"
	}
	return string(raw)
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func fakeOptions(t *testing.T, mode string, env ...string) *Options {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return &Options{CodexPath: exe, Env: append(append(os.Environ(), fakeEnv+"="+mode,
		"GORACE=atexit_sleep_ms=0"), // otherwise the fake takes a second to exit under -race
		env...)}
}

func start(t *testing.T, opts *Options) *Client {
	t.Helper()
	c, err := Start(testContext(t), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func setGrace(t *testing.T, d time.Duration) {
	t.Helper()
	old := shutdownGrace
	shutdownGrace = d
	t.Cleanup(func() { shutdownGrace = old })
}

func next(t *testing.T, c *Client, method string) Notification {
	t.Helper()
	select {
	case n, ok := <-c.Notifications():
		if !ok || n.Method != method {
			t.Fatalf("got %+v (open %t), want %s", n, ok, method)
		}
		return n
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for %s", method)
	}
	panic("unreachable")
}

func TestHandshake(t *testing.T) {
	opts := fakeOptions(t, "ok")
	opts.Config = types.ConfigObject{"a": map[string]any{"b": true}}
	opts.ConfigOverrides = []string{`c="d"`}
	opts.ClientInfo = ClientInfo{Name: "wave", Version: "2"}
	opts.ExperimentalAPI = true
	opts.OptOutNotifications = []string{"thread/started"}
	c := start(t, opts)
	if got := c.ServerInfo(); got != (ServerInfo{UserAgent: "fake/1", CodexHome: "/h", PlatformFamily: "unix", PlatformOS: "macos"}) {
		t.Errorf("server info = %+v", got)
	}
	got := string(next(t, c, "seen").Params)
	want := `{"args":["app-server","--config","a.b=true","--config","c=\"d\""],"init":{"capabilities":{"experimentalApi":true,"optOutNotificationMethods":["thread/started"]},"clientInfo":{"name":"wave","version":"2"}}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestCallsConcurrently(t *testing.T) {
	c := start(t, fakeOptions(t, "ok"))
	ctx := testContext(t)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var got int
			if err := c.Call(ctx, "echo", i, &got); err != nil || got != i {
				t.Errorf("echo %d = %d, %v", i, got, err)
			}
		}()
	}
	wg.Wait()
}

func TestCallRefused(t *testing.T) {
	c := start(t, fakeOptions(t, "ok"))
	err := c.Call(testContext(t), "refuse", nil, nil)
	var rpc *RPCError
	if !errors.As(err, &rpc) || rpc.Code != CodeInvalidRequest || rpc.Message != "no active turn" || string(rpc.Data) != `{"a":1}` {
		t.Fatalf("got %#v", err)
	}
}

func TestCallTimeoutLeavesConnectionUsable(t *testing.T) {
	c := start(t, fakeOptions(t, "ok"))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := c.Call(ctx, "ignore", nil, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	var got string
	if err := c.Call(testContext(t), "echo", "still here", &got); err != nil || got != "still here" {
		t.Fatalf("got %q, %v", got, err)
	}
}

// A caller waiting for a response must not deadlock on unread notifications.
func TestUnreadNotificationsDoNotBlockCalls(t *testing.T) {
	c := start(t, fakeOptions(t, "ok"))
	if err := c.Call(testContext(t), "burst", nil, nil); err != nil {
		t.Fatal(err)
	}
	next(t, c, "seen")
	for i := 0; i < 5000; i++ {
		if got := string(next(t, c, "tick").Params); got != fmt.Sprint(i) {
			t.Fatalf("tick %d = %s", i, got)
		}
	}
}

func TestServerRequests(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler RequestHandler
		want    string
	}{
		{"refused by default", nil,
			`{"id":"q1","result":null,"error":{"code":-32601,"message":"client does not support item/commandExecution/requestApproval"}}`},
		{"answered", func(_ context.Context, r Request) (any, error) {
			if string(r.ID) != `"q1"` {
				return nil, fmt.Errorf("request id = %s", r.ID)
			}
			return map[string]any{"decision": "accept", "params": r.Params}, nil
		}, `{"id":"q1","result":{"decision":"accept","params":{"x":1}},"error":null}`},
		{"rpc error", func(context.Context, Request) (any, error) {
			return nil, fmt.Errorf("wrapped: %w", &RPCError{Code: 7, Message: "no"})
		}, `{"id":"q1","result":null,"error":{"code":7,"message":"no"}}`},
		{"other error", func(context.Context, Request) (any, error) {
			return nil, errors.New("oops")
		}, `{"id":"q1","result":null,"error":{"code":-32603,"message":"oops"}}`},
		{"unencodable result", func(context.Context, Request) (any, error) {
			return make(chan int), nil
		}, `{"id":"q1","result":null,"error":{"code":-32603,"message":"json: unsupported type: chan int"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := fakeOptions(t, "ok")
			opts.OnRequest = tc.handler
			c := start(t, opts)
			next(t, c, "seen")
			if err := c.Call(testContext(t), "ask", map[string]int{"x": 1}, nil); err != nil {
				t.Fatal(err)
			}
			if got := string(next(t, c, "answered").Params); got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestHandlerCancelledOnClose(t *testing.T) {
	entered, left := make(chan struct{}), make(chan struct{})
	opts := fakeOptions(t, "ok")
	opts.OnRequest = func(ctx context.Context, _ Request) (any, error) {
		close(entered)
		<-ctx.Done()
		close(left)
		return nil, ctx.Err()
	}
	c := start(t, opts)
	if err := c.Call(testContext(t), "ask", nil, nil); err != nil {
		t.Fatal(err)
	}
	<-entered
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-left:
	case <-time.After(5 * time.Second):
		t.Fatal("handler was not cancelled")
	}
}

func TestCloseLetsServerFinish(t *testing.T) {
	file := filepath.Join(t.TempDir(), "eof")
	setGrace(t, 15*time.Second)
	c := start(t, fakeOptions(t, "ok", "FAKE_EOF_FILE="+file))
	for i := 0; i < 2; i++ {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(file); err != nil {
		t.Error("server was killed instead of finishing:", err)
	}
	if err := c.Err(); !errors.Is(err, ErrClosed) {
		t.Errorf("Err = %v", err)
	}
	if err := c.Call(context.Background(), "echo", 1, nil); !errors.Is(err, ErrClosed) {
		t.Errorf("Call after Close = %v", err)
	}
	for range c.Notifications() {
	}
}

func TestCloseKillsStubbornServer(t *testing.T) {
	setGrace(t, 100*time.Millisecond)
	c := start(t, fakeOptions(t, "stubborn"))
	// Fill the pipe: a blocked write must not prevent cancellation or Close.
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	big := strings.Repeat("x", 1<<20)
	for i := 0; i < 2; i++ {
		if err := c.Notify(ctx, "big", big); err != nil && !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
	}
	begin := time.Now()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(begin); d > 10*time.Second {
		t.Errorf("Close took %s", d)
	}
}

func TestContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, err := Start(ctx, fakeOptions(t, "ok"))
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	<-c.Done()
	if err := c.Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("Err = %v", err)
	}
	if err := c.Close(); !errors.Is(err, context.Canceled) {
		t.Fatalf("Close = %v", err)
	}
}

func TestServerCrash(t *testing.T) {
	var log bytes.Buffer
	opts := fakeOptions(t, "ok")
	opts.Stderr = &log
	c := start(t, opts)
	err := c.Call(testContext(t), "crash", nil, nil)
	var exit *ExitError
	if !errors.As(err, &exit) || exit.ExitCode != 4 || exit.Stderr != "" {
		t.Fatalf("got %#v", err)
	}
	if !strings.Contains(log.String(), "private runtime detail") {
		t.Errorf("Options.Stderr got %q", log.String())
	}
}

// Everything sent before the server exits must still arrive.
func TestServerExitDeliversLastMessages(t *testing.T) {
	c := start(t, fakeOptions(t, "ok"))
	var got string
	if err := c.Call(testContext(t), "last", nil, &got); err != nil || got != "bye" {
		t.Fatalf("got %q, %v", got, err)
	}
	<-c.Done()
	next(t, c, "seen")
	next(t, c, "final")
	if _, ok := <-c.Notifications(); ok {
		t.Error("notifications not closed")
	}
	var exit *ExitError
	if !errors.As(c.Err(), &exit) || exit.ExitCode != 0 {
		t.Errorf("Err = %v", c.Err())
	}
}

// A failed write must not hide what the server said before it died.
func TestFailedWriteKeepsNotifications(t *testing.T) {
	c := start(t, fakeOptions(t, "ok"))
	ctx := testContext(t)
	if err := c.Notify(ctx, "dying", nil); err != nil {
		t.Fatal(err)
	}
	for c.Notify(ctx, "ignore", nil) == nil { // until the broken pipe is noticed
		time.Sleep(time.Millisecond)
	}
	<-c.Done()
	next(t, c, "seen")
	for i := 0; i < 100; i++ {
		next(t, c, "tick")
	}
	if _, ok := <-c.Notifications(); ok {
		t.Error("notifications not closed")
	}
	var exit *ExitError
	if !errors.As(c.Err(), &exit) || exit.ExitCode != 5 {
		t.Errorf("Err = %v", c.Err())
	}
}

func TestErrIsSetOnceNotificationsClose(t *testing.T) {
	c := start(t, fakeOptions(t, "ok"))
	if err := c.Err(); err != nil {
		t.Fatalf("Err while running = %v", err)
	}
	go func() { _ = c.Close() }()
	for range c.Notifications() {
	}
	if err := c.Err(); !errors.Is(err, ErrClosed) {
		t.Errorf("Err = %v", err)
	}
}

func TestSendDuringShutdownHonorsContext(t *testing.T) {
	setGrace(t, 2*time.Second)
	c := start(t, fakeOptions(t, "stubborn"))
	go func() { _ = c.Close() }()
	<-c.stop
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	begin := time.Now()
	if err := c.Notify(ctx, "x", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v", err)
	}
	if d := time.Since(begin); d > time.Second {
		t.Errorf("Notify took %s", d)
	}
}

func TestNoGoroutineLeakWithoutClose(t *testing.T) {
	before := runtime.NumGoroutine()
	for i := 0; i < 10; i++ {
		c, err := Start(context.Background(), fakeOptions(t, "ok"))
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Call(testContext(t), "last", nil, nil); err != nil {
			t.Fatal(err)
		}
		for range c.Notifications() {
		}
	}
	var after int
	for i := 0; i < 100; i++ {
		if after = runtime.NumGoroutine(); after <= before+2 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("goroutines: %d before, %d after", before, after)
}

func TestInvalidMessage(t *testing.T) {
	c := start(t, fakeOptions(t, "ok"))
	err := c.Call(testContext(t), "garbage", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "invalid message") {
		t.Fatalf("got %v", err)
	}
}

func TestStartupFailure(t *testing.T) {
	_, err := Start(testContext(t), fakeOptions(t, "badstart", "TEST_API_KEY=supersecretvalue"))
	var exit *ExitError
	if !errors.As(err, &exit) || exit.ExitCode != 3 {
		t.Fatalf("got %v", err)
	}
	if want := "Error: bad config, key=[redacted] Authorization: Bearer [redacted]"; exit.Stderr != want {
		t.Errorf("stderr = %q, want %q", exit.Stderr, want)
	}
}

func TestStartupTimeout(t *testing.T) {
	setGrace(t, 50*time.Millisecond)
	opts := fakeOptions(t, "mute")
	opts.StartupTimeout = time.Second
	_, err := Start(testContext(t), opts)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "waiting for a lock") {
		t.Fatalf("got %v", err)
	}
}

func TestStartErrors(t *testing.T) {
	missing := &Options{CodexPath: filepath.Join(t.TempDir(), "nope")}
	if _, err := Start(testContext(t), missing); !types.IsCLINotFoundError(err) {
		t.Errorf("missing binary: %v", err)
	}
	badDir := fakeOptions(t, "ok")
	badDir.Dir = filepath.Join(t.TempDir(), "nope")
	if _, err := Start(testContext(t), badDir); !errors.Is(err, os.ErrNotExist) || types.IsCLINotFoundError(err) {
		t.Errorf("missing directory: %v", err)
	}
	bad := fakeOptions(t, "ok")
	bad.Config = types.ConfigObject{"x": struct{}{}}
	if _, err := Start(testContext(t), bad); !types.IsConfigError(err) {
		t.Errorf("bad config: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Start(ctx, fakeOptions(t, "ok")); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestLineWriterSplitsAcrossWrites(t *testing.T) {
	var got []string
	w := &lineWriter{handle: func(l []byte) error { got = append(got, string(l)); return nil }, fail: func(error) {}}
	for _, s := range []string{"a", "b\n\nc\nd", "e", "\n", "tail"} {
		if n, err := w.Write([]byte(s)); n != len(s) || err != nil {
			t.Fatal(n, err)
		}
	}
	if strings.Join(got, ",") != "ab,c,de" {
		t.Errorf("got %q", got)
	}
}

func TestStderrTail(t *testing.T) {
	s := &startupStderr{}
	_, _ = s.Write([]byte(strings.Repeat("x", 3*stderrCapture) + " sk-abcdefghijklmnop end"))
	got := s.tail()
	if len(got) > stderrReport || !strings.HasSuffix(got, "x [redacted] end") {
		t.Errorf("tail = %d bytes ending %q", len(got), got[len(got)-30:])
	}
}
