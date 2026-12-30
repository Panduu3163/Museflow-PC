// Package discord shows what is playing as the user's status in the Discord
// app on this PC, over its local pipe. Nothing goes over the network here.
package discord

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"strconv"
	"sync"
	"time"
)

// Activity is the song playing; a zero one clears the status.
type Activity struct {
	Title, Artist, Album string
	// Art is a picture's https address, or empty.
	Art        string
	Start, End time.Time
}

const (
	opHandshake = 0
	opFrame     = 1
	opClose     = 2
	// A frame from Discord is small; a larger length means something else
	// answered.
	frameLimit = 1 << 16
)

// retry is how long after a failure Discord is looked for again.
const retry = 15 * time.Second

// Presence keeps the status up to date from its own goroutine.
type Presence struct {
	updates chan Activity
	done    chan struct{}
	once    sync.Once
}

// ValidID says whether an application ID could be one: digits only.
func ValidID(id string) bool {
	if len(id) < 15 || len(id) > 22 {
		return false
	}
	_, err := strconv.ParseUint(id, 10, 64)
	return err == nil
}

// New starts showing status under the application the ID belongs to.
func New(id string) *Presence { return start(id, dial, retry) }

func start(id string, open func() (io.ReadWriteCloser, error), again time.Duration) *Presence {
	p := &Presence{updates: make(chan Activity, 1), done: make(chan struct{})}
	go p.run(id, open, again)
	return p
}

// Set asks for a status; only the latest asked for is sent. It never waits.
func (p *Presence) Set(a Activity) {
	for {
		select {
		case p.updates <- a:
			return
		default:
		}
		select {
		case <-p.updates:
		default:
		}
	}
}

// Close stops. Discord drops the status when the pipe closes or the program
// ends, so nothing is waited for.
func (p *Presence) Close() { p.once.Do(func() { close(p.done) }) }

func (p *Presence) run(id string, open func() (io.ReadWriteCloser, error), again time.Duration) {
	var pipe io.ReadWriteCloser
	var want Activity
	sent, told := true, false
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	drop := func() {
		if pipe != nil {
			_ = pipe.Close()
			pipe = nil
		}
	}
	defer drop()
	for {
		select {
		case <-p.done:
			return
		case want = <-p.updates:
			sent = false
		case <-timer.C:
		}
		if sent {
			continue
		}
		// Nothing to clear where nothing was ever shown.
		if pipe == nil && want == (Activity{}) {
			sent = true
			continue
		}
		err := func() error {
			if pipe == nil {
				opened, err := open()
				if err != nil {
					return err
				}
				pipe = opened
				if err := exchange(pipe, opHandshake, map[string]any{"v": 1, "client_id": id}); err != nil {
					return err
				}
			}
			return exchange(pipe, opFrame, command(want))
		}()
		if err != nil {
			drop()
			if !told {
				log.Printf("Discord status: %v", err)
				told = true
			}
			timer.Reset(again)
			continue
		}
		sent, told = true, false
	}
}

var nonce int

// command is the SET_ACTIVITY request. Type 2 reads "Listening to".
func command(a Activity) map[string]any {
	nonce++
	args := map[string]any{"pid": os.Getpid()}
	if a != (Activity{}) {
		activity := map[string]any{"type": 2, "details": clip(a.Title), "state": clip(a.Artist)}
		if !a.Start.IsZero() && a.End.After(a.Start) {
			activity["timestamps"] = map[string]any{"start": a.Start.UnixMilli(), "end": a.End.UnixMilli()}
		}
		if a.Art != "" {
			assets := map[string]any{"large_image": a.Art}
			if a.Album != "" {
				assets["large_text"] = clip(a.Album)
			}
			activity["assets"] = assets
		}
		args["activity"] = activity
	}
	return map[string]any{"cmd": "SET_ACTIVITY", "args": args, "nonce": strconv.Itoa(nonce)}
}

// clip keeps a line within what Discord takes: 2 to 128 characters.
func clip(s string) string {
	r := []rune(s)
	if len(r) > 128 {
		r = r[:128]
	}
	for len(r) < 2 {
		r = append(r, ' ')
	}
	return string(r)
}

// exchange writes one frame and reads the answer. The pipe is used in turns:
// Windows does not let a plain handle read and write at once.
func exchange(pipe io.ReadWriter, op uint32, body any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	frame := binary.LittleEndian.AppendUint32(nil, op)
	frame = binary.LittleEndian.AppendUint32(frame, uint32(len(data)))
	if _, err := pipe.Write(append(frame, data...)); err != nil {
		return err
	}
	var head [8]byte
	if _, err := io.ReadFull(pipe, head[:]); err != nil {
		return err
	}
	size := binary.LittleEndian.Uint32(head[4:])
	if size > frameLimit {
		return errors.New("an answer too large to be Discord's")
	}
	answer := make([]byte, size)
	if _, err := io.ReadFull(pipe, answer); err != nil {
		return err
	}
	var said struct {
		Evt  string
		Data struct{ Message string }
		// A refused handshake says why here.
		Message string
	}
	_ = json.Unmarshal(answer, &said)
	if binary.LittleEndian.Uint32(head[:4]) == opClose {
		return errors.New("Discord closed the pipe: " + said.Message)
	}
	if said.Evt == "ERROR" {
		return errors.New("Discord refused: " + said.Data.Message)
	}
	return nil
}
