package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/theme"
)

// Up next, as on the phone: what follows, with shuffle, repeat and radio over
// it, and saving or clearing it.

// cycleRepeat goes off, all, one.
func (a *App) cycleRepeat() { a.repeat = (a.repeat + 1) % 3 }

// comingUp are the places in the queue that play after this one, in order. With
// the whole queue repeating, its beginning comes round after its end.
func (a *App) comingUp() []int {
	var out []int
	for i := a.index + 1; i < len(a.queue); i++ {
		out = append(out, i)
	}
	if a.repeat == repeatAll {
		for i := 0; i < a.index && i < len(a.queue); i++ {
			out = append(out, i)
		}
	}
	return out
}

// comingSummary says how many songs follow, and for how long if every length
// is known.
func (a *App) comingSummary(places []int) string {
	var total float64
	for _, at := range places {
		t, ok := a.track(a.queue[at])
		if !ok || t.Seconds <= 0 {
			return songs(len(places))
		}
		total += t.Seconds
	}
	minutes := int(total/60 + 0.5)
	length := itoa(minutes) + " min"
	if minutes >= 60 {
		length = itoa(minutes/60) + " h " + itoa(minutes%60) + " min"
	}
	return songs(len(places)) + " · " + length
}

// saveQueueAsPlaylist keeps this song and what follows it under a name.
func (a *App) saveQueueAsPlaylist() {
	if a.index >= len(a.queue) {
		return
	}
	ids := []int{a.queue[a.index]}
	for _, at := range a.comingUp() {
		ids = append(ids, a.queue[at])
	}
	a.ask("Save queue as playlist", "This song and what follows it.", "Save", "", true, func(name string) {
		if name = strings.TrimSpace(name); name == "" {
			return
		}
		list := a.lib.CreatePlaylist(name)
		if list == 0 {
			a.say("Could not save the playlist")
			return
		}
		var kept []int
		for _, id := range ids {
			if id = a.keep(id); id > 0 && !slices.Contains(kept, id) {
				kept = append(kept, id)
			}
		}
		a.lib.AddToPlaylist(list, kept...)
		a.changed()
		a.say("Saved as " + name)
	})
}

func (a *App) askToClearQueue() {
	others := songs(len(a.queue) - 1)
	a.ask("Clear queue?", "The current song will keep playing. The other "+others+" will be removed.", "Clear queue", "", false, func(string) {
		a.clearUpcoming()
	})
}

// queueMode is one of the three switches over the queue.
func queueMode(c *ui.Context, s theme.Scheme, key, label, name string, icon *ui.SVG, on bool) bool {
	b := ui.ButtonBase(c.Key(key)).Row().Grow(1).Basis(0).Height(40).Gap(8).Center().Radius(theme.RadiusMedium).
		Cursor(ui.CursorPointer).Label(name)
	fill, ink := state(b, s.OnSurface.Alpha(0.08), s.OnSurface), s.OnSurface
	if on {
		fill, ink = s.Primary.Alpha(0.28), s.OnSurface
	}
	b.Background(b.AnimateColor("fill", fill, ui.Animation{Duration: fadeTime, NonMotion: true}))
	pressed(b, 0.96)
	b.Children(func() {
		ui.Icon(c, icon).FontSize(16).TextColor(ink)
		line(c, label, 13, 800, ink)
	})
	return b.Clicked()
}

