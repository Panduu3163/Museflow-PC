package app

import (
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"museflow/internal/theme"
)

// Keyboard shortcuts, each of which can be changed. A change is kept by the
// action's name; an action without one has its usual keys, and "" has none.

type keyAction struct {
	id, does, usual string
	do              func(a *App)
}

var keyActions = []keyAction{
	{"play", "Play or pause", "Space", (*App).toggle},
	{"previous", "Previous song", "Ctrl+Left", (*App).previous},
	{"next", "Next song", "Ctrl+Right", func(a *App) { a.next(false) }},
	{"louder", "Volume up", "Ctrl+Up", func(a *App) { a.setVolume(a.volume + 0.05) }},
	{"quieter", "Volume down", "Ctrl+Down", func(a *App) { a.setVolume(a.volume - 0.05) }},
	{"mute", "Mute", "Ctrl+Shift+M", (*App).toggleMute},
	{"shuffle", "Shuffle", "Ctrl+Shift+S", (*App).toggleShuffle},
	{"repeat", "Repeat", "Ctrl+Shift+R", (*App).cycleRepeat},
	{"like", "Like the song playing", "Ctrl+Shift+L", func(a *App) {
		if a.current != 0 {
			a.like(a.current)
		}
	}},
	{"search", "Search", "Ctrl+F", func(a *App) {
		a.navigate(pageSearch)
		a.focusSearch = true
	}},
	{"home", "Go to Home", "Ctrl+1", func(a *App) { a.navigate(pageHome) }},
	{"library", "Go to your library", "Ctrl+3", func(a *App) { a.navigate(pageLibrary) }},
	{"settings", "Go to Settings", "Ctrl+,", func(a *App) { a.navigate(pageSettings) }},
}

// keyNames are the keys a shortcut can use, by how they are written.
var keyNames = func() map[string]ui.Key {
	names := map[string]ui.Key{
		"Space": ui.KeySpace, "Enter": ui.KeyEnter, "Left": ui.KeyLeft, "Right": ui.KeyRight, "Up": ui.KeyUp, "Down": ui.KeyDown,
		"Home": ui.KeyHome, "End": ui.KeyEnd, "PageUp": ui.KeyPageUp, "PageDown": ui.KeyPageDown, "Insert": ui.KeyInsert, "Delete": ui.KeyDelete,
		",": ui.KeyComma, ".": ui.KeyPeriod, "/": ui.KeySlash, ";": ui.KeySemicolon, "'": ui.KeyQuote,
		"[": ui.KeyBracketLeft, "]": ui.KeyBracketRight, "\\": ui.KeyBackslash, "`": ui.KeyBackquote,
	}
	for i, key := range []ui.Key{ui.KeyA, ui.KeyB, ui.KeyC, ui.KeyD, ui.KeyE, ui.KeyF, ui.KeyG, ui.KeyH, ui.KeyI, ui.KeyJ, ui.KeyK, ui.KeyL, ui.KeyM,
		ui.KeyN, ui.KeyO, ui.KeyP, ui.KeyQ, ui.KeyR, ui.KeyS, ui.KeyT, ui.KeyU, ui.KeyV, ui.KeyW, ui.KeyX, ui.KeyY, ui.KeyZ} {
		names[string(rune('A'+i))] = key
	}
	for i, key := range []ui.Key{ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		names[string(rune('0'+i))] = key
	}
	for i, key := range []ui.Key{ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6, ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12} {
		names["F"+itoa(i+1)] = key
	}
	return names
}()

// parseKeys reads a shortcut such as "Ctrl+Shift+M".
func parseKeys(s string) (mods ui.Modifiers, key ui.Key, ok bool) {
	for {
		switch {
		case strings.HasPrefix(s, "Ctrl+"):
			mods, s = mods|ui.Cmd, s[5:]
		case strings.HasPrefix(s, "Alt+"):
			mods, s = mods|ui.Alt, s[4:]
		case strings.HasPrefix(s, "Shift+"):
			mods, s = mods|ui.Shift, s[6:]
		default:
			key, ok = keyNames[s]
			return mods, key, ok
		}
	}
}

