package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

type fake struct {
	mu     sync.Mutex
	done   []string
	values []float64
}

func (f *fake) State() (State, error) {
	return State{Title: "Velvet Hours", Artist: "The Quiet Lines", Playing: true, Position: 62, Duration: 215, Volume: 0.7,
		Queue: []Song{{"q1", "Paper Boats", "Halo Park"}, {"q2", "Low Tide", "Ferns"}}}, nil
}
func (f *fake) Do(command string, value float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.done, f.values = append(f.done, command), append(f.values, value)
	return nil
}
func (f *fake) Cover() string { return "" }
func (f *fake) Search(context.Context, string) ([]Song, error) {
	return []Song{{"s1", "Found Song", "Someone"}}, nil
}
func (f *fake) Play(id string) error { return f.Do("song "+id, 0) }
func (f *fake) commands() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.done)
}

func start(t *testing.T, o Options) (*Server, *fake, *httptest.Server) {
	f := &fake{}
	s := New(f, "Desk", "secret")
	s.options = o
	web := httptest.NewServer(s.Handler())
	t.Cleanup(web.Close)
	return s, f, web
}

func TestThePageNeedsTheKey(t *testing.T) {
	_, f, web := start(t, Options{Web: true})
	ask := func(method, path, key, host, body string) (int, string) {
		r, _ := http.NewRequest(method, web.URL+path, strings.NewReader(body))
		if key != "" {
			r.Header.Set("X-MuseFlow-Key", key)
		}
		if host != "" {
			r.Host = host
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		out, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(out)
	}
	if code, page := ask("GET", "/", "", "", ""); code != 200 || !strings.Contains(page, "MuseFlow remote") {
		t.Fatal(code)
	}
	for _, key := range []string{"", "guess"} {
		if code, _ := ask("GET", "/api/state", key, "", ""); code != 401 {
			t.Fatalf("key %q got %d", key, code)
		}
		if code, _ := ask("POST", "/api/do", key, "", `{"command":"next"}`); code != 401 {
			t.Fatal(code)
		}
	}
	// A web site that points its own name at this PC.
	if code, _ := ask("GET", "/api/state", "secret", "evil.example:45872", ""); code != 403 {
		t.Fatal(code)
	}
	if code, out := ask("GET", "/api/state", "secret", "", ""); code != 200 || !strings.Contains(out, "Velvet Hours") || !strings.Contains(out, `"computer":"Desk"`) {
		t.Fatal(code, out)
	}
	ask("POST", "/api/do", "secret", "", `{"command":"volume","value":0.4}`)
	ask("POST", "/api/do", "secret", "", `{"command":"song","id":"q2"}`)
	if got := f.commands(); !slices.Equal(got, []string{"volume", "song q2"}) {
		t.Fatal(got)
	}
	if code, out := ask("GET", "/api/search?q=x", "secret", "", ""); code != 200 || !strings.Contains(out, "Found Song") {
		t.Fatal(code, out)
	}
	// The phone app's socket is its own switch.
	if code, _ := ask("GET", "/ws", "", "", ""); code != 403 {
		t.Fatal(code)
	}
}

func TestOnlyTheLocalNetwork(t *testing.T) {
	s := New(&fake{}, "Desk", "secret")
	s.options = Options{Web: true}
	for from, want := range map[string]int{"192.168.1.9:5000": 200, "[fe80::1]:5000": 200, "8.8.8.8:5000": 403, "nonsense": 403} {
		r := httptest.NewRequest("GET", "http://192.168.1.2/", nil)
		r.RemoteAddr = from
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s: %d", from, w.Code)
		}
	}
}

