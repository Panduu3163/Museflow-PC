package app

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/fsutil"
	"museflow/internal/icons"
	"museflow/internal/lastfm"
	"museflow/internal/library"
	"museflow/internal/theme"
)

// Last.fm scrobbling. A play counts after half the song or four minutes, for
// songs over half a minute, which is Last.fm's own rule. Plays that could not
// be sent wait in a file.

const (
	scrobbleMin   = 30 * time.Second
	scrobbleMost  = 4 * time.Minute
	scrobbleKept  = 500
	approveFor    = 10 * time.Minute
	approveEvery  = 3 * time.Second
	scrobbleRetry = 5 * time.Minute
)

// lastfmAccount is what is sealed on disk.
type lastfmAccount struct {
	Key, Secret, Session, Name string
}

type scrobbling struct {
	// vault and queueFile are nil and empty where nothing is kept.
	vault     vault
	queueFile string
	root      string // the service, in tests
	account   lastfmAccount

	draftKey, draftSecret string
	connecting            bool
	stopConnect           context.CancelFunc

	// The song being listened to.
	song    int
	play    lastfm.Play
	heard   time.Duration
	at      float64
	last    time.Time
	counted bool

	waiting []lastfm.Play
	sending bool
	retryAt time.Time
}

func (s *scrobbling) client() *lastfm.Client {
	return &lastfm.Client{Key: s.account.Key, Secret: s.account.Secret, Root: s.root}
}

func (s *scrobbling) on() bool { return s.account.Session != "" }

// openScrobbling reads the account and what is still waiting to be sent.
func (a *App) openScrobbling(keep vault, queueFile string) {
	f := &a.lastfm
	f.vault, f.queueFile = keep, queueFile
	if value, err := keep.Load(); err == nil {
		if err := json.Unmarshal([]byte(value), &f.account); err != nil {
			log.Printf("reading the Last.fm account: %v", err)
		}
	}
	if data, err := os.ReadFile(queueFile); err == nil {
		if err := json.Unmarshal(data, &f.waiting); err != nil {
			log.Printf("reading the plays waiting for Last.fm: %v", err)
		}
	}
}

// keepLastfm seals the account as it now is, and says whether that worked.
func (a *App) keepLastfm() bool {
	f := &a.lastfm
	if f.vault == nil {
		return true
	}
	var err error
	if f.account == (lastfmAccount{}) {
		err = f.vault.Delete()
	} else {
		data, _ := json.Marshal(f.account)
		err = f.vault.Save(string(data))
	}
	if err != nil {
		a.say("The Last.fm account could not be saved: " + vaultProblem(err))
	}
	return err == nil
}

// saveLastfmKey keeps the key just typed. One that cannot be kept is asked for
// again, not called saved.
func (a *App) saveLastfmKey() {
	f := &a.lastfm
	key, secret := strings.TrimSpace(f.draftKey), strings.TrimSpace(f.draftSecret)
	if key == "" || secret == "" {
		a.say("Last.fm gives both a key and a shared secret")
		return
	}
	f.account = lastfmAccount{Key: key, Secret: secret}
	if !a.keepLastfm() {
		f.account = lastfmAccount{}
		return
	}
	f.draftKey, f.draftSecret = "", ""
}

func (a *App) keepWaiting() {
	f := &a.lastfm
	if f.queueFile == "" {
		return
	}
	data, err := json.Marshal(f.waiting)
	if err == nil {
		err = fsutil.WriteFileAtomic(f.queueFile, data)
	}
	if err != nil {
		log.Printf("keeping the plays waiting for Last.fm: %v", err)
	}
}

// scrobble follows the song playing; it runs with the regular tick.
func (a *App) scrobble() {
	f := &a.lastfm
	if !f.on() {
		return
	}
	now := time.Now()
	if len(f.waiting) > 0 && !f.sending && now.After(f.retryAt) {
		a.sendPlays()
	}
	if !a.player.Playing() || a.unheard() {
		f.last = time.Time{}
		return
	}
	t, ok := a.track(a.current)
	if !ok {
		return
	}
	position := a.position()
	// Another song, or the same one begun again.
	if t.ID != f.song || position < 3 && f.at > position+10 {
		f.song, f.heard, f.counted, f.last = t.ID, 0, false, time.Time{}
		f.play = a.asPlay(t, now.Add(-time.Duration(position*float64(time.Second))))
		a.showNowPlaying(f.play)
	}
	if gap := now.Sub(f.last); !f.last.IsZero() && gap < 2*time.Second {
		f.heard += gap
	}
	f.last, f.at = now, position
	length := time.Duration(t.Seconds * float64(time.Second))
	if f.counted || length <= scrobbleMin || f.heard < min(length/2, scrobbleMost) || f.play.Artist == "" {
		return
	}
	f.counted = true
	f.waiting = append(f.waiting, f.play)
	if extra := len(f.waiting) - scrobbleKept; extra > 0 {
		f.waiting = f.waiting[extra:]
	}
	a.keepWaiting()
	f.retryAt = time.Time{}
}

// asPlay is a song as Last.fm files it, under its first artist.
func (a *App) asPlay(t library.Track, started time.Time) lastfm.Play {
	artist := t.Artist
	if artists := a.artistsOf(t); len(artists) > 0 {
		artist = artists[0].Name
	}
	return lastfm.Play{Artist: strings.TrimSpace(artist), Title: t.Title, Album: t.Album, Seconds: int(t.Seconds), Started: started}
}

