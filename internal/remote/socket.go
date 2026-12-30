package remote

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"
)

// "MuseFlow Connect", as the Android app speaks it (LanConnectManager): JSON
// {type, revision, payload} over a WebSocket. The phone does not mask its
// frames, as a browser would, so both are accepted. There is no key in that
// protocol, so it has its own switch and can only move through playback.

const (
	websocketID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	frameLimit  = 64 << 10
	phones      = 4
)

type message struct {
	Type     string         `json:"type"`
	Revision int64          `json:"revision"`
	Payload  map[string]any `json:"payload"`
}

func (s *Server) socket(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Sec-WebSocket-Key")
	// A browser names the site a socket comes from; the phone app does not.
	if !s.enabled().PhoneApp || r.Header.Get("Origin") != "" || key == "" || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "no socket", http.StatusInternalServerError)
		return
	}
	conn, buffered, err := hijacker.Hijack()
	if err != nil {
		return
	}
	defer s.forget(conn)
	conn.SetDeadline(time.Time{})

	sum := sha1.Sum([]byte(key + websocketID))
	io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: "+
		base64.StdEncoding.EncodeToString(sum[:])+"\r\n\r\n")

	s.mu.Lock()
	s.sockets = append(s.sockets, conn)
	if len(s.sockets) > phones {
		s.sockets[0].Close()
		s.sockets = s.sockets[1:]
	}
	s.mu.Unlock()

	for {
		opcode, data, err := readFrame(buffered.Reader)
		if err != nil || opcode == 0x8 {
			return
		}
		switch opcode {
		case 0x9: // ping
			writeFrame(conn, 0xA, data)
		case 0x1:
			var m message
			if json.Unmarshal(data, &m) != nil {
				continue
			}
			if reply := s.obey(m); reply != nil {
				out, _ := json.Marshal(reply)
				if writeFrame(conn, 0x1, out) != nil {
					return
				}
			}
		}
	}
}

func (s *Server) forget(conn net.Conn) {
	conn.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sockets = slices.DeleteFunc(s.sockets, func(c net.Conn) bool { return c == conn })
}

func (s *Server) obey(m message) *message {
	switch m.Type {
	case "PING":
		now := time.Now().UnixMilli()
		return &message{Type: "PONG", Revision: m.Revision, Payload: map[string]any{"t1": m.Payload["t1"], "t2": now, "t3": now}}
	case "PLAY":
		s.player.Do("play", 0)
	case "PAUSE":
		s.player.Do("pause", 0)
	case "NEXT":
		s.player.Do("next", 0)
	case "PREVIOUS":
		s.player.Do("previous", 0)
	case "SEEK":
		if ms, ok := m.Payload["positionMs"].(float64); ok {
			s.player.Do("seek", ms/1000)
		}
	}
	return nil
}

// readFrame reads one whole WebSocket message; split ones are not used by
// this protocol.
func readFrame(r *bufio.Reader) (opcode byte, data []byte, err error) {
	var head [2]byte
	if _, err = io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	if head[0]&0x80 == 0 {
		return 0, nil, errors.New("split message")
	}
	masked, length := head[1]&0x80 != 0, uint64(head[1]&0x7f)
	switch length {
	case 126:
		var n [2]byte
		if _, err = io.ReadFull(r, n[:]); err != nil {
			return 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(n[:]))
	case 127:
		var n [8]byte
		if _, err = io.ReadFull(r, n[:]); err != nil {
			return 0, nil, err
		}
		length = binary.BigEndian.Uint64(n[:])
	}
	if length > frameLimit {
		return 0, nil, errors.New("too long")
	}
	var mask [4]byte
	if masked {
		if _, err = io.ReadFull(r, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	data = make([]byte, length)
	if _, err = io.ReadFull(r, data); err != nil {
		return 0, nil, err
	}
	if masked {
		for i := range data {
			data[i] ^= mask[i%4]
		}
	}
	return head[0] & 0x0f, data, nil
}

// writeFrame sends a short message unmasked, as a server does.
func writeFrame(w io.Writer, opcode byte, data []byte) error {
	out := []byte{0x80 | opcode}
	switch {
	case len(data) < 126:
		out = append(out, byte(len(data)))
	case len(data) <= 0xffff:
		out = binary.BigEndian.AppendUint16(append(out, 126), uint16(len(data)))
	default:
		return errors.New("too long")
	}
	_, err := w.Write(append(out, data...))
	return err
}
