package signin

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// A small WebSocket client, enough to talk to the browser's DevTools on this
// computer: whole text messages, no compression.

const messageLimit = 16 << 20

type socket struct {
	conn net.Conn
	in   *bufio.Reader
}

func dial(ctx context.Context, address, path string) (*socket, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	key := make([]byte, 16)
	_, _ = rand.Read(key)
	secret := base64.StdEncoding.EncodeToString(key)
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_, err = io.WriteString(conn, "GET "+path+" HTTP/1.1\r\nHost: "+address+
		"\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: "+secret+"\r\n\r\n")
	if err != nil {
		conn.Close()
		return nil, err
	}
	in := bufio.NewReader(conn)
	resp, err := http.ReadResponse(in, &http.Request{Method: http.MethodGet})
	if err != nil {
		conn.Close()
		return nil, err
	}
	sum := sha1.Sum([]byte(secret + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	if resp.StatusCode != http.StatusSwitchingProtocols || !strings.EqualFold(resp.Header.Get("Upgrade"), "websocket") ||
		resp.Header.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(sum[:]) {
		conn.Close()
		return nil, errors.New("the browser refused the connection")
	}
	return &socket{conn: conn, in: in}, nil
}

func (s *socket) Close() { _ = s.conn.Close() }

// frame sends one frame; a client must mask what it sends.
func (s *socket) frame(opcode byte, payload []byte) error {
	head := []byte{0x80 | opcode}
	switch n := len(payload); {
	case n < 126:
		head = append(head, 0x80|byte(n))
	case n <= 0xffff:
		head = binary.BigEndian.AppendUint16(append(head, 0x80|126), uint16(n))
	default:
		head = binary.BigEndian.AppendUint64(append(head, 0x80|127), uint64(n))
	}
	mask := make([]byte, 4)
	_, _ = rand.Read(mask)
	head = append(head, mask...)
	for i, b := range payload {
		head = append(head, b^mask[i%4])
	}
	_, err := s.conn.Write(head)
	return err
}

func (s *socket) send(message []byte) error { return s.frame(1, message) }

// receive reads the next whole message, answering pings on the way.
func (s *socket) receive() ([]byte, error) {
	var message []byte
	for {
		var head [2]byte
		if _, err := io.ReadFull(s.in, head[:]); err != nil {
			return nil, err
		}
		final, opcode := head[0]&0x80 != 0, head[0]&0x0f
		if head[1]&0x80 != 0 {
			return nil, errors.New("the browser sent a masked frame")
		}
		n := uint64(head[1] & 0x7f)
		switch n {
		case 126:
			var ext [2]byte
			if _, err := io.ReadFull(s.in, ext[:]); err != nil {
				return nil, err
			}
			n = uint64(binary.BigEndian.Uint16(ext[:]))
		case 127:
			var ext [8]byte
			if _, err := io.ReadFull(s.in, ext[:]); err != nil {
				return nil, err
			}
			n = binary.BigEndian.Uint64(ext[:])
		}
		if n > messageLimit || uint64(len(message))+n > messageLimit {
			return nil, errors.New("the browser sent too much")
		}
		payload := make([]byte, n)
		if _, err := io.ReadFull(s.in, payload); err != nil {
			return nil, err
		}
		switch opcode {
		case 0, 1, 2:
			message = append(message, payload...)
			if final {
				return message, nil
			}
		case 8:
			return nil, io.EOF
		case 9:
			if err := s.frame(10, payload); err != nil {
				return nil, err
			}
		}
	}
}