func (a *App) showNowPlaying(p lastfm.Play) {
	if p.Artist == "" || a.lib.Settings().Offline {
		return
	}
	client, session := a.lastfm.client(), a.lastfm.account.Session
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := client.NowPlaying(ctx, session, p); err != nil {
			log.Printf("telling Last.fm what is playing: %v", err)
		}
	})
}

func (a *App) sendPlays() {
	f := &a.lastfm
	if a.lib.Settings().Offline {
		return
	}
	f.sending = true
	batch := slices.Clone(f.waiting[:min(len(f.waiting), lastfm.Batch)])
	client, session := f.client(), f.account.Session
	a.spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := client.Scrobble(ctx, session, batch)
		a.update(func() {
			f := &a.lastfm
			f.sending = false
			switch {
			case lastfm.SignedOut(err):
				f.account.Session, f.account.Name = "", ""
				a.keepLastfm()
				a.say("Last.fm has signed this PC out. Connect again in Settings.")
				return
			case lastfm.Later(err):
				f.retryAt = time.Now().Add(scrobbleRetry)
				log.Printf("scrobbling: %v", err)
				return
			case err != nil:
				// Refused for good: sending them again would not help.
				log.Printf("scrobbling: %v", err)
			}
			// What was sent is at the front, unless the list was dropped.
			if len(f.waiting) >= len(batch) && f.waiting[0] == batch[0] {
				f.waiting = f.waiting[len(batch):]
				a.keepWaiting()
			}
		})
	})
}

// connectLastfm opens the page that allows MuseFlow and waits for it.
func (a *App) connectLastfm() {
	f := &a.lastfm
	if f.connecting {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), approveFor)
	f.connecting, f.stopConnect = true, cancel
	client, open := f.client(), a.openURL
	a.spawn(func() {
		defer cancel()
		var name, session string
		token, err := client.Token(ctx)
		if err == nil && open != nil {
			a.update(func() {
				if err := open(client.AuthURL(token)); err != nil {
					a.say(err.Error())
				}
			})
			for {
				select {
				case <-ctx.Done():
					err = ctx.Err()
				case <-time.After(approveEvery):
					name, session, err = client.Session(ctx, token)
					if lastfm.Waiting(err) {
						continue
					}
				}
				break
			}
		}
		a.update(func() {
			f := &a.lastfm
			if !f.connecting || f.account.Key != client.Key {
				return
			}
			f.connecting = false
			switch {
			case err != nil && ctx.Err() != nil:
				a.say("Last.fm was not allowed in time")
			case err != nil:
				a.say(err.Error())
			default:
				f.account.Name, f.account.Session = name, session
				if a.keepLastfm() {
					a.say("Scrobbling to Last.fm as " + name)
				}
			}
		})
	})
}

func (a *App) stopConnecting() {
	if a.lastfm.stopConnect != nil {
		a.lastfm.stopConnect()
	}
	a.lastfm.connecting = false
}

// lastfmCard is the Last.fm part of the account settings.
func (a *App) lastfmCard(c *ui.Context, s theme.Scheme) {
	f := &a.lastfm
	quiet := func(key, label string, icon *ui.SVG) bool {
		return button(c, key, label, icon, s.SurfaceHighest, s.OnSurface).Clicked()
	}
	switch {
	case f.on():
		note := "Songs you listen to are added to your profile."
		if n := len(f.waiting); n > 0 {
			note = itoa(n) + " plays are waiting to be sent."
		}
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				line(c, "Scrobbling as "+f.account.Name, 14, 800, s.OnSurface)
				text(c, note, 12.5, 500, s.OnSurfaceVariant)
			})
			if quiet("lastfm-off", "Disconnect", icons.X) {
				f.account.Session, f.account.Name = "", ""
				f.waiting = nil
				a.keepLastfm()
				a.keepWaiting()
			}
		})
	case f.connecting:
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			text(c, "Allow MuseFlow on the Last.fm page in your browser; this waits for you.", 13, 600, s.OnSurfaceVariant).Grow(1).MinWidth(0)
			if quiet("lastfm-cancel", "Cancel", icons.X) {
				a.stopConnecting()
			}
		})
	case f.account.Key != "":
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			line(c, "Your key is saved on this PC.", 13, 600, s.OnSurfaceVariant).Grow(1).MinWidth(0)
			if quiet("lastfm-forget", "Remove key", icons.Trash) {
				f.account = lastfmAccount{}
				a.keepLastfm()
			}
			if button(c, "lastfm-connect", "Connect", icons.CaretRight, s.Primary, s.OnPrimary).Clicked() {
				a.connectLastfm()
			}
		})
	default:
		field := func(key, label string, value *string) {
			ui.Row(c.Key(key + "-row")).Height(40).PaddingX(14).AlignItems(ui.Center).Radius(theme.RadiusFull).Background(s.SurfaceHighest).Children(func() {
				ui.TextInputBase(c.Key(key), value).Password().Grow(1).MinWidth(0).FontSize(13.5).TextColor(s.OnSurface).
					Label("Last.fm " + label).Placeholder("Last.fm " + label)
			})
		}
		field("lastfm-key", "API key", &f.draftKey)
		field("lastfm-secret", "shared secret", &f.draftSecret)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if quiet("lastfm-get", "Get a free key", icons.CaretRight) && a.openURL != nil {
				if err := a.openURL(lastfm.KeyPage); err != nil {
					a.say(err.Error())
				}
			}
			if button(c, "lastfm-save", "Save", icons.Download, s.Primary, s.OnPrimary).Clicked() {
				a.saveLastfmKey()
			}
		})
	}
}
