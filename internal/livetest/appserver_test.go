//go:build live

package livetest

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/schlunsen/codex-sdk-go/appserver"
	"github.com/schlunsen/codex-sdk-go/types"
)

func startAppServer(t *testing.T, ctx context.Context, opts *appserver.Options) *appserver.Client {
	t.Helper()
	c, err := appserver.Start(ctx, opts)
	if types.IsCLINotFoundError(err) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// TestAppServerConnection needs no login and costs no tokens.
func TestAppServerConnection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	env := append(os.Environ(), "CODEX_HOME="+t.TempDir())
	c := startAppServer(t, ctx, &appserver.Options{Env: env, ExperimentalAPI: true})
	t.Logf("server: %+v", c.ServerInfo())

	var loaded struct {
		Data []string `json:"data"`
	}
	if err := c.Call(ctx, "thread/loaded/list", map[string]any{}, &loaded); err != nil || loaded.Data == nil {
		t.Errorf("thread/loaded/list = %+v, %v", loaded, err)
	}
	var rpc *appserver.RPCError
	if err := c.Call(ctx, "no/such/method", nil, nil); !errors.As(err, &rpc) {
		t.Errorf("unknown method: got %v, want RPCError", err)
	}
	begin := time.Now()
	if err := c.Close(); err != nil {
		t.Error(err)
	}
	if d := time.Since(begin); d > 1500*time.Millisecond {
		t.Errorf("Close took %s: the server did not exit when stdin closed", d)
	}

	_, err := appserver.Start(ctx, &appserver.Options{Env: env, ConfigOverrides: []string{`approval_policy="bogus"`}})
	var exit *appserver.ExitError
	if !errors.As(err, &exit) || !strings.Contains(exit.Stderr, "approval_policy") {
		t.Errorf("bad config: got %v, want ExitError explaining it", err)
	}
}

// TestAppServerTurn runs one turn and checks that streamed deltas add up to an
// answer.
func TestAppServerTurn(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), turnTimeout)
	defer cancel()
	c := startAppServer(t, ctx, nil)
	var started struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	if err := c.Call(ctx, "thread/start", map[string]any{
		"cwd": t.TempDir(), "sandbox": "read-only", "approvalPolicy": "never", "ephemeral": true,
	}, &started); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(ctx, "turn/start", map[string]any{
		"threadId": started.Thread.ID,
		"input":    []any{map[string]any{"type": "text", "text": "Reply with exactly the word: pong"}},
	}, nil); err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for n := range c.Notifications() {
		var p struct {
			Delta string `json:"delta"`
			Turn  struct {
				Status string `json:"status"`
			} `json:"turn"`
		}
		switch n.Method {
		case "item/agentMessage/delta":
			if err := json.Unmarshal(n.Params, &p); err != nil {
				t.Fatal(err)
			}
			text.WriteString(p.Delta)
		case "turn/completed":
			if err := json.Unmarshal(n.Params, &p); err != nil {
				t.Fatal(err)
			}
			if p.Turn.Status != "completed" || !strings.Contains(strings.ToLower(text.String()), "pong") {
				t.Fatalf("status %q, text %q", p.Turn.Status, text.String())
			}
			return
		}
	}
	t.Fatal("connection ended before the turn completed: ", c.Err())
}
