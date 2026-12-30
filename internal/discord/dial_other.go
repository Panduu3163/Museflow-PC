//go:build !windows

package discord

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// dial opens Discord's socket, in the places its builds put it.
func dial() (io.ReadWriteCloser, error) {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		base = os.TempDir()
	}
	var last error
	for _, dir := range []string{"", "app/com.discordapp.Discord", "snap.discord"} {
		for i := range 10 {
			conn, err := net.DialTimeout("unix", filepath.Join(base, dir, "discord-ipc-"+strconv.Itoa(i)), time.Second)
			if err == nil {
				return conn, nil
			}
			last = err
		}
	}
	return nil, last
}
