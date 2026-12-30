// Package proc finds and starts the helper programs the app uses.
package proc

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Find locates a helper: the override in the environment, then a copy beside
// the app, then PATH.
func Find(name string) (string, error) {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	env := "MUSEFLOW_" + upper(name)
	if path := os.Getenv(env); path != "" {
		return path, nil
	}
	if exe, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(exe), name)
		if info, err := os.Stat(beside); err == nil && !info.IsDir() {
			return beside, nil
		}
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%s was not found: install ffmpeg or set %s", name, env)
	}
	return path, nil
}

func upper(name string) string {
	out := []byte{}
	for i := 0; i < len(name) && name[i] != '.'; i++ {
		c := name[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		out = append(out, c)
	}
	return string(out)
}

// Allow limits what ffmpeg and ffprobe may open for the input path, so that a
// file made to look like music cannot send them to the network, nor a stream
// to the files on this PC. It goes before the input.
func Allow(path string) []string {
	if strings.HasPrefix(path, "https://") {
		return []string{"-protocol_whitelist", "https,tls,tcp,crypto,httpproxy"}
	}
	return []string{"-protocol_whitelist", "file,crypto,data"}
}

// Command is exec.CommandContext without a console window flashing on Windows.
func Command(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	hideWindow(cmd)
	return cmd
}
