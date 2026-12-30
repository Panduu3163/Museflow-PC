package discord

import (
	"io"
	"os"
	"strconv"
)

// dial opens Discord's pipe; each running Discord takes the next number.
func dial() (io.ReadWriteCloser, error) {
	var last error
	for i := range 10 {
		f, err := os.OpenFile(`\\.\pipe\discord-ipc-`+strconv.Itoa(i), os.O_RDWR, 0)
		if err == nil {
			return f, nil
		}
		last = err
	}
	return nil, last
}
