// Example: run a turn through codex app-server and stream the text as it is
// written.
//
// Usage:
//
//	go run ./examples/app_server "What does this project do?"
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"

	"github.com/schlunsen/codex-sdk-go/appserver"
)

func main() {
	prompt := "Describe this project in two sentences."
	if len(os.Args) > 1 {
		prompt = strings.Join(os.Args[1:], " ")
	}
	if err := run(prompt); err != nil {
		log.Fatal(err)
	}
}

func run(prompt string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	client, err := appserver.Start(ctx, &appserver.Options{
		ClientInfo: appserver.ClientInfo{Name: "app_server_example", Version: "1.0"},
	})
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	var started struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	if err := client.Call(ctx, "thread/start", map[string]any{
		"cwd":            dir,
		"sandbox":        "read-only",
		"approvalPolicy": "never",
		"ephemeral":      true,
	}, &started); err != nil {
		return err
	}
	if err := client.Call(ctx, "turn/start", map[string]any{
		"threadId": started.Thread.ID,
		"input":    []map[string]any{{"type": "text", "text": prompt}},
	}, nil); err != nil {
		return err
	}

	for n := range client.Notifications() {
		switch n.Method {
		case "item/agentMessage/delta":
			var p struct {
				Delta string `json:"delta"`
			}
			if err := json.Unmarshal(n.Params, &p); err != nil {
				return err
			}
			fmt.Print(p.Delta)
		case "turn/completed":
			var p struct {
				Turn struct {
					Status string `json:"status"`
					Error  *struct {
						Message string `json:"message"`
					} `json:"error"`
				} `json:"turn"`
			}
			if err := json.Unmarshal(n.Params, &p); err != nil {
				return err
			}
			fmt.Println()
			if p.Turn.Error != nil {
				return fmt.Errorf("turn %s: %s", p.Turn.Status, p.Turn.Error.Message)
			}
			return nil
		}
	}
	return client.Err()
}