// The phone app's own words, sent unmasked as it sends them.
func TestMuseFlowConnect(t *testing.T) {
	_, f, web := start(t, Options{PhoneApp: true})
	conn, err := net.Dial("tcp", web.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	io.WriteString(conn, "GET /ws HTTP/1.1\r\nHost: "+web.Listener.Addr().String()+"\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Key: bXVzZWZsb3ctY29ubmVjdC0xNmI=\r\nSec-WebSocket-Version: 13\r\n\r\n")
	in := bufio.NewReader(conn)
	head := ""
	for !strings.HasSuffix(head, "\r\n\r\n") {
		line, err := in.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		head += line
	}
	if !strings.Contains(head, "101") || !strings.Contains(head, "Sec-WebSocket-Accept: ") {
		t.Fatal(head)
	}
	send := func(text string) {
		if err := writeFrame(conn, 0x1, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	send(`{"type":"PING","revision":1,"payload":{"t1":123}}`)
	_, data, err := readFrame(in)
	var pong message
	if err != nil || json.Unmarshal(data, &pong) != nil || pong.Type != "PONG" || pong.Payload["t1"] != float64(123) {
		t.Fatal(string(data), err)
	}
	for _, m := range []string{"PAUSE", "PLAY", "NEXT", "PREVIOUS"} {
		send(`{"type":"` + m + `","revision":2,"payload":{}}`)
	}
	send(`{"type":"SEEK","revision":3,"payload":{"positionMs":90500}}`)
	send(`{"type":"PING","revision":4,"payload":{"t1":1}}`) // wait for the rest
	if _, _, err := readFrame(in); err != nil {
		t.Fatal(err)
	}
	if got := f.commands(); !slices.Equal(got, []string{"pause", "play", "next", "previous", "seek"}) || f.values[4] != 90.5 {
		t.Fatal(got, f.values)
	}

	// A web page in a browser cannot use it.
	r, _ := http.NewRequest("GET", web.URL+"/ws", nil)
	r.Header.Set("Upgrade", "websocket")
	r.Header.Set("Sec-WebSocket-Key", "x")
	r.Header.Set("Origin", "https://example.com")
	resp, err := http.DefaultClient.Do(r)
	if err != nil || resp.StatusCode != 403 {
		t.Fatal(resp.StatusCode, err)
	}
}

func TestDiscovery(t *testing.T) {
	s := newService("Desk PC.local", 45872)
	if s.instance != "MuseFlow-Desk-PC-local._museflow-connect._tcp.local." {
		t.Fatal(s.instance)
	}
	ask := func(name string, kind dnsmessage.Type, legacy bool) *dnsmessage.Message {
		q := dnsmessage.Message{Header: dnsmessage.Header{ID: 7}, Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(name), Type: kind, Class: dnsmessage.ClassINET}}}
		packet, err := q.Pack()
		if err != nil {
			t.Fatal(err)
		}
		out := s.answer(packet, net.IPv4(192, 168, 1, 5), legacy)
		if out == nil {
			return nil
		}
		var m dnsmessage.Message
		if err := m.Unpack(out); err != nil {
			t.Fatal(err)
		}
		return &m
	}
	m := ask(serviceType, dnsmessage.TypePTR, false)
	if m == nil || len(m.Answers) != 1 || len(m.Additionals) != 3 || m.Header.ID != 0 || len(m.Questions) != 0 {
		t.Fatalf("%+v", m)
	}
	srv := m.Additionals[0].Body.(*dnsmessage.SRVResource)
	a := m.Additionals[2].Body.(*dnsmessage.AResource)
	if srv.Port != 45872 || srv.Target.String() != s.host || a.A != [4]byte{192, 168, 1, 5} {
		t.Fatal(srv, a)
	}
	if m := ask(s.instance, dnsmessage.TypeSRV, true); m == nil || m.Header.ID != 7 || len(m.Questions) != 1 {
		t.Fatalf("%+v", m)
	}
	if ask("_printer._tcp.local.", dnsmessage.TypePTR, false) != nil {
		t.Fatal("answered for something else")
	}
	if s.answer(s.notice(net.IPv4(192, 168, 1, 5), true), net.IPv4(192, 168, 1, 5), false) != nil {
		t.Fatal("answered an answer")
	}
}

// Serves the page on this PC only, to look at it in a browser.
func TestShowThePage(t *testing.T) {
	address := os.Getenv("MUSEFLOW_REMOTE_PREVIEW")
	if address == "" {
		t.Skip()
	}
	s := New(&fake{}, "Desk", "secret")
	s.options = Options{Web: true}
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	go http.Serve(listener, s.Handler())
	time.Sleep(3 * time.Minute)
}
