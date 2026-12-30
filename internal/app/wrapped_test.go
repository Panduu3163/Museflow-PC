package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
	"museflow/internal/theme"
)

func TestWrappedCountsUntimedPlaysByTheSongsLength(t *testing.T) {
	a, _ := fixtureApp(t, "")
	id := a.lists.all[0]
	song, _ := a.track(id)
	at := time.Date(2026, time.March, 3, 22, 0, 0, 0, time.UTC)
	got := a.wrappedOf([]library.Play{{Track: id, At: at, Seconds: 60}, {Track: id, At: at.AddDate(0, 1, 0)},
		{Track: id, At: at.AddDate(-1, 0, 0), Seconds: 60}}, 2026, time.UTC)
	if got.plays != 2 || got.untimed != 1 || !got.estimated() {
		t.Fatalf("counted %+v", got)
	}
	if got.months[time.March-1] != 1 || got.months[time.April-1] != song.Seconds/60 || got.minutes != 1+song.Seconds/60 {
		t.Fatalf("minutes %v by month %v", got.minutes, got.months)
	}
}

func TestWrappedFindsTheHabitsOfAYear(t *testing.T) {
	a, _ := fixtureApp(t, "")
	one, two := a.lists.all[0], a.lists.all[1]
	at := func(month time.Month, day, hour int) time.Time {
		return time.Date(2026, month, day, hour, 0, 0, 0, time.UTC)
	}
	play := func(id int, when time.Time) library.Play { return library.Play{Track: id, At: when, Seconds: 100} }
	got := a.wrappedOf([]library.Play{
		play(two, at(time.March, 2, 9)), play(one, at(time.March, 3, 22)), play(one, at(time.March, 3, 23)),
		play(one, at(time.March, 4, 22)), play(one, at(time.June, 1, 22)), play(two, at(time.January, 5, 8)),
	}, 2026, time.UTC)
	if got.firstID != two || got.first.Month() != time.January || got.streak != 3 || got.streakFrom.Day() != 2 || got.streakTo.Day() != 4 {
		t.Fatalf("first %v %v, run %d from %v to %v", got.firstID, got.first, got.streak, got.streakFrom, got.streakTo)
	}
	if got.repeatID != one || got.repeats != 2 || got.repeatDay.Day() != 3 || len(got.days) != 5 || got.weekdays[0] != 3 {
		t.Fatalf("repeat %d x%d on %v, days %v, week %v", got.repeatID, got.repeats, got.repeatDay, got.days, got.weekdays)
	}
	// The second artist led until the first was played more.
	if len(got.race.months) != 3 || len(got.race.places) != 2 {
		t.Fatalf("race %+v", got.race)
	}
	first := 0
	if song, _ := a.track(one); got.artists[0].name != headArtist(song.Artist) {
		first = 1
	}
	if got.race.places[first][0] != 1 || got.race.places[first][2] != 0 {
		t.Fatalf("places %v", got.race.places)
	}
}

func TestWrappedPlaysByItselfAndWaitsAtTheQuestion(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.replay = replayState{open: true, auto: true, quizAt: 1, cards: make([]func(*ui.Context, theme.Scheme), 3)}
	if !a.turning() {
		t.Fatal("it must turn")
	}
	a.replay.chapter = 1
	if a.turning() {
		t.Fatal("the question waits for an answer")
	}
	a.replay.guess = a.lists.all[0]
	if !a.turning() {
		t.Fatal("answered, it goes on")
	}
	a.replay.chapter = 2
	if a.turning() {
		t.Fatal("the last chapter stays")
	}
}
