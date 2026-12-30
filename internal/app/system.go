package app

import (
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"museflow/internal/assets"
)

// announced is what the system's media panel was last told.
type announced struct {
	id           int
	playing, art bool
	position     float64
	at           time.Time
}

// media says what the media panel should now show: info when that changed,
// clear when there is nothing to show any more, and neither when what it
// shows still holds. A restored song is not shown before it was played, so
// that the media keys stay with whatever else is using them.
func (a *App) media() (info *mygo.NowPlayingInfo, clear bool) {
	t, ok := a.track(a.current)
	if !ok {
		clear = a.shown.id != 0
		a.shown = announced{}
		return nil, clear
	}
	if !a.player.Loaded() && a.shown.id == 0 {
		return nil, false
	}
	now := announced{id: t.ID, playing: a.player.Playing(), position: a.position(), at: time.Now()}
	var cover string
	if a.art != nil {
		// Asking makes the cover be read even while the window is hidden.
		if path, stamp := artOf(t); path != "" {
			a.art.Get(path, stamp, 128)
			cover = a.art.File(path, stamp)
		}
	}
	now.art = cover != ""

	rate := a.sound().Rate()
	expected := a.shown.position
	if a.shown.playing {
		expected += now.at.Sub(a.shown.at).Seconds() * rate
	}
	if now.id == a.shown.id && now.playing == a.shown.playing && now.art == a.shown.art && math.Abs(now.position-expected) < 2 {
		return nil, false
	}
	a.shown = now

	state := mygo.PlaybackPaused
	if now.playing {
		state = mygo.PlaybackPlaying
	}
	info = &mygo.NowPlayingInfo{
		Title: t.Title, Artist: t.Artist, Album: t.Album,
		Duration: time.Duration(t.Seconds * float64(time.Second)),
		Position: time.Duration(now.position * float64(time.Second)),
		Rate:     rate, State: state,
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek,
	}
	// The panel takes PNG and JPEG only.
	if ext := strings.ToLower(filepath.Ext(cover)); ext == ".jpg" || ext == ".jpeg" || ext == ".png" {
		if data, err := os.ReadFile(cover); err == nil {
			info.Artwork = data
		}
	}
	return info, false
}

// command does what a media key or the media panel asked for.
func (a *App) command(cmd mygo.MediaCommand, position time.Duration) {
	defer guard("a media key")
	switch cmd {
	case mygo.MediaPlay:
		if !a.player.Playing() {
			a.toggle()
		}
	case mygo.MediaPause, mygo.MediaStop:
		if a.player.Playing() {
			a.toggle()
		}
	case mygo.MediaNext:
		a.next(false)
	case mygo.MediaPrevious:
		a.previous()
	case mygo.MediaSeek:
		a.seekTo(position.Seconds())
	}
}

func (a *App) syncMedia() {
	info, clear := a.media()
	switch {
	case info != nil:
		mygo.NowPlaying.Set(*info)
	case clear:
		mygo.NowPlaying.Clear()
	}
}

// fromOutside does something asked for from outside the window and shows it.
func (a *App) fromOutside(fn func()) func() {
	return func() {
		defer guard("a global key")
		fn()
		a.syncMedia()
		a.redraw()
	}
}

// joinSystem puts the app where Windows expects a music player: the media
// keys and panel, and an icon by the clock.
func (a *App) joinSystem() {
	quitting := false
	show := func() {
		if a.tray.win != nil {
			a.tray.win.Close()
		}
		if a.mini.win != nil {
			a.mini.win.Close()
		}
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Show()
		a.win.Focus()
	}
	a.account.raise = show
	a.tray.back = show
	then := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			fn()
			a.redraw()
		}
	}

	mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, position time.Duration) {
		a.command(cmd, position)
		a.syncMedia()
		a.redraw()
	})

	var tray *mygo.Tray
	items := []*mygo.MenuItem{
		{Label: "Show MuseFlow", Click: then(show)},
		{Label: "Play / Pause", Click: then(a.toggle)},
		{Label: "Next", Click: then(func() { a.next(false) })},
		{Label: "Previous", Click: then(a.previous)},
		mygo.Separator(),
		{Label: "Quit MuseFlow", Click: func(*mygo.MenuItem, *mygo.Window) {
			quitting = true
			mygo.App.Quit()
		}},
	}
	// Linux's tray icons tell of no click, so the player that a click opens on
	// Windows is asked for in the menu.
	if runtime.GOOS != "windows" {
		items = append([]*mygo.MenuItem{{Label: "Tray player", Click: then(func() { a.openTrayPlayer(tray) })}}, items...)
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID: "museflow", Icon: assets.IconPNG, ToolTip: appName,
		Menu: mygo.NewMenu(items),
	})
	if err != nil {
		// Without the icon there is no way back to a hidden window, so
		// closing then always quits.
		log.Printf("adding the tray icon: %v", err)
	} else {
		tray.OnClick(func() { a.openTrayPlayer(tray) })
	}

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { quitting = true })
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if tray != nil && !quitting && a.lib.Settings().CloseToTray {
			e.PreventDefault()
			a.win.Hide()
		}
	})
	a.desktop.focused = func() bool { return a.win.IsVisible() && a.win.IsFocused() }
	a.desktop.notify = func(title, body string, image []byte) {
		n := mygo.NewNotification(mygo.NotificationOptions{ID: "now-playing", Title: title, Body: body, Image: image, Silent: true})
		n.OnClick(show)
		a.spawn(func() {
			if err := n.Show(); err != nil {
				log.Printf("announcing a song: %v", err)
			}
		})
	}
	a.desktop.hotkey = func(on bool) error {
		switch registered := mygo.GlobalShortcut.IsRegistered(globalKey); {
		case on && !registered:
			return mygo.GlobalShortcut.Register(globalKey, a.fromOutside(a.toggle))
		case !on && registered:
			mygo.GlobalShortcut.Unregister(globalKey)
		}
		return nil
	}
	a.desktop.atLogin = mygo.App.OpenAtLogin()
	a.desktop.setLogin = mygo.App.SetOpenAtLogin
	a.takeGlobalKey()
	// Starting the program again brings this window forward.
	mygo.App.OnSecondInstance(func([]string, string) { show() })
}
