package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
	"museflow/internal/theme"
)

// recap is what Replay tells: the listening of one year, or of all time.
type recap struct {
	label  string
	found  summary
	hours  [24]int // plays by hour of the day
	peak   int     // the hour played most
	day    time.Time
	inDay  int // plays on the busiest day
	streak int // most days in a row with music
}

type replayState struct {
	open    bool
	chapter int
	focused bool
	data    recap
	cards   []func(c *ui.Context, s theme.Scheme)
	// since is when the card shown came up; risen goes from 0 to 1 after it.
	since time.Time
	shown int
	risen float32
	// year is what Wrapped tells; way is which way the chapter turned;
	// turned is when the wheel last did; named the song pointed at.
	year   wrappedData
	way    int
	turned time.Time
	named  int
	// quizAt is the chapter that asks a question, guess the song answered
	// with; day and world are the date and the artist pointed at.
	quizAt, guess int
	day, world    string
	// auto turns the chapters by itself, from autoSince.
	auto      bool
	autoSince time.Time
}

// Fewer plays than this in a year and Replay looks at everything instead.
const enoughPlays = 5

// recapOf reads the history into what Replay shows.
func (a *App) recapOf(history []library.Play, now time.Time) recap {
	start := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, now.Location())
	out := recap{label: itoa(now.Year()), found: a.summarise(history, start)}
	if out.found.plays < enoughPlays {
		out.label, start = "all time", time.Time{}
		out.found = a.summarise(history, start)
	}
	perDay := map[string]int{}
	var days []string
	dates := map[string]time.Time{}
	for _, p := range history {
		if _, ok := a.track(p.Track); !ok || p.At.Before(start) {
			continue
		}
		at := p.At.In(now.Location())
		out.hours[at.Hour()]++
		key := at.Format("2006-01-02")
		if perDay[key] == 0 {
			days = append(days, key)
			dates[key] = time.Date(at.Year(), at.Month(), at.Day(), 12, 0, 0, 0, now.Location())
		}
		perDay[key]++
	}
	for hour, n := range out.hours {
		if n > out.hours[out.peak] {
			out.peak = hour
		}
	}
	slices.Sort(days)
	run := 0
	var before time.Time
	for _, key := range days {
		if perDay[key] > out.inDay {
			out.inDay, out.day = perDay[key], dates[key]
		}
		if !before.IsZero() && before.AddDate(0, 0, 1).Format("2006-01-02") == key {
			run++
		} else {
			run = 1
		}
		before = dates[key]
		out.streak = max(out.streak, run)
	}
	return out
}

func hourName(hour int) string {
	switch {
	case hour == 0:
		return "midnight"
	case hour == 12:
		return "noon"
	case hour < 12:
		return itoa(hour) + " in the morning"
	case hour < 18:
		return itoa(hour-12) + " in the afternoon"
	}
	return itoa(hour-12) + " in the evening"
}

// grouped writes a number with its thousands apart.
func grouped(n int) string {
	s := itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func (a *App) openReplay() {
	access := a.wrappedAccess()
	if !access.open {
		why := "Wrapped is open from 20 to 31 December"
		if _, on := wrappedSeason(a.today()); on {
			why = "There is no year here to look back on yet. Sign in to YouTube Music to see yours."
		}
		a.say(why)
		return
	}
	now := a.today()
	history := a.lib.History()
	found := a.wrappedOf(history, now.Year(), now.Location())
	// A year with too little in it looks back over everything instead.
	if found.songs < wrappedMinSongs {
		if all := a.wrappedOf(history, 0, now.Location()); all.songs >= wrappedMinSongs {
			found = all
		}
	}
	own := found.songs >= wrappedMinSongs
	// Someone new who is signed in gets the year the account knows about.
	if access.signedIn && !(access.ownYear && own) {
		a.prepareAccountYear(a.yearly.failed)
		switch {
		case a.yearly.ready():
			found, own = a.wrappedFromAccount(), true
		case a.yearly.preparing:
			a.say("Reading your year from YouTube Music. Open Wrapped again in a moment.")
			return
		case a.yearly.failed:
			a.say("Your year could not be read from YouTube Music. Try again in a moment.")
			return
		case !own && !a.web():
			a.say("Go online to make Wrapped from your YouTube Music account")
			return
		}
	}
	if !own {
		a.say("Play at least three songs first; Wrapped is made from what you listen to")
		return
	}
	a.replay = replayState{open: true, data: a.recapOf(history, now), year: found, way: 1, since: time.Now()}
	a.replay.cards = a.replayCards()
	a.replay.autoSince = a.replay.since
}

func (a *App) replayStep(by int) {
	next := a.replay.chapter + by
	if next >= 0 && next < len(a.replay.cards) {
		a.replay.chapter = next
	}
}
