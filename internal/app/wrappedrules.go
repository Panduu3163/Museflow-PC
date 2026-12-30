package app

import (
	"log"
	"time"
)

// Who sees Wrapped, and when: the rules of the Android app.
//
// It is open from 20 to 31 December, to a listener who had MuseFlow before
// this year's window (it was here before this version, installed earlier, or
// has plays from before the 20th), or who is signed in to YouTube Music.
// Someone who has only just installed it and is not signed in has no year to
// look back on.

// wrappedFirstYear is the first year Wrapped is shown at all: it came too late
// for 2026.
var wrappedFirstYear = 2027

const (
	wrappedFirstDay = 20
	// Fewer songs than this make no Wrapped.
	wrappedMinSongs = 3
)

// wrappedSeason says whether Wrapped is in season, and for which year.
func wrappedSeason(now time.Time) (year int, on bool) {
	return now.Year(), now.Year() >= wrappedFirstYear && now.Month() == time.December && now.Day() >= wrappedFirstDay
}

type wrappedAccess struct {
	open bool
	// ownYear: MuseFlow's own history is worth a year in review.
	ownYear  bool
	signedIn bool
}

func (a *App) wrappedAccess() wrappedAccess {
	now := a.today()
	year, on := wrappedSeason(now)
	if !on {
		return wrappedAccess{}
	}
	start := time.Date(year, time.December, wrappedFirstDay, 0, 0, 0, 0, now.Location())
	st := a.lib.Settings()
	out := wrappedAccess{signedIn: a.account.signed}
	out.ownYear = st.HadBefore || (st.InstalledOn != "" && st.InstalledOn < start.Format(time.DateOnly)) ||
		a.lib.PlayedBefore(start)
	out.open = out.ownYear || out.signedIn
	return out
}

// noteInstall writes down, the first time a version with these rules starts,
// when MuseFlow arrived and whether it was already in use. It runs before the
// welcome marks anything as seen.
func (a *App) noteInstall() {
	st := a.lib.Settings()
	if st.InstalledOn != "" {
		return
	}
	plays, _ := a.lib.HistoryInfo()
	st.InstalledOn = a.today().Format(time.DateOnly)
	st.HadBefore = st.Welcomed || plays > 0 || len(a.lib.Tracks()) > 0
	a.lib.SetSettings(st)
	if err := a.lib.Save(); err != nil {
		log.Printf("noting the installation: %v", err)
	}
}

// wrappedOnHome says whether the banner leads Home, and for which year. It
// asks for the account's year when that is what the banner would be made of.
func (a *App) wrappedOnHome() (year int, on bool) {
	access := a.wrappedAccess()
	year, _ = wrappedSeason(a.today())
	if !access.open || a.lib.Settings().WrappedClosed == year {
		return year, false
	}
	if access.ownYear && len(a.lists.played) >= wrappedMinSongs {
		return year, true
	}
	if !access.signedIn {
		return year, false
	}
	a.prepareAccountYear(false)
	return year, a.yearly.ready()
}

// closeWrappedBanner puts the banner away for the rest of the year; Wrapped
// stays on Stats.
func (a *App) closeWrappedBanner(year int) {
	st := a.lib.Settings()
	st.WrappedClosed = year
	a.lib.SetSettings(st)
	a.save()
}