func (a *App) upNext(c *ui.Context, s theme.Scheme) {
	ui.Column(c.Key("up-next")).Grow(1).MinHeight(0).Gap(8).Children(func() {
		places := a.comingUp()
		ui.Row(c.Key("up-next-head")).PaddingX(14).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).AlignItems(ui.Start).Children(func() {
				line(c, "Next in queue", 14, 800, s.OnSurface)
				line(c, a.comingSummary(places), 12, 600, s.OnSurfaceVariant)
			})
			if a.canUndo() {
				if button(c, "undo-queue", a.undo.what, nil, s.Primary.Alpha(0.24), s.OnSurface).Clicked() {
					a.undoQueue()
				}
				c.After(undoFor)
			}
			if a.current != 0 && len(a.queue) > 0 && button(c, "save-queue", "Save", nil, ui.Transparent, s.OnSurface).Clicked() {
				a.saveQueueAsPlaylist()
			}
			if len(a.queue) > 1 && button(c, "clear-queue", "Clear", nil, ui.Transparent, s.OnSurface).Clicked() {
				a.askToClearQueue()
			}
		})
		ui.Row(c.Key("queue-modes")).PaddingX(14).Gap(4).Children(func() {
			if queueMode(c, s, "queue-shuffle", "Shuffle", "Shuffle the queue", icons.Shuffle, a.shuffle) {
				a.toggleShuffle()
			}
			repeatIcon, repeatText := icons.Repeat, "Repeat"
			if a.repeat == repeatOne {
				repeatIcon, repeatText = icons.RepeatOnce, "Repeat one"
			}
			if queueMode(c, s, "queue-repeat", repeatText, "Repeat mode", repeatIcon, a.repeat != repeatOff) {
				a.cycleRepeat()
			}
			if queueMode(c, s, "queue-radio", "Radio", "Add radio songs", icons.MusicNotes, false) {
				a.addRadioNow()
			}
		})
		// A button above may just have changed the queue.
		places = a.comingUp()
		if len(places) == 0 {
			text(c, "Nothing else is queued.", 13.5, 500, s.OnSurfaceVariant).PaddingX(14)
			return
		}
		// The list may ask about a row that has just gone.
		a.queueList.Key = func(i int) any {
			if i >= len(places) || places[i] >= len(a.queue) {
				return "gone-" + itoa(i)
			}
			return itoa(places[i]) + ":" + itoa(a.queue[places[i]])
		}
		// Rows can be dragged to another place; a shuffled queue has its own
		// order.
		a.queueList.Reorder = nil
		if !a.shuffle {
			a.queueList.Reorder = func(rows []int, to int) { a.reorderUpcoming(rows, to) }
		}
		ui.List(c, &a.queueList, len(places), func(i int) {
			if i >= len(places) || places[i] >= len(a.queue) {
				return
			}
			at := places[i]
			t, ok := a.track(a.queue[at])
			if !ok {
				return
			}
			row := ui.Row(c.Key("row")).Height(60).Gap(2).AlignItems(ui.Center).PaddingRight(4).Radius(theme.RadiusMedium)
			over := row.Hovered() || row.FocusWithin()
			if over {
				row.Background(s.OnSurface.Alpha(0.07))
			}
			menu := func(m *ui.Menu) {
				a.menuHead(c, m, t, t.Title, t.Artist, false)
				if menuEntry(m, icons.PlayFill, "Play now").Chosen() {
					a.playIndex(at)
				}
				if menuEntry(m, iconPlayNext, "Play next").Disabled(!a.upcoming(at) || at == a.index+1).Chosen() {
					id := a.queue[at]
					a.removeQueued(at)
					a.playNext(id)
				}
				if menuEntry(m, iconUp, "Move up").Disabled(a.shuffle || !a.upcoming(at) || !a.upcoming(at-1)).Chosen() {
					a.moveQueued(at, -1)
				}
				if menuEntry(m, iconDown, "Move down").Disabled(a.shuffle || !a.upcoming(at+1)).Chosen() {
					a.moveQueued(at, 1)
				}
				m.Separator()
				if menuEntry(m, icons.Trash, "Remove from queue").Disabled(!a.upcoming(at)).Chosen() {
					a.removeQueued(at)
					return
				}
				m.Separator()
				a.songActions(m, t)
			}
			a.rightMenu(c, row, menu)
			row.Children(func() {
				main := ui.ButtonBase(c.Key("queued")).Row().Grow(1).Basis(0).MinWidth(0).Height(60).Gap(12).
					Padding(0, 6, 0, 10).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(t.Title)
				main.Children(func() {
					a.cover(c, t, 44, 44, theme.RadiusSmall, 128)
					ui.Column(c).Grow(1).MinWidth(0).Gap(1).AlignItems(ui.Start).Children(func() {
						line(c, t.Title, 13.5, 700, s.OnSurface)
						line(c, t.Artist, 12, 500, s.OnSurfaceVariant)
					})
					line(c, lengthText(t.Seconds), 12, 600, s.OnSurfaceVariant)
				})
				// One press takes it out; it appears as the pointer arrives.
				remove := iconButton(c, "queue-remove", "Remove "+t.Title, icons.X, 30, s.OnSurfaceVariant, ui.Transparent)
				if !over {
					remove.Opacity(0)
				}
				if remove.Clicked() {
					a.removeQueued(at)
				}
				a.dropMenu(c, iconButton(c, "queue-more", "Queue options for "+t.Title, icons.DotsThree, 32, s.OnSurfaceVariant, ui.Transparent), menu)
				if main.Clicked() {
					a.playIndex(at)
				}
			})
		}).Grow(1).MinHeight(0)
	})
}
