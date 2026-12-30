package discord

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

type frame struct {
	op   uint32
	body map[string]any
}

// fake answers as Discord does and passes on what it was sent.
func fake(conn net.Conn, got chan<- frame) {
	for {
		var head [8]byte
		if _, err := io.ReadFull(conn, head[:]); err != nil {
			return
		}
		data := make([]byte, binary.LittleEndian.Uint32(head[4:]))
		if _, err := io.ReadFull(conn, data); err != nil {
			return
		}
		f := frame{op: binary.LittleEndian.Uint32(head[:4])}
		_ = json.Unmarshal(data, &f.body)
		got <- f
		answer := []byte(`{"cmd":"SET_ACTIVITY"}`)
		out := binary.LittleEndian.AppendUint32(nil, opFrame)
		out = binary.LittleEndian.AppendUint32(out, uint32(len(answer)))
		if _, err := conn.Write(append(out, answer...)); err != nil {
			return
		}
	}
}

func next(t *testing.T, got <-chan frame) frame {
	t.Helper()
	select {
	case f := <-got:
		return f
	case <-time.After(3 * time.Second):
		t.Fatal("nothing was sent")
		return frame{}
	}
}

func TestStatusIsShownAndCleared(t *testing.T) {
	got := make(chan frame, 8)
	fails := 1
	p := start("123456789012345678", func() (io.ReadWriteCloser, error) {
		// Discord not yet open.
		if fails > 0 {
			fails--
			return nil, errors.New("no pipe")
		}
		ours, theirs := net.Pipe()
		go fake(theirs, got)
		return ours, nil
	}, 20*time.Millisecond)
	defer p.Close()
	start := time.Now()
	p.Set(Activity{Title: "Hum", Artist: "Q", Art: "https://example.test/a.jpg", Start: start, End: start.Add(time.Minute)})
	hello := next(t, got)
	if hello.op != opHandshake || hello.body["client_id"] != "123456789012345678" {
		t.Fatalf("handshake %+v", hello)
	}
	shown := next(t, got).body["args"].(map[string]any)["activity"].(map[string]any)
	if shown["details"] != "Hum" || shown["state"] != "Q " || shown["type"] != float64(2) || shown["timestamps"] == nil || shown["assets"] == nil {
		t.Fatalf("activity %+v", shown)
	}
	p.Set(Activity{})
	if args := next(t, got).body["args"].(map[string]any); args["activity"] != nil {
		t.Fatalf("not cleared: %+v", args)
	}
}

func TestIDs(t *testing.T) {
	for id, want := range map[string]bool{"123456789012345678": true, "": false, "12345": false, "12345678901234567x": false} {
		if ValidID(id) != want {
			t.Errorf("%q: %v", id, !want)
		}
	}
}
