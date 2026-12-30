package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
	"museflow/internal/ytm"
)

func on(a *App, month time.Month, day int) {
	a.today = func() time.Time { return time.Date(2026, month, day, 12, 0, 0, 0, time.Local) }
}

// newcomer is someone who installed MuseFlow on 22 December and has played a
// few songs since.
func newcomer(t *testing.T) *App {
	t.Helper()
	a, _ := fixtureApp(t, "")
	a.lib.ClearHistory()
	st := a.lib.Settings()
	st.InstalledOn, st.HadBefore = "2026-12-22", false
	a.lib.SetSettings(st)
	on(a, time.December, 25)
	for _, id := range []int{1, 2, 3} {
		a.lib.RecordPlay(id, time.Date(2026, time.December, 23, 20, 0, 0, 0, time.Local))
	}
	a.refresh()
	return a
}

func TestWrappedIsOpenFromThe20thToTheEndOfDecember(t *testing.T) {
	a, _ := fixtureApp(t, "")
	for _, c := range []struct {
		month time.Month
		day   int
		open  bool
	}{{time.December, 19, false}, {time.December, 20, true}, {time.December, 31, true}, {time.January, 1, false}, {time.June, 25, false}} {
		on(a, c.month, c.day)
		if got := a.wrappedAccess().open; got != c.open {
			t.Fatalf("on %d %v it is open: %v", c.day, c.month, got)
		}
	}
}

func TestWrappedStaysOffIn2026(t *testing.T) {
	wrappedFirstYear = 2027
	t.Cleanup(func() { wrappedFirstYear = 0 })
	a, _ := fixtureApp(t, "")
	a.account.signed = true
	for _, day := range []struct {
		year, day int
		open      bool
	}{{2026, 20, false}, {2026, 31, false}, {2027, 19, false}, {2027, 20, true}, {2028, 25, true}} {
		a.today = func() time.Time { return time.Date(day.year, time.December, day.day, 12, 0, 0, 0, time.Local) }
		if got := a.wrappedAccess().open; got != day.open {
			t.Fatalf("on %d December %d it is open: %v", day.day, day.year, got)
		}
	}
	a.today = func() time.Time { return time.Date(2026, time.December, 30, 12, 0, 0, 0, time.Local) }
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	if _, found := tt.Find("Wrapped"); found || tt.HasText("MUSEFLOW WRAPPED") {
		t.Fatal("Home offers it in 2026")
	}
	a.openStats(false)
	tt.Frame()
	a.openReplay()
	if tt.HasText("Your year as a night sky") || a.replay.open {
		t.Fatal("Stats offers it in 2026, or it opens")
	}
}

func TestWrappedIsNotForSomeoneWhoHasOnlyJustArrived(t *testing.T) {
	a := newcomer(t)
	if a.wrappedAccess().open {
		t.Fatal("a new install has no year to look back on")
	}
	a.openReplay()
	if _, lead := a.wrappedOnHome(); lead || a.replay.open {
		t.Fatal("it must be neither offered nor opened")
	}
	if a.message != "There is no year here to look back on yet. Sign in to YouTube Music to see yours." {
		t.Fatal(a.message)
	}
	a.message = ""
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	if _, found := tt.Find("Wrapped"); found || tt.HasText("MUSEFLOW WRAPPED") {
		t.Fatal("Home offers it")
	}
	a.openStats(false)
	tt.Frame()
	if tt.HasText("Your year as a night sky") {
		t.Fatal("Stats offers it")
	}

	// Each of these gives them a year.
	for why, change := range map[string]func(*App){
		"signed in": func(b *App) { b.account.signed = true },
		"installed before the 20th": func(b *App) {
			st := b.lib.Settings()
			st.InstalledOn = "2026-12-19"
			b.lib.SetSettings(st)
		},
		"here before these rules": func(b *App) {
			st := b.lib.Settings()
			st.HadBefore = true
			b.lib.SetSettings(st)
		},
		"played before the 20th": func(b *App) {
			b.lib.RecordPlay(1, time.Date(2026, time.December, 19, 23, 0, 0, 0, time.Local))
		},
	} {
		b := newcomer(t)
		change(b)
		if !b.wrappedAccess().open {
			t.Fatalf("closed although %s", why)
		}
	}
}

