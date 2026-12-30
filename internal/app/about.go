package app

import (
	"github.com/egoist/mygo/ui"

	"museflow/internal/assets"
	"museflow/internal/icons"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

// Who makes MuseFlow, as the phone app says it. It is shown on the last
// welcome page and under Settings, About; those who helped are named under
// About only.
const (
	developerName  = "Mynul Kabir Nayem"
	developerEmail = "mynulkbr@gmail.com"
	githubURL      = "https://github.com/Panduu3163"
	// Stars are given to a project, so the button leads here and not to the
	// profile.
	repoURL = "https://github.com/Panduu3163/Museflow-PC"
)

// A contributor has helped make MuseFlow. Their picture is the one of their
// GitHub account, asked for when it is shown, so that it stays theirs to
// change.
type contributor struct{ name, role, login, picture string }

var contributors = []contributor{
	{"Md Sakib Rahman", "Tester · MuseFlow for Linux", "Md-Sakib-Rahman", "https://avatars.githubusercontent.com/u/101838652?s=192"},
}

// openLink shows an address in the program the user has for it.
func (a *App) openLink(address string) {
	if a.openURL == nil {
		return
	}
	if err := a.openURL(address); err != nil {
		a.say("Nothing on this PC can open that")
	}
}

// choiceRow is a rounded row with an icon, a title and a line, and something
// at its end. All of it is the button.
func choiceRow(c *ui.Context, s theme.Scheme, key string, icon *ui.SVG, title, note string, end *ui.SVG, endInk ui.Color) bool {
	return leadRow(c, s, key, func() { ui.Icon(c, icon).FontSize(24).TextColor(s.Primary) }, title, note, end, endInk)
}

// leadRow is such a row with anything at its start.
func leadRow(c *ui.Context, s theme.Scheme, key string, lead func(), title, note string, end *ui.SVG, endInk ui.Color) bool {
	row := ui.ButtonBase(c.Key(key)).Row().MinHeight(64).Padding(12, 16, 12, 16).Gap(14).AlignItems(ui.Center).
		Radius(theme.RadiusLarge).Cursor(ui.CursorPointer).Label(title).Shrink(0)
	row.Background(state(row, s.SurfaceHigh, s.OnSurface))
	pressed(row, 0.98)
	row.Children(func() {
		lead()
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() {
			text(c, title, 14, 800, s.OnSurface)
			if note != "" {
				text(c, note, 12.5, 500, s.OnSurfaceVariant).LineHeight(1.35)
			}
		})
		if end != nil {
			ui.Icon(c, end).FontSize(18).TextColor(endInk)
		}
	})
	return row.Clicked()
}

// developerPicture is their photo in a circle.
func (a *App) developerPicture(c *ui.Context, s theme.Scheme, size float32) {
	if a.photo == nil {
		a.photo, _ = ui.DecodeBitmap(assets.Developer)
	}
	ui.Box(c).Size(size, size).Radius(size / 2).Background(s.PrimaryContainer).Shrink(0).
		Label("Picture of " + developerName).Draw(func(p *ui.Painter, r ui.Rect) {
		if a.photo != nil {
			p.Clip(r, size/2, func() { p.Image(a.photo, r, ui.Cover) })
		}
	})
}

// contributorRows are those who helped, each leading to their GitHub page.
func (a *App) contributorRows(c *ui.Context, s theme.Scheme) {
	online := !a.lib.Settings().Offline
	line(c, "Contributors", 12.5, 800, s.OnSurfaceVariant).Padding(8, 4, 0, 4)
	for _, who := range contributors {
		face := ytm.Item{BrowseID: "github-" + who.login, Title: who.name}
		if online {
			face.Thumbnail = who.picture
		}
		if leadRow(c, s, "contributor-"+who.login, func() { a.cover(c, cardArt(face), 40, 40, 20, 192) },
			who.name, who.role, icons.ArrowSquareOut, s.OnSurfaceVariant) {
			a.openLink("https://github.com/" + who.login)
		}
	}
}

// maker is who makes the app, how to reach them, and a way to star the
// project.
func (a *App) maker(c *ui.Context, s theme.Scheme) {
	ui.Column(c.Key("maker")).Gap(10).Children(func() {
		ui.Column(c).Gap(4).AlignItems(ui.Center).PaddingY(2).Children(func() {
			a.developerPicture(c, s, 104)
			text(c, developerName, 20, 800, s.OnSurface).Margin(6, 0, 0, 0)
			text(c, "Developer", 12.5, 800, s.Primary)
			text(c, "I make MuseFlow on my own, in my spare time. If you enjoy it, a star helps a lot.", 13, 500, s.OnSurfaceVariant).
				TextAlign(ui.Center).LineHeight(1.4).MaxWidth(360)
		})
		if choiceRow(c, s, "maker-github", icons.Code, "GitHub", "github.com/Panduu3163", icons.ArrowSquareOut, s.OnSurfaceVariant) {
			a.openLink(githubURL)
		}
		if choiceRow(c, s, "maker-email", icons.Envelope, "Email", developerEmail, icons.ArrowSquareOut, s.OnSurfaceVariant) {
			a.openLink("mailto:" + developerEmail + "?subject=MuseFlow%20for%20PC")
		}
		if button(c, "maker-star", "Star MuseFlow on GitHub", icons.StarFill, s.Primary, s.OnPrimary).Height(48).Clicked() {
			a.openLink(repoURL)
		}
		text(c, "Opens GitHub in your browser. Click Star there; it needs a GitHub account.", 12, 500, s.OnSurfaceVariant).
			TextAlign(ui.Center)
	})
}
