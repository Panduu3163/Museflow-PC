// Package remote lets a phone on the same network control playback: a web
// page that opens from a QR code, and the "MuseFlow Connect" protocol of the
// Android app. Both are off until switched on, and neither answers anything
// that is not on the local network.
package remote

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Port is where the remote listens; the next few are tried when it is taken.
const Port = 45872

// State is what the phone shows.
type State struct {
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Album    string  `json:"album"`
	Playing  bool    `json:"playing"`
	Loading  bool    `json:"loading"`
	Liked    bool    `json:"liked"`
	Shuffle  bool    `json:"shuffle"`
	Repeat   int     `json:"repeat"` // 0 off, 1 all, 2 one
	Position float64 `json:"position"`
	Duration float64 `json:"duration"`
	Volume   float64 `json:"volume"`
	Cover    string  `json:"cover"` // changes when the picture does
	Queue    []Song  `json:"queue"` // what comes next
}

// Song is a line in the queue or in search results.
type Song struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
}

// Player is the app as the remote sees it. Calls come from other goroutines.
type Player interface {
	State() (State, error)
	// Do carries out play, pause, toggle, next, previous, seek, volume,
	// shuffle, repeat or like. value is seconds for seek and 0 to 1 for volume.
	Do(command string, value float64) error
	// Cover is the file of the current song's picture, or "".
	Cover() string
	Search(ctx context.Context, query string) ([]Song, error)
	// Play plays a song from the queue or from the last search.
	Play(id string) error
}

// Options says what is switched on.
type Options struct {
	Web      bool // the page, which needs the key
	PhoneApp bool // the Android app's Connect screen, which has no key
}

// Server answers phones.
type Server struct {
	player Player
	// Name is how the PC is shown to phones.
	Name string
	// Style is CSS that colours the page like the app.
	Style string

	mu       sync.Mutex
	options  Options
	key      string
	listener net.Listener
	server   *http.Server
	finder   *responder
	sockets  []net.Conn
}

// New makes a server; nothing listens until Apply.
func New(player Player, name, key string) *Server {
	return &Server{player: player, Name: name, key: key}
}

// NewKey makes a key for the page's address.
func NewKey() string {
	raw := make([]byte, 16)
	rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}

// SetKey changes the key; pages opened with the old one stop working.
func (s *Server) SetKey(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.key = key
}

// Apply starts, changes or stops the server to match the options.
func (s *Server) Apply(o Options) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.options = o
	if !o.PhoneApp {
		s.stopFinder()
		s.dropSockets()
	}
	if !o.Web && !o.PhoneApp {
		s.stop()
		return nil
	}
	if s.listener == nil {
		var listener net.Listener
		var err error
		for port := Port; port < Port+4; port++ {
			if listener, err = net.Listen("tcp4", ":"+strconv.Itoa(port)); err == nil {
				break
			}
		}
		if err != nil {
			return errors.New("the remote's ports are in use")
		}
		s.listener = listener
		s.server = &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout: 30 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10}
		go s.server.Serve(listener)
	}
	if o.PhoneApp && s.finder == nil {
		finder, err := announce(s.Name, s.listener.Addr().(*net.TCPAddr).Port)
		if err != nil {
			return err
		}
		s.finder = finder
	}
	return nil
}

// Close stops everything.
func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopFinder()
	s.stop()
}

func (s *Server) stop() {
	s.dropSockets()
	if s.server != nil {
		s.server.Close()
		s.server, s.listener = nil, nil
	}
}

func (s *Server) stopFinder() {
	if s.finder != nil {
		s.finder.close()
		s.finder = nil
	}
}

func (s *Server) dropSockets() {
	for _, c := range s.sockets {
		c.Close()
	}
	s.sockets = nil
}

// Addresses are what a phone can open, the likeliest first.
func (s *Server) Addresses() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return nil
	}
	port := s.listener.Addr().(*net.TCPAddr).Port
	var out []string
	for _, n := range networks() {
		out = append(out, "http://"+net.JoinHostPort(n.ip.String(), strconv.Itoa(port))+"/#"+s.key)
	}
	return out
}

type network struct {
	ifi  net.Interface
	ip   net.IP
	mask *net.IPNet
	rank int
}

// networks are the local ones this PC is on, home Wi-Fi ranges first and
// virtual machines' adapters left out.
func networks() []network {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []network
	for _, ifi := range interfaces {
		name := strings.ToLower(ifi.Name)
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 ||
			slices.ContainsFunc([]string{"vethernet", "virtualbox", "vmware", "wsl", "docker"}, func(v string) bool { return strings.Contains(name, v) }) {
			continue
		}
		addresses, err := ifi.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addresses {
			mask, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := mask.IP.To4()
			if ip == nil || !ip.IsPrivate() {
				continue
			}
			rank := 2
			switch ip[0] {
			case 192:
				rank = 0
			case 10:
				rank = 1
			}
			out = append(out, network{ifi, ip, mask, rank})
		}
	}
	slices.SortStableFunc(out, func(x, y network) int { return x.rank - y.rank })
	return out
}

// local says whether an address is on this PC or the local network.
func local(host string) bool {
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

//go:embed page.html
var page string

// Handler serves the page, its calls and the phone app's socket.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if !s.enabled().Web {
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src blob:; connect-src 'self'; frame-ancestors 'none'")
		io.WriteString(w, strings.Replace(page, "/*style*/", s.Style, 1))
	})
	mux.HandleFunc("GET /api/state", s.guard(func(w http.ResponseWriter, r *http.Request) {
		state, err := s.player.State()
		reply(w, struct {
			State
			Computer string `json:"computer"`
		}{state, s.Name}, err)
	}))
	mux.HandleFunc("POST /api/do", s.guard(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Command string  `json:"command"`
			Value   float64 `json:"value"`
			ID      string  `json:"id"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		var err error
		if body.Command == "song" {
			err = s.player.Play(body.ID)
		} else {
			err = s.player.Do(body.Command, body.Value)
		}
		reply(w, struct{}{}, err)
	}))
	mux.HandleFunc("GET /api/cover", s.guard(func(w http.ResponseWriter, r *http.Request) {
		file := s.player.Cover()
		if file == "" {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, file)
	}))
	mux.HandleFunc("GET /api/search", s.guard(func(w http.ResponseWriter, r *http.Request) {
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		if query == "" || len(query) > 200 {
			reply(w, []Song{}, nil)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		songs, err := s.player.Search(ctx, query)
		reply(w, songs, err)
	}))
	mux.HandleFunc("GET /ws", s.socket)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only the local network, addressed by number: a web site that points
		// its own name at this PC gets nothing.
		from, _, _ := net.SplitHostPort(r.RemoteAddr)
		to, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			to = r.Host
		}
		if !local(from) || to != "localhost" && !local(to) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) enabled() Options {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.options
}

// guard asks for the key. It travels in a header, which another site's page
// cannot send here.
func (s *Server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		key, on := s.key, s.options.Web
		s.mu.Unlock()
		if !on {
			http.NotFound(w, r)
			return
		}
		if key == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-MuseFlow-Key")), []byte(key)) != 1 {
			http.Error(w, "wrong key", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func reply(w http.ResponseWriter, value any, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(value)
}
