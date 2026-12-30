package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/discord"
	"museflow/internal/library"
	"museflow/internal/theme"
)

// discordPage is where an application, and so an ID, is made.
const discordPage = "https://discord.com/developers/applications"

type presence interface {
	Set(discord.Activity)
	Close()
}

type discordStatus struct {
	// open makes a presence; nil where there is no Discord to talk to.
	open  func(id string) presence
	on    presence
	id    string
	draft string
	// shown is what was last asked for.
	shown discord.Activity
}

// syncDiscord brings the status in line with what plays; it runs with the
// regular tick.
func (a *App) syncDiscord() {
	d := &a.discord
	st := a.lib.Settings()
	want := ""
	if st.Discord && !st.Offline && !a.unheard() {
		want = st.DiscordID
	}
	if want != d.id {
		if d.on != nil {
			d.on.Set(discord.Activity{})
			d.on.Close()
		}
		d.on, d.id, d.shown = nil, "", discord.Activity{}
		if d.open != nil && discord.ValidID(want) {
			d.on, d.id = d.open(want), want
		}
	}
	if d.on == nil {
		return
	}
	next := a.activity()
	// The start moves a little with every look; only a jump is news.
	same := next.Title == d.shown.Title && next.Artist == d.shown.Artist && next.Art == d.shown.Art &&
		next.Start.Sub(d.shown.Start).Abs() < 3*time.Second
	if same {
		return
	}
	d.shown = next
	d.on.Set(next)
}

// activity is the status for the song playing, or none while paused.
func (a *App) activity() discord.Activity {
	t, ok := a.track(a.current)
	if !ok || !a.player.Playing() {
		return discord.Activity{}
	}
	start := time.Now().Add(-time.Duration(a.position() / a.sound().Rate() * float64(time.Second)))
	out := discord.Activity{Title: t.Title, Artist: t.Artist, Album: t.Album, Start: start}
	if t.Seconds > 0 {
		out.End = start.Add(time.Duration(t.Seconds / a.sound().Rate() * float64(time.Second)))
	}
	// Only a picture that is already on the internet can be shown.
	if strings.HasPrefix(t.Art, "https://") {
		out.Art = t.Art
	}
	return out
}

func (a *App) discordCard(c *ui.Context, s theme.Scheme) {
	st := a.lib.Settings()
	d := &a.discord
	save := func(change func(*library.Settings)) {
		now := a.lib.Settings()
		change(&now)
		a.lib.SetSettings(now)
		a.save()
	}
	if discord.ValidID(st.DiscordID) {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			line(c, "Application "+st.DiscordID, 13, 600, s.OnSurfaceVariant).Grow(1).MinWidth(0)
			label, fill, ink := "Turn on", s.Primary, s.OnPrimary
			if st.Discord {
				label, fill, ink = "Turn off", s.SurfaceHighest, s.OnSurface
			}
			if button(c, "discord-remove", "Remove", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
				save(func(n *library.Settings) { n.Discord, n.DiscordID = false, "" })
			}
			if button(c, "discord-switch", label, nil, fill, ink).Clicked() {
				save(func(n *library.Settings) { n.Discord = !st.Discord })
			}
		})
		return
	}
	text(c, "Discord names the status after an application of your own: make one called MuseFlow on its developer page and paste its Application ID.",
		12.5, 500, s.OnSurfaceVariant).LineHeight(1.4)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Height(40).PaddingX(14).AlignItems(ui.Center).Radius(theme.RadiusFull).Background(s.SurfaceHighest).Children(func() {
			ui.TextInputBase(c.Key("discord-id"), &d.draft).Grow(1).MinWidth(0).FontSize(13.5).TextColor(s.OnSurface).
				Label("Discord application ID").Placeholder("Application ID")
		})
		if button(c, "discord-open", "Developer page", nil, s.SurfaceHighest, s.OnSurface).Clicked() && a.openURL != nil {
			if err := a.openURL(discordPage); err != nil {
				a.say(err.Error())
			}
		}
		if button(c, "discord-save", "Save", nil, s.Primary, s.OnPrimary).Clicked() {
			id := strings.TrimSpace(d.draft)
			if !discord.ValidID(id) {
				a.say("An Application ID is a long number")
				return
			}
			d.draft = ""
			save(func(n *library.Settings) { n.Discord, n.DiscordID = true, id })
		}
	})
}
