package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnAssistantTalksThroughTheBridge(t *testing.T) {
	// A socket's path may only be so long, and test folders are deep.
	dir, err := os.MkdirTemp("", "m")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "mcp.sock")
	tools := []Tool{{Name: "echo", Description: "says it back", Input: Object(nil)}}
	server, err := Listen(path, "be kind", tools, func(_ context.Context, name string, args json.RawMessage) (any, error) {
		return map[string]string{"called": name, "with": string(args)}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(path, "", tools, nil); err == nil {
		t.Fatal("two listened at once")
	}
	in, write := io.Pipe()
	read, out := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- Bridge(path, in, out) }()
	replies := bufio.NewScanner(read)
	ask := func(line string) map[string]any {
		t.Helper()
		if _, err := io.WriteString(write, line+"\n"); err != nil {
			t.Fatal(err)
		}
		if !replies.Scan() {
			t.Fatal("no reply to", line)
		}
		var reply map[string]any
		if err := json.Unmarshal(replies.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		return reply
	}
	hello := ask(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	if hello["result"].(map[string]any)["protocolVersion"] != "2025-06-18" {
		t.Fatal(hello)
	}
	// A notice gets no answer: the next reply is the list's.
	_, _ = io.WriteString(write, `{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n")
	list := ask(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	if list["id"] != float64(2) || len(list["result"].(map[string]any)["tools"].([]any)) != 1 {
		t.Fatal(list)
	}
	said := ask(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"a":1}}}`)
	text := said["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, `"called":"echo"`) {
		t.Fatal(text)
	}
	if bad := ask(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"rm"}}`); bad["error"] == nil {
		t.Fatal(bad)
	}
	server.Close()
	write.Close()
	<-done
	if _, err := os.Stat(path); err == nil {
		t.Fatal("the socket was left")
	}
	// With nothing listening, the assistant is told why.
	var told strings.Builder
	_ = Bridge(path, strings.NewReader(`{"jsonrpc":"2.0","id":9,"method":"initialize"}`+"\n"), &told)
	if !strings.Contains(told.String(), "not open") {
		t.Fatal(told.String())
	}
}