func TestTheFirstStartNotesWhetherMuseFlowWasAlreadyInUse(t *testing.T) {
	a, _ := fixtureApp(t, "")
	on(a, time.December, 24)
	st := a.lib.Settings()
	st.InstalledOn = ""
	a.lib.SetSettings(st)
	a.noteInstall()
	if st = a.lib.Settings(); st.InstalledOn != "2026-12-24" || !st.HadBefore {
		t.Fatalf("with songs here: %q %v", st.InstalledOn, st.HadBefore)
	}
	on(a, time.December, 27)
	a.noteInstall()
	if got := a.lib.Settings().InstalledOn; got != "2026-12-24" {
		t.Fatal("noted a second time", got)
	}

	fresh, err := library.Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	a.lib = fresh
	a.noteInstall()
	if st = a.lib.Settings(); st.HadBefore || st.InstalledOn != "2026-12-27" {
		t.Fatalf("a new install: %q %v", st.InstalledOn, st.HadBefore)
	}
}

func TestTheWrappedBannerStaysClosedForTheYear(t *testing.T) {
	a, _ := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	click(t, tt, "Close the Wrapped banner")
	tt.Frame()
	year, _ := wrappedSeason(a.today())
	if _, lead := a.wrappedOnHome(); lead || a.lib.Settings().WrappedClosed != year || tt.HasText("Open Wrapped") {
		t.Fatal("the banner came back")
	}
	a.openReplay()
	if !a.replay.open {
		t.Fatal("closing the banner must leave Wrapped itself", a.message)
	}
}

func TestWrappedClosesWithTheSeason(t *testing.T) {
	a, _ := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 820)
	a.openReplay()
	tt.Frame()
	if !a.replay.open {
		t.Fatal(a.message)
	}
	a.today = func() time.Time { return time.Date(time.Now().Year()+1, time.January, 1, 0, 1, 0, 0, time.Local) }
	tt.Frame()
	if a.replay.open {
		t.Fatal("still open in January")
	}
}

func TestAThinYearLooksBackOverEverything(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.lib.ClearHistory()
	for _, id := range []int{1, 2, 3} {
		a.lib.RecordPlay(id, time.Date(time.Now().Year()-1, time.May, 2, 20, 0, 0, 0, time.Local))
	}
	a.refresh()
	tt := ui.NewTester(a.view, 1280, 820)
	a.openReplay()
	tt.Frame()
	if !a.replay.open || !a.replay.year.all || !tt.HasText("All time") {
		t.Fatal(a.message, a.replay.year.all)
	}
	for n := range a.replay.cards {
		a.replay.chapter = n
		frames(tt, 2*time.Second)
	}
}

// yearly is an account with its year: a Recap, or only history and likes.
type yearly struct {
	*catalogue
	recap bool
	down  bool
}

func (y yearly) songs(prefix string, n int) []ytm.Item {
	var out []ytm.Item
	for i := range n {
		item := song(prefix+itoa(i), "Song "+prefix+itoa(i), []string{"Ferns", "Halo Park", "Sol", "Ines", "Moth", "Dune", "Vale", "Oren", "Kite", "Loom"}[i%10])
		item.Album = []string{"North", "South", "East"}[i%3]
		out = append(out, item)
	}
	return out
}

func (y yearly) Library(_ context.Context, shelf ytm.Shelf) ([]ytm.Item, error) {
	if y.down {
		return nil, errors.New("no connection")
	}
	switch shelf {
	case ytm.History:
		return y.songs("h", 24), nil
	case ytm.LikedSongs:
		return y.songs("h", 3), nil
	}
	return nil, nil
}

func (y yearly) Home(context.Context, string) (ytm.Page, error) {
	if !y.recap {
		return ytm.Page{}, nil
	}
	year := itoa(time.Now().Year())
	return ytm.Page{Sections: []ytm.Section{{Items: []ytm.Item{
		{Kind: ytm.Playlist, BrowseID: "VLLRYRsummer", Title: "Summer Recap " + year},
		{Kind: ytm.Playlist, BrowseID: "VLLRYRyear", Title: year + " Recap"},
	}}}}, nil
}

func (y yearly) Open(_ context.Context, id string) (ytm.Page, error) {
	if id != "VLLRYRyear" {
		return ytm.Page{}, errors.New("the wrong playlist: " + id)
	}
	return ytm.Page{Sections: []ytm.Section{{Items: y.songs("r", 30)}}}, nil
}

