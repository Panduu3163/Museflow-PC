package app

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
	"museflow/internal/theme"
)

// globalKey plays and pauses from any program, as Echo Music's does.
const globalKey = "CmdOrCtrl+Shift+Space"

// desktop is what the app asks of the system beyond its window. The functions
// are nil where there is no system to ask, as in tests.
type desktop struct {
	notify  func(title, body string, image []byte)
	focused func() bool
	// hotkey takes or gives back the global key.
	hotkey   func(on bool) error
	setLogin func(on bool) error
	atLogin  bool
}

// announce tells of a new song while the app is not the program in front.
func (a *App) announce(t library.Track) {
	if !a.lib.Settings().Notify || a.desktop.notify == nil || a.desktop.focused != nil && a.desktop.focused() {
		return
	}
	body := t.Artist
	if t.Album != "" {
		body = strings.TrimPrefix(body+" · "+t.Album, " · ")
	}
	var image []byte
	if path, stamp := artOf(t); a.art != nil && path != "" {
		cover := a.art.File(path, stamp)
		if ext := strings.ToLower(filepath.Ext(cover)); ext == ".jpg" || ext == ".jpeg" || ext == ".png" {
			image, _ = os.ReadFile(cover)
		}
	}
	a.desktop.notify(t.Title, body, image)
}

// takeGlobalKey brings the global key in line with the setting.
func (a *App) takeGlobalKey() {
	if a.desktop.hotkey == nil {
		return
	}
	on := a.lib.Settings().GlobalKey
	if err := a.desktop.hotkey(on); err != nil {
		log.Printf("the global key: %v", err)
		a.say("Another program already uses Ctrl + Shift + Space")
		s := a.lib.Settings()
		s.GlobalKey = false
		a.lib.SetSettings(s)
		a.save()
	}
}

func (a *App) setOpenAtLogin(on bool) {
	if a.desktop.setLogin == nil {
		return
	}
	if err := a.desktop.setLogin(on); err != nil {
		a.say("Windows did not accept that: " + err.Error())
		return
	}
	a.desktop.atLogin = on
}

// desktopSettings are the options about the system around the app.
func (a *App) desktopSettings(c *ui.Context, s theme.Scheme, toggle func(group, title, note, words string, on bool, set func(bool)) setting, keep func(func(*library.Settings))) []setting {
	st := a.lib.Settings()
	return []setting{
		toggle("Window", "Keep playing in the tray", "Closing the window leaves the music on, with an icon by the clock.", "background close minimise", st.CloseToTray,
			func(v bool) { keep(func(n *library.Settings) { n.CloseToTray = v }) }),
		toggle("Window", "Open when Windows starts", "MuseFlow starts after you sign in to this PC.", "login startup boot autostart", a.desktop.atLogin, a.setOpenAtLogin),
		toggle("Anywhere on the PC", "Song notifications", "Each new song is announced while another program is in front. Clicking brings MuseFlow back.", "toast announce popup", st.Notify,
			func(v bool) { keep(func(n *library.Settings) { n.Notify = v }) }),
		toggle("Anywhere on the PC", "Play and pause from any program", "With Ctrl + Shift + Space, even while MuseFlow is in the background.", "global shortcut hotkey keyboard", st.GlobalKey,
			func(v bool) {
				keep(func(n *library.Settings) { n.GlobalKey = v })
				a.takeGlobalKey()
			}),
		{"Discord", "Show the song in your Discord status", "The track, artist, cover and time, while music plays and Discord is open on this PC.", "discord rich presence status", func(key string) {
			settingBlock(c, s, key, "Show the song in your Discord status", "The track, artist, cover and time, while music plays and Discord is open on this PC.", func() { a.discordCard(c, s) })
		}},
	}
}