// writeKeys is parseKeys the other way round.
func writeKeys(mods ui.Modifiers, name string) string {
	out := ""
	for _, m := range []struct {
		mod  ui.Modifiers
		name string
	}{{ui.Cmd, "Ctrl+"}, {ui.Alt, "Alt+"}, {ui.Shift, "Shift+"}} {
		if mods&m.mod != 0 {
			out += m.name
		}
	}
	return out + name
}

// fixedKeys are taken: they cannot be given to anything else.
var fixedKeys = []string{"Ctrl+=", "Ctrl+-", "Ctrl+0", "F11"}

// allowedKeys says whether a press may be a shortcut: a letter or an arrow
// alone would get in the way of typing and of moving about.
func allowedKeys(mods ui.Modifiers, name string) bool {
	if slices.Contains(fixedKeys, writeKeys(mods, name)) {
		return false
	}
	return mods&(ui.Cmd|ui.Alt) != 0 || name == "Space" || len(name) > 1 && name[0] == 'F'
}

// keysFor is the shortcut of an action as it is now.
func (a *App) keysFor(action keyAction) string {
	if keys, changed := a.lib.Settings().Keys[action.id]; changed {
		return keys
	}
	return action.usual
}

// bindKeys gives an action new keys and takes them from whatever had them,
// whose name is returned.
func (a *App) bindKeys(id, keys string) (from string) {
	s := a.lib.Settings()
	next := maps.Clone(s.Keys)
	if next == nil {
		next = map[string]string{}
	}
	for _, action := range keyActions {
		if action.id != id && keys != "" && a.keysFor(action) == keys {
			next[action.id], from = "", action.does
		}
	}
	for _, action := range keyActions {
		if action.id == id {
			if keys == action.usual {
				delete(next, id)
			} else {
				next[id] = keys
			}
		}
	}
	s.Keys = next
	a.lib.SetSettings(s)
	a.save()
	return from
}

func (a *App) resetKeys() {
	s := a.lib.Settings()
	s.Keys = nil
	a.lib.SetSettings(s)
	a.save()
}

// boundShortcuts does what the pressed shortcuts ask.
func (a *App) boundShortcuts(c *ui.Context) {
	for _, action := range keyActions {
		if mods, key, ok := parseKeys(a.keysFor(action)); ok && c.Shortcut(mods, key) {
			action.do(a)
		}
	}
}

// captureKeys waits for the next press while a shortcut is being changed.
// Esc leaves it as it was.
func (a *App) captureKeys(c *ui.Context) {
	if c.Shortcut(0, ui.KeyEscape) || a.page != pageSettings {
		a.rebinding = ""
		return
	}
	names := slices.Sorted(maps.Keys(keyNames))
	for _, mods := range []ui.Modifiers{0, ui.Cmd, ui.Alt, ui.Shift, ui.Cmd | ui.Shift, ui.Cmd | ui.Alt, ui.Alt | ui.Shift, ui.Cmd | ui.Alt | ui.Shift} {
		for _, name := range names {
			if !c.Shortcut(mods, keyNames[name]) {
				continue
			}
			if !allowedKeys(mods, name) {
				a.say("Use Ctrl or Alt with that key, or choose another")
				return
			}
			keys := writeKeys(mods, name)
			if from := a.bindKeys(a.rebinding, keys); from != "" {
				a.say(keys + " was taken from “" + from + "”")
			}
			a.rebinding = ""
			return
		}
	}
}

// keyRow is one shortcut, changed by pressing its keys.
func (a *App) keyRow(c *ui.Context, s theme.Scheme, key string, action keyAction) {
	settingRow(c, s, key, action.does, "", func() {
		label := a.keysFor(action)
		if label == "" {
			label = "None"
		}
		fill, ink := s.SurfaceHighest, s.OnSurface
		if a.rebinding == action.id {
			label, fill, ink = "Press the keys…", s.Primary, s.OnPrimary
		}
		if button(c, "key-"+action.id, strings.ReplaceAll(label, "+", " + "), nil, fill, ink).Label("Change the keys for " + action.does).Clicked() {
			if a.rebinding == action.id {
				a.rebinding = ""
			} else {
				a.rebinding = action.id
			}
		}
	})
}