// signedInNewcomer is a new install signed in to the given account.
func signedInNewcomer(t *testing.T, account yearly) *App {
	t.Helper()
	a := newcomer(t)
	inSeason(a)
	a.lib.ClearHistory()
	a.refresh()
	st := a.lib.Settings()
	st.InstalledOn, st.HadBefore = a.today().Format(time.DateOnly), false
	a.lib.SetSettings(st)
	account.catalogue = &catalogue{}
	a.yt = account
	a.account.signed = true
	a.account.who = ytm.Account{Name: "Someone"}
	a.spawn = func(fn func()) { fn() }
	a.yearly.file = filepath.Join(t.TempDir(), "wrapped-account.json")
	return a
}

func TestANewListenerSignedInGetsTheAccountsYear(t *testing.T) {
	for _, c := range []struct {
		name, source, first, says string
		recap                     bool
	}{
		{"recap", recapSource, "Song r0", "Made from your YouTube Music Recap.", true},
		{"history", historySource, "Song h0", "Made from your recent YouTube Music history and likes.", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := signedInNewcomer(t, yearly{recap: c.recap})
			player := a.player.(*silent)
			tt := ui.NewTester(a.view, 1280, 820)
			a.openStats(false)
			tt.Frame()
			click(t, tt, "Wrapped")
			tt.Frame()
			if !a.replay.open {
				t.Fatal(a.message)
			}
			d := &a.replay.year
			if d.source != c.source || len(d.top) != 5 || d.top[0].name != c.first || d.names != 10 {
				t.Fatalf("made %q of %v, %d artists", d.source, d.top, d.names)
			}
			if !tt.HasText(c.says + " Turn the pages with the arrows, the keys or the wheel.") {
				t.Fatal("it does not say where it came from")
			}
			for n := range a.replay.cards {
				a.replay.chapter = n
				frames(tt, 3*time.Second)
				for _, claim := range []string{"minutes of music", "plays", "Biggest day", "First heard"} {
					if tt.HasText(claim) {
						t.Fatalf("chapter %d claims %q, which an account does not say", n+1, claim)
					}
				}
			}
			if player.loaded {
				t.Fatal("looking through it started a song")
			}
			if _, err := a.posterPicture(); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(a.yearly.file); err != nil {
				t.Fatal("the year was not kept", err)
			}
			if _, lead := a.wrappedOnHome(); !lead {
				t.Fatal("the banner must lead Home once the year is read")
			}
			a.forgetSession()
			if _, err := os.Stat(a.yearly.file); !os.IsNotExist(err) || a.yearly.ready() || a.wrappedAccess().open {
				t.Fatal("signing out must forget the account's year")
			}
		})
	}
}

func TestAnAccountThatCannotBeReadSaysSo(t *testing.T) {
	a := signedInNewcomer(t, yearly{down: true})
	a.openReplay()
	if a.replay.open || !a.yearly.failed || a.message == "" {
		t.Fatal("it must say the year could not be read", a.message)
	}
	// Asking again tries again.
	a.yt = yearly{catalogue: &catalogue{}}
	a.openReplay()
	if !a.replay.open {
		t.Fatal(a.message)
	}
}

func TestOnlyTheYearsRecapIsTaken(t *testing.T) {
	for title, want := range map[string]bool{"2026 Recap": true, "Your '26 Recap": true, "Recap ’26": true,
		"Summer Recap 2026": false, "2025 Recap": false, "Chill 2026": false, "Weekly recap 2026": false} {
		if got := isYearRecap(title, "VLPLx", 2026); got != want {
			t.Errorf("%q taken: %v", title, got)
		}
	}
	// Recap playlists keep their id in every language.
	if !isYearRecap("Résumé 2026", "VLLRYRabc", 2026) {
		t.Error("the id must be enough")
	}
	ranked := rankFromHistory(
		[]ytm.Item{song("a", "A", "x"), song("b", "B", "x"), song("b", "B", "x")},
		[]ytm.Item{song("c", "C", "x"), song("a", "A", "x")})
	if len(ranked) != 3 || ranked[0].VideoID != "b" || ranked[1].VideoID != "a" || ranked[2].VideoID != "c" {
		t.Fatalf("ranked %v", ranked)
	}
}
