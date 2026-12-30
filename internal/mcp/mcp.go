// Package mcp is a small Model Context Protocol server, so that an AI
// assistant on this PC can control the player. It listens on a socket file in
// the user's own data folder, never on the network. The assistant starts this
// program with --mcp, which joins its input and output to that socket.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"slices"
	"sync"
	"time"
)

// Tool is one thing the assistant can ask for. Input is its JSON schema.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Input       map[string]any `json:"inputSchema"`
}

// Object is the schema of arguments with the given fields.
func Object(fields map[string]any, required ...string) map[string]any {
	if fields == nil {
		fields = map[string]any{}
	}
	if required == nil {
		required = []string{}
	}
	return map[string]any{"type": "object", "properties": fields, "required": required, "additionalProperties": false}
}

// Handler does what a tool was asked and returns what to tell of it.
type Handler func(ctx context.Context, name string, args json.RawMessage) (any, error)

const (
	// A request is short; anything longer is not one.
	lineLimit = 64 << 10
	clients   = 4
)

var versions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// Server answers on the socket until closed.
type Server struct {
	path, instructions string
	tools              []Tool
	call               Handler
	listener           net.Listener
	ctx                context.Context
	stop               context.CancelFunc

	mu    sync.Mutex
	conns map[net.Conn]bool
}

// Listen starts serving at path.
func Listen(path, instructions string, tools []Tool, call Handler) (*Server, error) {
	// A socket left by a crash is in the way; one still answered is not ours.
	if _, err := os.Lstat(path); err == nil {
		if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
			c.Close()
			return nil, errors.New("another MuseFlow is already listening")
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	// Only this user. Windows takes the folder's permissions instead.
	_ = os.Chmod(path, 0o600)
	s := &Server{path: path, instructions: instructions, tools: tools, call: call, listener: listener, conns: map[net.Conn]bool{}}
	s.ctx, s.stop = context.WithCancel(context.Background())
	go s.accept()
	return s, nil
}

func (s *Server) accept() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		if s.ctx.Err() != nil || len(s.conns) >= clients {
			s.mu.Unlock()
			conn.Close()
			continue
		}
		s.conns[conn] = true
		s.mu.Unlock()
		go s.serve(conn)
	}
}

// Close ends every connection and removes the socket.
func (s *Server) Close() {
	s.mu.Lock()
	s.stop()
	for c := range s.conns {
		c.Close()
	}
	s.mu.Unlock()
	s.listener.Close()
	_ = os.Remove(s.path)
}

func (s *Server) serve(conn net.Conn) {
	defer func() {
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
		conn.Close()
	}()
	lines := bufio.NewScanner(conn)
	lines.Buffer(make([]byte, 4096), lineLimit)
	for lines.Scan() {
		reply := s.answer(lines.Bytes())
		if reply == nil {
			continue
		}
		if _, err := conn.Write(append(reply, '\n')); err != nil {
			return
		}
	}
}

type request struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func reply(id json.RawMessage, result any, code int, message string) []byte {
	out := map[string]any{"jsonrpc": "2.0", "id": id}
	if code != 0 {
		out["error"] = map[string]any{"code": code, "message": message}
	} else {
		out["result"] = result
	}
	data, err := json.Marshal(out)
	if err != nil {
		return []byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32603,"message":"Internal error"}}`)
	}
	return data
}

// answer is the reply to one line, or nil for a notice that wants none.
func (s *Server) answer(line []byte) []byte {
	if len(bytes.TrimSpace(line)) == 0 {
		return nil
	}
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return reply(nil, nil, -32700, "Parse error")
	}
	if req.Version != "2.0" || req.Method == "" {
		return reply(req.ID, nil, -32600, "Invalid request")
	}
	if len(req.ID) == 0 {
		return nil
	}
	switch req.Method {
	case "initialize":
		var params struct {
			Version string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		if !slices.Contains(versions, params.Version) {
			params.Version = versions[0]
		}
		return reply(req.ID, map[string]any{
			"protocolVersion": params.Version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]string{"name": "museflow", "version": "1"},
			"instructions":    s.instructions,
		}, 0, "")
	case "ping":
		return reply(req.ID, map[string]any{}, 0, "")
	case "tools/list":
		return reply(req.ID, map[string]any{"tools": s.tools}, 0, "")
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(req.Params, &params) != nil || !slices.ContainsFunc(s.tools, func(t Tool) bool { return t.Name == params.Name }) {
			return reply(req.ID, nil, -32602, "Unknown tool; use tools/list")
		}
		ctx, cancel := context.WithTimeout(s.ctx, time.Minute)
		defer cancel()
		result, err := s.call(ctx, params.Name, params.Arguments)
		if err != nil {
			return reply(req.ID, map[string]any{"isError": true, "content": []any{map[string]string{"type": "text", "text": err.Error()}}}, 0, "")
		}
		data, err := json.Marshal(result)
		if err != nil {
			return reply(req.ID, nil, -32603, "Internal error")
		}
		return reply(req.ID, map[string]any{"content": []any{map[string]string{"type": "text", "text": string(data)}}}, 0, "")
	}
	return reply(req.ID, nil, -32601, "Method not found")
}

// Bridge joins an assistant's input and output to the running player. With no
// player listening, each request is answered with why.
func Bridge(path string, in io.Reader, out io.Writer) error {
	conn, err := net.DialTimeout("unix", path, 3*time.Second)
	if err != nil {
		lines := bufio.NewScanner(in)
		lines.Buffer(make([]byte, 4096), lineLimit)
		for lines.Scan() {
			var req request
			if json.Unmarshal(lines.Bytes(), &req) == nil && len(req.ID) > 0 {
				_, _ = out.Write(append(reply(req.ID, nil, -32000, "MuseFlow is not open, or AI control is off in its settings"), '\n'))
			}
		}
		return err
	}
	defer conn.Close()
	done := make(chan error, 2)
	go func() {
		_, err := io.Copy(conn, in)
		if half, ok := conn.(interface{ CloseWrite() error }); ok {
			_ = half.CloseWrite()
		}
		if err != nil {
			done <- err
		}
	}()
	go func() {
		_, err := io.Copy(out, conn)
		done <- err
	}()
	return <-done
}
