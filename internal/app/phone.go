package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/qr"
	"museflow/internal/remote"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

// Control from a phone: the settings, the panel that shows the code, and the
// app as the remote sees it.

type phoneState struct {
	open    bool
	server  *remote.Server
	keyFile string
	problem string
	// found are the songs of the phone's last search.
	found     map[string]ytm.Item
	coded     string
	code      *qr.Code
	addresses []string
}

var phoneIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="6.5" y="2.5" width="11" height="19" rx="2.5"/><path d="M10.5 18h3"/></svg>`))

// joinPhone prepares the remote; keyFile keeps the key the phone's bookmark
// holds.
func (a *App) joinPhone(keyFile string) {
	key, err := os.ReadFile(keyFile)
	if err != nil || len(key) < 16 {
		key = []byte(remote.NewKey())
		if err := os.WriteFile(keyFile, key, 0o600); err != nil {
			log.Printf("keeping the remote's key: %v", err)
		}
	}
	computer, err := os.Hostname()
	if err != nil {
		computer = "PC"
	}
	a.phone.keyFile = keyFile
	a.phone.server = remote.New(desk{a}, computer, strings.TrimSpace(string(key)))
	a.phone.server.Style = remoteStyle()
	a.applyPhone()
}

// remoteStyle colours the phone's page as the app is.
func remoteStyle() string {
	s := theme.New(theme.Seed, true)
	hex := func(c ui.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
	return ":root{--bg:" + hex(s.Background) + ";--card:" + hex(s.SurfaceLow) + ";--high:" + hex(s.SurfaceHighest) +
		";--on:" + hex(s.OnSurface) + ";--soft:" + hex(s.OnSurfaceVariant) + ";--primary:" + hex(s.Primary) + ";--onprimary:" + hex(s.OnPrimary) + "}"
}

// applyPhone starts or stops listening to match the settings.
func (a *App) applyPhone() {
	p := &a.phone
	if p.server == nil {
		return
	}
	settings := a.lib.Settings()
	p.problem = ""
	if err := p.server.Apply(remote.Options{Web: settings.RemoteWeb, PhoneApp: settings.PhoneConnect}); err != nil {
		log.Printf("phone control: %v", err)
		p.problem = err.Error()
	}
	p.addresses, p.coded, p.code = p.server.Addresses(), "", nil
}

func (a *App) openPhone() {
	a.phone.open = true
	// The network may have changed since it was switched on.
	if a.phone.server != nil {
		a.phone.addresses = a.phone.server.Addresses()
	}
}

// newPhoneKey makes pages opened before stop working.
func (a *App) newPhoneKey() {
	key := remote.NewKey()
	if err := os.WriteFile(a.phone.keyFile, []byte(key), 0o600); err != nil {
		a.say("Could not save the new code: " + err.Error())
		return
	}
	a.phone.server.SetKey(key)
	a.phone.addresses = a.phone.server.Addresses()
	a.say("Made a new code. Phones must scan it again.")
}

func (a *App) phoneDialog(c *ui.Context, s theme.Scheme) {
	panel := ui.Modal(c, &a.phone.open, func() {
		p := &a.phone
		ui.Column(c.Key("phone")).Width(560).Gap(16).Padding(24).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				line(c, "Control from your phone", 22, 800, s.OnSurface).Grow(1)
				if button(c, "phone-done", "Done", nil, s.Primary, s.OnPrimary).Clicked() {
					p.open = false
				}
			})
			if p.server == nil {
				text(c, "Not available here.", 13.5, 500, s.OnSurfaceVariant)
				return
			}
			settings := a.lib.Settings()
			option := func(key, label, note string, value bool, set func(bool)) {
				ui.Row(c.Key(key)).Gap(12).AlignItems(ui.Start).Children(func() {
					on := value
					if ui.Switch(c, &on).Label(label).Changed() {
						set(on)
						a.lib.SetSettings(settings)
						a.save()
						a.applyPhone()
					}
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						text(c, label, 14.5, 800, s.OnSurface)
						text(c, note, 12.5, 500, s.OnSurfaceVariant)
					})
				})
			}
			option("web", "Remote in the phone's browser", "Play, pause, seek, volume, queue and search. Works on any phone; only one that scanned your code can use it.",
				settings.RemoteWeb, func(on bool) { settings.RemoteWeb = on })
			if settings.RemoteWeb && len(p.addresses) > 0 {
				address := p.addresses[0]
				if p.coded != address {
					p.coded = address
					p.code, _ = qr.Encode(address)
				}
				ui.Row(c.Key("code")).Gap(18).AlignItems(ui.Center).Children(func() {
					drawCode(c, p.code, 184)
					ui.Column(c).Grow(1).MinWidth(0).Gap(10).Children(func() {
						text(c, "Point your phone's camera at the code, with the phone on the same Wi-Fi as this PC. Then “Add to Home screen” to keep it.", 13, 600, s.OnSurface)
						ui.Row(c).Gap(8).Children(func() {
							if button(c, "phone-copy", "Copy address", nil, s.SurfaceHighest, s.OnSurface).Clicked() && a.imports.copy != nil {
								a.imports.copy(address)
								a.say("Copied")
							}
							if button(c, "phone-renew", "New code", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
								a.newPhoneKey()
							}
						})
					})
				})
			}
			option("app", "MuseFlow on your Android phone", "In the phone app: Listen Together, MuseFlow Connect, Scan LAN, Connect. Its buttons are previous, play, pause and next. It has no code, so while this is on anyone on your Wi-Fi can press them.",
				settings.PhoneConnect, func(on bool) { settings.PhoneConnect = on })
			if p.problem != "" {
				text(c, p.problem, 13, 700, rose)
			}
			if settings.RemoteWeb || settings.PhoneConnect {
				text(c, "If Windows asks whether MuseFlow may use the network, allow it on private networks. Use this on networks you trust.", 12, 500, s.OnSurfaceVariant)
			}
		})
	})
	dialog(panel, s)
}

// drawCode draws a QR code, black on white with its quiet border.
func drawCode(c *ui.Context, code *qr.Code, side float32) {
	ui.Box(c).Size(side, side).Shrink(0).Label("Code to scan").Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, ui.Hex("#ffffff"), 12)
		if code == nil {
			return
		}
		// Whole points keep the modules' edges sharp.
		unit := float32(int(r.W / float32(code.Size+6)))
		start := (r.W - unit*float32(code.Size)) / 2
		for y := range code.Size {
			for x := range code.Size {
				if code.Dark(x, y) {
					p.Fill(ui.Rect{X: r.X + start + unit*float32(x), Y: r.Y + start + unit*float32(y), W: unit, H: unit}, ui.Hex("#000000"), 0)
				}
			}
		}
	})
}

// ----- the app as the remote sees it -----

type desk struct{ a *App }

// run does fn on the UI thread and waits for it. through is a.update, which
// draws afterwards, or a.onMain, which does not.
func run[T any](through func(func()), fn func() T) (T, error) {
	done := make(chan T, 1)
	through(func() { done <- fn() })
	select {
	case v := <-done:
		return v, nil
	case <-time.After(5 * time.Second):
		var zero T
		return zero, errors.New("MuseFlow is busy")
	}
}

func (d desk) State() (remote.State, error) {
	a := d.a
	return run(a.onMain, func() remote.State {
		s := remote.State{Volume: a.volume, Shuffle: a.shuffle, Repeat: int(a.repeat), Loading: a.loading != 0, Queue: []remote.Song{}}
		if a.muted {
			s.Volume = 0
		}
		for i := a.index + 1; i < len(a.queue) && len(s.Queue) < 40; i++ {
			if t, ok := a.track(a.queue[i]); ok {
				s.Queue = append(s.Queue, remote.Song{ID: "q" + strconv.Itoa(i), Title: t.Title, Artist: t.Artist})
			}
		}
		t, ok := a.track(a.current)
		if !ok {
			return s
		}
		s.Title, s.Artist, s.Album, s.Liked = t.Title, t.Artist, t.Album, t.Liked
		s.Playing, s.Position, s.Duration = a.player.Playing(), a.position(), t.Seconds
		if file := a.coverFile(); file != "" {
			s.Cover = strconv.Itoa(t.ID) + "|" + strconv.Itoa(len(file))
		}
		return s
	})
}

// coverFile is the current song's picture on disk, made if it is missing.
func (a *App) coverFile() string {
	t, ok := a.track(a.current)
	if !ok || a.art == nil {
		return ""
	}
	path, stamp := artOf(t)
	if path == "" {
		return ""
	}
	a.art.Get(path, stamp, 512)
	return a.art.File(path, stamp)
}

func (d desk) Cover() string {
	file, _ := run(d.a.onMain, d.a.coverFile)
	return file
}

func (d desk) Do(command string, value float64) error {
	a := d.a
	problem, err := run(a.update, func() error {
		switch command {
		case "play":
			if a.loading == 0 && !a.player.Playing() {
				a.toggle()
			}
		case "pause":
			if a.loading != 0 || a.player.Playing() {
				a.toggle()
			}
		case "toggle":
			a.toggle()
		case "next":
			a.next(false)
		case "previous":
			a.previous()
		case "seek":
			a.seekTo(value)
		case "volume":
			a.setVolume(value)
		case "shuffle":
			a.toggleShuffle()
		case "repeat":
			a.repeat = (a.repeat + 1) % 3
		case "like":
			if a.current != 0 {
				a.like(a.current)
			}
		default:
			return errors.New("unknown command")
		}
		return nil
	})
	return errors.Join(err, problem)
}

func (d desk) Search(ctx context.Context, query string) ([]remote.Song, error) {
	a := d.a
	type hit struct {
		songs []remote.Song
		web   bool
	}
	local, err := run(a.onMain, func() hit {
		h := hit{web: a.web(), songs: []remote.Song{}}
		words := strings.Fields(strings.ToLower(query))
		for _, id := range a.lists.all {
			t, _ := a.track(id)
			text := strings.ToLower(t.Title + " " + t.Artist + " " + t.Album)
			matches := true
			for _, w := range words {
				matches = matches && strings.Contains(text, w)
			}
			if matches && len(h.songs) < 10 {
				h.songs = append(h.songs, remote.Song{ID: "lib:" + strconv.Itoa(id), Title: t.Title, Artist: t.Artist})
			}
		}
		return h
	})
	if err != nil || !local.web {
		return local.songs, err
	}
	sections, searchErr := a.yt.Search(ctx, query, ytm.Songs)
	if searchErr != nil {
		log.Printf("searching for the phone: %v", searchErr)
		return local.songs, nil // what is on the PC is still useful
	}
	return run(a.onMain, func() []remote.Song {
		a.phone.found = map[string]ytm.Item{}
		out := local.songs
		for _, section := range sections {
			for _, item := range section.Items {
				if item.Kind == ytm.Song && len(a.phone.found) < 20 {
					id := "yt:" + item.VideoID
					a.phone.found[id] = item
					out = append(out, remote.Song{ID: id, Title: item.Title, Artist: item.Artist})
				}
			}
		}
		return out
	})
}

func (d desk) Play(id string) error {
	a := d.a
	problem, err := run(a.update, func() error {
		gone := errors.New("that song is no longer there")
		switch {
		case strings.HasPrefix(id, "q"):
			i, err := strconv.Atoi(id[1:])
			if err != nil || i < 0 || i >= len(a.queue) {
				return gone
			}
			a.playIndex(i)
		case strings.HasPrefix(id, "lib:"):
			n, err := strconv.Atoi(id[4:])
			if _, ok := a.track(n); err != nil || !ok {
				return gone
			}
			a.playList([]int{n}, 0)
		default:
			item, ok := a.phone.found[id]
			if !ok {
				return gone
			}
			a.playSong(item)
		}
		return nil
	})
	return errors.Join(err, problem)
}
