package app

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/imports"
	"museflow/internal/library"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

var reviewNames = []string{"Good matches", "Not sure", "Not found"}

func (a *App) openReview() {
	a.openImport()
	a.review.open, a.review.expanded = true, ""
	if a.review.atLeast == 0 {
		a.review.atLeast = 60
	}
	// The first list with anything in it.
	for kind := range reviewNames {
		if slices.ContainsFunc(a.review.waiting(), func(r reviewItem) bool { return r.kind() == kind }) {
			a.review.shown = kind
			return
		}
	}
}

func (a *App) closeReview() {
	a.review.open = false
	a.endPreview()
}

func (a *App) reviewView(c *ui.Context, s theme.Scheme) {
	a.pageTitle(c, s, "Songs to check", nil)
	r := &a.review
	items := r.waiting()
	var of [3][]reviewItem
	for _, item := range items {
		kind := item.kind()
		of[kind] = append(of[kind], item)
	}
	// A list just emptied gives way to the next with something in it.
	if len(of[r.shown]) == 0 {
		for kind := range of {
			if len(of[kind]) > 0 {
				r.shown = kind
				break
			}
		}
	}
	alike := func(item reviewItem) int {
		if len(item.Near) == 0 {
			return 0
		}
		return imports.Score(item.Near[0], item.Want)
	}
	nearest := func(item reviewItem) ytm.Item { return item.Near[0] }

	var lines []entry
	lines = append(lines, entry{"actions", func() {
		ui.Column(c).Gap(10).Padding(0, pagePad, 12, pagePad).Children(func() {
			ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
				if button(c, "review-back", "Back to import", icons.CaretLeft, s.SurfaceHighest, s.OnSurface).Clicked() {
					a.closeReview()
				}
				said := count(len(items), "song is waiting", "songs are waiting")
				if len(items) == 0 {
					said = "All checked."
				}
				line(c, said, 14, 700, s.OnSurface)
			})
			if len(items) == 0 {
				return
			}
			text(c, "These were not certain enough to add by themselves. Listen to a suggestion, then use it or skip the song.", 13, 500, s.OnSurfaceVariant)
			ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
				if n := len(of[reviewGood]); n > 0 &&
					button(c, "review-add-good", "Add all "+count(n, "good match", "good matches"), icons.CheckCircleFill, s.Primary, s.OnPrimary).Clicked() {
					a.useMatches(of[reviewGood], nearest)
				}
				var sure []reviewItem
				for _, item := range of[reviewUnsure] {
					if alike(item) >= r.atLeast {
						sure = append(sure, item)
					}
				}
				if len(of[reviewUnsure]) > 0 {
					label := "Add " + itoa(len(sure)) + " unsure, " + itoa(r.atLeast) + "% alike or more"
					if button(c, "review-add-unsure", label, nil, s.SurfaceHighest, s.OnSurface).Clicked() {
						a.useMatches(sure, nearest)
					}
					for _, level := range []int{50, 60, 70, 80} {
						if smallChip(c, s, "atleast-"+itoa(level), itoa(level)+"%", r.atLeast == level) {
							r.atLeast = level
						}
					}
				}
				if button(c, "review-skip-all", "Skip all that are left", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
					a.ask("Skip all?", "The "+count(len(items), "song", "songs")+" left will not be added, or asked about again.", "Skip them", "", false,
						func(string) { a.skipMatches(r.waiting()) })
				}
			})
			ui.Row(c).Gap(6).Wrap().Children(func() {
				for kind, name := range reviewNames {
					if chip(c, s, "review-tab-"+itoa(kind), name+" "+itoa(len(of[kind])), r.shown == kind) {
						r.shown, r.expanded = kind, ""
					}
				}
			})
		})
	}})
	for _, item := range of[r.shown] {
		key := item.key()
		lines = append(lines, entry{"review" + key, func() { a.reviewRow(c, s, item, r.expanded == key, alike(item)) }})
	}
	if r.list == nil {
		r.list = &ui.ListState{}
	}
	a.entries(c, "review", r.list, lines)
}

// reviewRow is one waiting song; opened, it shows the choices.
func (a *App) reviewRow(c *ui.Context, s theme.Scheme, item reviewItem, open bool, alike int) {
	ui.Column(c.Key("row")).Gap(6).Margin(0, pagePad, 8, pagePad).Padding(12, 16, 12, 16).Radius(theme.RadiusLarge).
		Background(s.SurfaceLow).MaxWidth(820).Children(func() {
		head := ui.ButtonBase(c.Key("head")).Row().Gap(12).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("Check " + item.Want.Title)
		head.Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).AlignItems(ui.Start).Children(func() {
				line(c, wantedName(item.Want), 14, 800, s.OnSurface)
				from := "From " + item.List
				if len(item.Near) > 0 {
					from += " · nearest: " + item.Near[0].Title + " · " + item.Near[0].Artist
				}
				line(c, from, 12.5, 500, s.OnSurfaceVariant)
			})
			if len(item.Near) > 0 {
				line(c, itoa(alike)+"%", 14, 800, s.Primary)
			}
		})
		if head.Clicked() {
			if open {
				a.review.expanded = ""
			} else {
				a.review.expanded = item.key()
			}
		}
		if !open {
			return
		}
		if len(item.Near) == 0 {
			line(c, "YouTube Music gave nothing for this song.", 12.5, 600, s.OnSurfaceVariant)
		}
		for i, found := range item.Near {
			ui.Row(c.Key(i)).Gap(12).AlignItems(ui.Center).Padding(4, 0, 4, 0).Children(func() {
				a.cover(c, library.Track{Video: found.VideoID, Art: found.Thumbnail, Title: found.Title, Artist: found.Artist}, 46, 46, theme.RadiusSmall, 128)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() {
					line(c, found.Title, 13.5, 700, s.OnSurface)
					detail := found.Artist
					if found.Seconds > 0 {
						detail += " · " + clock(found.Seconds)
						if item.Want.Seconds > 0 {
							detail += " (wanted " + clock(item.Want.Seconds) + ")"
						}
					}
					line(c, detail, 12, 500, s.OnSurfaceVariant)
				})
				line(c, itoa(imports.Score(found, item.Want))+"%", 12.5, 800, s.OnSurfaceVariant)
				icon, label := icons.PlayFill, "Listen to "+found.Title
				if a.trying(found) {
					icon, label = icons.PauseFill, "Pause "+found.Title
				}
				if iconButton(c, "listen", label, icon, 38, s.OnSurface, s.SurfaceHighest).Clicked() {
					a.tryOut(found)
				}
				if smallChip(c, s, "use", "Use this", false) {
					a.endPreview()
					a.useMatches([]reviewItem{item}, func(reviewItem) ytm.Item { return found })
				}
			})
		}
		ui.Row(c).Children(func() {
			if smallChip(c, s, "skip", "Skip this song", false) {
				a.endPreview()
				a.skipMatches([]reviewItem{item})
			}
		})
	})
}
