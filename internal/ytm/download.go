package ytm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// The audio servers slow a single long request down, so a song is taken
	// in pieces.
	chunk = 512 << 10
	// Nothing that is one song is larger than this.
	largest = 512 << 20
)

// Download saves a stream as dir/name plus the extension that fits what
// arrived, and returns the file. progress, if given, gets 0 to 1. A download
// that fails or is stopped leaves nothing behind.
func (c *Client) Download(ctx context.Context, s Stream, dir, name string, progress func(float64)) (string, error) {
	if !ValidID(name) {
		return "", errors.New("that is not a file name for a download")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	part, err := os.CreateTemp(dir, name+"-*.part")
	if err != nil {
		return "", err
	}
	defer func() {
		part.Close()
		os.Remove(part.Name())
	}()

	var done, total int64
	var head []byte
	fresh := 0 // addresses asked for again
	for total == 0 || done < total {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", s.UserAgent)
		req.Header.Set("Range", "bytes="+strconv.FormatInt(done, 10)+"-"+strconv.FormatInt(done+chunk-1, 10))
		resp, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "", ErrOffline
		}
		if resp.StatusCode != http.StatusPartialContent && !(resp.StatusCode == http.StatusOK && done == 0) {
			resp.Body.Close()
			// An address is now and then refused, even a new one; another
			// usually works. The download starts again with it, since it may
			// be of another copy of the song.
			if (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusGone) && fresh < 2 {
				fresh++
				if s, err = c.again(ctx, name); err != nil {
					return "", err
				}
				if err := restart(part); err != nil {
					return "", err
				}
				done, total, head = 0, 0, nil
				continue
			}
			return "", fmt.Errorf("the download was refused (HTTP %d)", resp.StatusCode)
		}
		if _, after, ok := strings.Cut(resp.Header.Get("Content-Range"), "/"); ok {
			total, _ = strconv.ParseInt(after, 10, 64)
		} else if resp.StatusCode == http.StatusOK {
			total = resp.ContentLength
		}
		if total <= 0 || total > largest {
			resp.Body.Close()
			return "", errors.New("the download did not say how large it is")
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, total-done))
		resp.Body.Close()
		if err != nil || len(data) == 0 {
			return "", errors.New("the download was interrupted")
		}
		if done == 0 {
			head = data[:min(16, len(data))]
		}
		if _, err := part.Write(data); err != nil {
			return "", err
		}
		done += int64(len(data))
		if progress != nil {
			progress(float64(done) / float64(total))
		}
	}
	if err := part.Close(); err != nil {
		return "", err
	}
	out := filepath.Join(dir, name+extension(head))
	if err := os.Rename(part.Name(), out); err != nil {
		return "", err
	}
	return out, nil
}

func (c *Client) again(ctx context.Context, videoID string) (Stream, error) {
	if c.renew != nil {
		return c.renew(ctx, videoID)
	}
	return c.Stream(ctx, videoID)
}

func restart(f *os.File) error {
	if err := f.Truncate(0); err != nil {
		return err
	}
	_, err := f.Seek(0, io.SeekStart)
	return err
}

// extension names the container by its first bytes.
func extension(head []byte) string {
	switch {
	case len(head) >= 4 && string(head[:4]) == "\x1a\x45\xdf\xa3":
		return ".webm"
	case len(head) >= 8 && string(head[4:8]) == "ftyp":
		return ".m4a"
	case len(head) >= 4 && string(head[:4]) == "OggS":
		return ".ogg"
	}
	return ".audio"
}
