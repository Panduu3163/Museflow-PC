package app

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"

	"museflow/internal/fsutil"
	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/lyrics"
	"museflow/internal/signin"
	"museflow/internal/theme"
)

// Under each lyric line go the same words in English letters, for the Indian
// languages, Urdu and the alphabets that can be sounded out, and a translation,
// for other languages: see the lyrics package for which line gets what.

type underState struct {
	// first, count, set and offline are what roman and more were made from.
	first   *lyrics.Line
	count   int
	set     library.Under
	offline bool

	roman, more []string
	// busy while the service is asked; noKey and problem say why nothing came.
	busy, noKey bool
	problem     string
	run         int

	// draft is a key being typed in Settings, and saved which services have one.
	draft string
	saved map[string]bool
}

// lyricUnder returns what goes under each line of words, asking a translation
// service in the background when lines are in another language.
func (a *App) lyricUnder(words lyrics.Lyrics) (roman, more []string) {
	if len(words.Lines) == 0 {
		return nil, nil
	}
	st := a.lib.Settings()
	u := &a.under
	if u.first == &words.Lines[0] && u.count == len(words.Lines) && u.set == st.Under && u.offline == st.Offline {
		return u.roman, u.more
	}
	set := st.Under
	// Showing and hiding changes nothing that was made.
	before := u.set
	before.Hidden = set.Hidden
	if u.first == &words.Lines[0] && u.count == len(words.Lines) && before == set && u.offline == st.Offline {
		u.set = set
		return u.roman, u.more
	}
	u.first, u.count, u.set, u.offline = &words.Lines[0], len(words.Lines), set, st.Offline
	u.busy, u.noKey, u.problem = false, false, ""
	u.run++

	lines := make([]string, len(words.Lines))
	for i, l := range words.Lines {
		lines[i] = l.Text
	}
	to := lyrics.LanguageFor(set.To)
	hinglish, foreign := lyrics.Under(lines, to.Code)
	u.roman, u.more = make([]string, len(lines)), make([]string, len(lines))
	if !set.NoRoman {
		u.roman = hinglish
	}
	// Other alphabets: many can be sounded out here, the rest only by a
	// language model.
	var unsounded []int
	for i, line := range lines {
		if hinglish[i] != "" || !strings.ContainsFunc(line, foreignLetter) {
			continue
		}
		if out := lyrics.SoundOut(line); out != "" {
			if !set.NoRoman {
				u.roman[i] = out
			}
		} else if set.AllScripts {
			unsounded = append(unsounded, i)
		}
	}
	if set.NoTranslate {
		foreign = nil
	}
	if st.Offline || a.translate == nil || a.keys == nil || len(foreign)+len(unsounded) == 0 {
		return u.roman, u.more
	}

	service := lyrics.TranslatorFor(set.Service)
	type job struct {
		at   []int
		text []string
		ask  lyrics.Ask
		out  []string
	}
	var jobs []job
	add := func(at []int, ask lyrics.Ask) {
		if len(at) == 0 {
			return
		}
		text := make([]string, len(at))
		for n, i := range at {
			text[n] = lines[i]
		}
		jobs = append(jobs, job{at: at, text: text, ask: ask})
	}
	add(foreign, lyrics.Ask{To: to, Literal: set.Literal})
	if service.Model != "" {
		add(unsounded, lyrics.Ask{To: to, Sound: true})
	}
	if len(jobs) == 0 {
		return u.roman, u.more
	}
	u.busy = true
	run, keys, translate := u.run, a.keys(service.ID), a.translate
	folder := filepath.Join(filepath.Dir(a.libraryFile), "lyrics", "under")
	a.spawn(func() {
		var key string
		var failed error
		for n := range jobs {
			j := &jobs[n]
			// Asked once, a song is kept.
			sum := sha1.Sum([]byte(strings.Join(append([]string{service.ID, service.Model, j.ask.To.Code,
				strconv.FormatBool(j.ask.Literal), strconv.FormatBool(j.ask.Sound)}, j.text...), "\x00")))
			kept := filepath.Join(folder, hex.EncodeToString(sum[:])+".json")
			if data, err := os.ReadFile(kept); err == nil && json.Unmarshal(data, &j.out) == nil && len(j.out) == len(j.text) {
				continue
			}
			j.out = nil
			if key == "" {
				if key, failed = keys.Load(); failed != nil {
					break
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			j.out, failed = translate(ctx, service, key, j.text, j.ask)
			cancel()
			if failed != nil {
				break
			}
			if data, err := json.Marshal(j.out); err == nil && os.MkdirAll(folder, 0o700) == nil {
				_ = fsutil.WriteFileAtomic(kept, data)
			}
		}
		a.update(func() {
			// Another song, or other choices, may have come meanwhile.
			if a.under.run != run {
				return
			}
			a.under.busy = false
			roman, more := slices.Clone(a.under.roman), slices.Clone(a.under.more)
			for _, j := range jobs {
				for n, i := range j.at {
					if n >= len(j.out) || lyrics.SameWords(j.out[n], lines[i]) {
						continue // "Hey, yeah" under "Hey, yeah" says nothing
					}
					if j.ask.Sound {
						roman[i] = j.out[n]
					} else {
						more[i] = j.out[n]
					}
				}
			}
			a.under.roman, a.under.more = roman, more
			switch {
			case errors.Is(failed, signin.ErrNone):
				a.under.noKey = true
			case failed != nil:
				log.Printf("translating lyrics: %v", failed)
				a.under.problem = failed.Error()
			}
		})
	})
	return u.roman, u.more
}

// foreignLetter is a letter English readers cannot read and that is not left
// alone: Bangla is, as on the phone.
func foreignLetter(r rune) bool {
	return unicode.IsLetter(r) && !unicode.In(r, unicode.Latin, unicode.Bengali, unicode.Common)
}

// underAgain makes the lines anew: after a key is added, or to try once more.
func (a *App) underAgain() { a.under.first = nil }

func at(lines []string, i int) string {
	if i < 0 || i >= len(lines) {
		return ""
	}
	return lines[i]
}

// underLine writes what goes under line i.
func underLine(c *ui.Context, s theme.Scheme, i int, roman, more []string, big float32, align ui.Align, sung bool) {
	alpha, weight := float32(0.68), 600
	if sung {
		alpha, weight = 0.92, 700
	}
	english, meant := at(roman, i), at(more, i)
	if english != "" && !lyrics.SameWords(english, meant) {
		text(c, english, max(13, big*0.6), 600, s.OnSurface.Alpha(alpha)).TextAlign(align).LineHeight(1.35)
	}
	if meant != "" {
		// A translation is tinted, to set it apart from the words sung.
		ink := s.Primary
		if s.Dark {
			ink = ink.Mix(white, 0.45)
		}
		text(c, meant, max(13, big*0.62), weight, ink.Alpha(alpha)).TextAlign(align).LineHeight(1.35)
	}
}

// underBar is the row above the lyrics: showing and hiding what is under the
// lines, and saying why a translation has not come.
func (a *App) underBar(c *ui.Context, s theme.Scheme, roman, more []string) {
	u := &a.under
	full := func(lines []string) bool { return slices.ContainsFunc(lines, func(l string) bool { return l != "" }) }
	translated := full(more)
	if !translated && !full(roman) && !u.busy && !u.noKey && u.problem == "" {
		return
	}
	ui.Row(c.Key("under-bar")).Height(36).Shrink(0).PaddingX(12).Gap(8).Justify(ui.End).AlignItems(ui.Center).Children(func() {
		switch {
		case u.busy:
			a.loader(c, s, "translating", 18)
			line(c, "Translating…", 12.5, 700, s.OnSurface.Alpha(0.6))
		case u.noKey:
			if smallChip(c, s, "set-up", "Set up translation", false) {
				a.showSettings("Lyrics")
			}
		case u.problem != "":
			ui.Icon(c, icons.Info).FontSize(16).TextColor(s.OnSurface.Alpha(0.6))
			line(c, capitalised(u.problem), 12.5, 600, s.OnSurface.Alpha(0.6)).MinWidth(0)
			if smallChip(c, s, "again", "Try again", false) {
				a.underAgain()
			}
		}
		if translated || full(roman) {
			label := "English letters"
			if translated {
				label = "Translation"
			}
			if smallChip(c, s, "under-shown", label, !u.set.Hidden) {
				st := a.lib.Settings()
				st.Under.Hidden = !st.Under.Hidden
				a.lib.SetSettings(st)
				a.save()
				a.lyricsNow.line = -1
			}
		}
	})
}

func capitalised(s string) string {
	for i, r := range s {
		return string(unicode.ToUpper(r)) + s[i+len(string(r)):]
	}
	return s
}

// showSettings opens one category of Settings.
func (a *App) showSettings(tab string) {
	a.navigate(pageSettings)
	a.settingsTab, a.settingsQuery = tab, ""
}

// translationKey chooses the service and keeps the listener's key for it in
// the system's credential store.
func (a *App) translationKey(c *ui.Context, s theme.Scheme) {
	st := a.lib.Settings()
	service := lyrics.TranslatorFor(st.Under.Service)
	u := &a.under
	ui.Row(c).Gap(8).Wrap().Children(func() {
		for _, t := range lyrics.Translators {
			if smallChip(c, s, "service-"+t.ID, t.Label, t.ID == service.ID) {
				st.Under.Service = t.ID
				a.lib.SetSettings(st)
				a.save()
				u.draft = ""
			}
		}
	})
	if a.keys == nil {
		return
	}
	saved, known := u.saved[service.ID]
	if !known {
		// The credential store is read once for each service.
		if u.saved == nil {
			u.saved = map[string]bool{}
		}
		u.saved[service.ID] = false
		id, keep := service.ID, a.keys(service.ID)
		a.spawn(func() {
			_, err := keep.Load()
			a.update(func() { a.under.saved[id] = err == nil })
		})
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if saved {
			line(c, "Your "+service.Label+" key is saved on this PC.", 13, 600, s.OnSurfaceVariant).Grow(1).MinWidth(0)
			if button(c, "forget-key", "Remove key", icons.Trash, s.SurfaceHighest, s.OnSurface).Clicked() {
				if err := a.keys(service.ID).Delete(); err != nil {
					a.say(err.Error())
					return
				}
				u.saved[service.ID] = false
				a.underAgain()
			}
			return
		}
		ui.Row(c).Grow(1).MinWidth(0).Height(40).PaddingX(14).AlignItems(ui.Center).Radius(theme.RadiusFull).Background(s.SurfaceHighest).Children(func() {
			ui.TextInputBase(c.Key("key"), &u.draft).Password().Grow(1).MinWidth(0).FontSize(13.5).TextColor(s.OnSurface).
				Label(service.Label + " key").Placeholder("Paste your " + service.Label + " key")
		})
		if button(c, "save-key", "Save", icons.Download, s.Primary, s.OnPrimary).Clicked() {
			key := strings.TrimSpace(u.draft)
			if key == "" {
				return
			}
			if err := a.keys(service.ID).Save(key); err != nil {
				a.say("The key could not be saved: " + vaultProblem(err))
				return
			}
			u.draft, u.saved[service.ID] = "", true
			a.underAgain()
		}
	})
	ui.Row(c).Children(func() {
		if button(c, "get-key", "Get a free key", icons.CaretRight, s.SurfaceHighest, s.OnSurface).Clicked() && a.openURL != nil {
			a.openURL(service.KeyPage)
		}
	})
}
