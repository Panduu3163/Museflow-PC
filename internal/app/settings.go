package app

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	audio "museflow/internal/player"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/lyrics"
	"museflow/internal/theme"
)

// Settings is a list of categories beside their contents, as in Windows'
// Settings, with a search over all of them. Each option is one row: what it is
// on the left, the control on the right.

type setting struct {
	group, title, note string
	// words are more that a search should find it by.
	words string
	show  func(key string)
}

type settingsTab struct {
	name, about string
	icon        *ui.SVG
	items       []setting
}

// matches says every word of the query is somewhere in the setting.
func (t settingsTab) matches(item setting, query string) bool {
	all := strings.ToLower(t.name + " " + item.group + " " + item.title + " " + item.note + " " + item.words)
	for _, word := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(all, word) {
			return false
		}
	}
	return true
}

func settingText(c *ui.Context, s theme.Scheme, title, note string) {
	if title != "" {
		text(c, title, 14, 700, s.OnSurface)
	}
	if note != "" {
		text(c, note, 12.5, 500, s.OnSurfaceVariant).LineHeight(1.4)
	}
}

// settingRow is an option with its control at the right.
func settingRow(c *ui.Context, s theme.Scheme, key, title, note string, control func()) {
	ui.Row(c.Key(key)).MinHeight(62).Padding(12, 18).Gap(16).AlignItems(ui.Center).Background(s.SurfaceLow).Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() { settingText(c, s, title, note) })
		control()
	})
}

// settingBlock is an option whose control needs the whole width.
func settingBlock(c *ui.Context, s theme.Scheme, key, title, note string, body func()) {
	ui.Column(c.Key(key)).Padding(14, 18, 16, 18).Gap(10).Background(s.SurfaceLow).Children(func() {
		if title != "" || note != "" {
			ui.Column(c).Gap(2).Children(func() { settingText(c, s, title, note) })
		}
		body()
	})
}

func (a *App) settingsTabs(c *ui.Context, s theme.Scheme) []settingsTab {
	st := a.lib.Settings()
	look := st.Look
	keep := func(change func(*library.Settings)) {
		now := a.lib.Settings()
		change(&now)
		a.lib.SetSettings(now)
		a.save()
	}
	// The kinds of option.
	toggle := func(group, title, note, words string, on bool, set func(bool)) setting {
		return setting{group, title, note, words, func(key string) {
			// The whole row is the switch.
			row := ui.ButtonBase(c.Key(key)).Row().MinHeight(62).Padding(12, 18, 12, 18).Gap(16).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Label(title)
			row.Background(state(row, s.SurfaceLow, s.OnSurface))
			row.Children(func() {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() { settingText(c, s, title, note) })
				value := on
				if ui.Switch(c.Key("switch"), &value).Label(title + " switch").Changed() {
					set(value)
				}
			})
			if row.Clicked() {
				set(!on)
			}
		}}
	}
	action := func(group, title, note, words, label string, icon *ui.SVG, do func()) setting {
		return setting{group, title, note, words, func(key string) {
			settingRow(c, s, key, title, note, func() {
				if button(c, "do", label, icon, s.SurfaceHighest, s.OnSurface).Clicked() {
					do()
				}
			})
		}}
	}
	pick := func(group, title, note, words string, choices []choice, chosen int, set func(int)) setting {
		return setting{group, title, note, words, func(key string) {
			// Long rows of choices go under their title.
			control := func() {
				if picked := a.segments(c, s, "pick", choices, chosen); picked != chosen && picked >= 0 {
					set(picked)
				}
			}
			if len(choices) > 4 {
				settingBlock(c, s, key, title, note, func() { ui.Row(c).Children(control) })
				return
			}
			settingRow(c, s, key, title, note, control)
		}}
	}
	block := func(group, title, note, words string, body func()) setting {
		return setting{group, title, note, words, func(key string) { settingBlock(c, s, key, title, note, body) }}
	}
	named := func(labels ...string) []choice {
		out := make([]choice, len(labels))
		for i, label := range labels {
			out[i] = choice{label: label, shown: label}
		}
		return out
	}

	var tabs []settingsTab

	if a.account.window != nil {
		items := []setting{block("YouTube Music", "", "", "account sign in out google login", func() { a.accountCard(c, s) })}

		if a.account.signed {
			items = append(items,
				toggle("YouTube Music", "Like songs on YouTube Music too", "A heart here is a like on your account.", "sync", !st.NoLikeSync,
					func(v bool) { keep(func(n *library.Settings) { n.NoLikeSync = !v }) }),
				toggle("YouTube Music", "Fetch my library once a day", "Your playlists, likes and follows stay up to date.", "sync", !st.NoAccountSync,
					func(v bool) { keep(func(n *library.Settings) { n.NoAccountSync = !v }) }))
		}
		items = append(items, action("Other services", "Import music", "Bring songs and playlists from a link or a file.",
			"spotify youtube playlist link file", "Import", icons.Plus, a.openImport))
		if a.lastfm.vault != nil {
			items = append(items, block("Last.fm", "Scrobbling", "Keeps a record of what you listen to on your Last.fm profile.", "lastfm last.fm scrobble scrobbling", func() { a.lastfmCard(c, s) }))
		}
		tabs = append(tabs, settingsTab{"Account", "Sign-in and the services you connect", icons.UserCircle, items})
	}

	mode := 0
	switch {
	case look.System:
		mode = 0
	case look.Black:
		mode = 3
	case st.Light:
		mode = 2
	default:
		mode = 1
	}
	corners := []int{-1, 8, 0, 44}
	corner := -1
	for i, v := range corners {
		if look.Corner == v {
			corner = i
		}
	}
	appearance := []setting{
		pick("Theme", "Mode", "System follows Windows. Pure black suits OLED screens.", "dark light theme system windows", named("System", "Dark", "Light", "Pure black"), mode, func(i int) {
			keep(func(n *library.Settings) { n.Look.System, n.Light, n.Look.Black = i == 0, i == 2, i == 3 })
		}),
		block("Theme", "Accent colour", "", "color theme", func() {
			ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
				for _, accent := range accents {
					seed := theme.Seed
					if accent.hex != "" {
						seed = ui.Hex(accent.hex)
					}
					chosen := !look.FromCover && look.Accent == accent.hex
					dot := ui.ButtonBase(c.Key("accent-"+accent.name)).Size(36, 36).Radius(18).Center().Cursor(ui.CursorPointer).
						Label(accent.name).Tooltip(accent.name).Background(seed)
					pressed(dot, 0.86)
					if chosen {
						dot.Border(3, s.OnSurface)
					}
					if dot.Clicked() {
						a.setLook(func(l *library.Look) { l.Accent, l.FromCover = accent.hex, false })
					}
				}
			})
		}),
		toggle("Theme", "Take the colour from the playing cover", "The app is tinted by what you are listening to.", "color accent artwork", look.FromCover,
			func(v bool) { a.setLook(func(l *library.Look) { l.FromCover = v }) }),
		block("Theme", "Palette", "How boldly the colour is used.", "tonal vibrant expressive gradient neutral monochrome grey black white",
			func() { a.paletteTiles(c, s) }),
		pick("Shape and motion", "Cover corners", "", "rounded square artwork", named("Square", "Slight", "Rounded", "Very round"), corner, func(i int) {
			a.setLook(func(l *library.Look) { l.Corner = corners[i] })
		}),
		pick("Shape and motion", "Size of everything", "Also Ctrl with plus, minus and 0. A small window limits how large.", "zoom scale bigger smaller text", named("80%", "90%", "100%", "110%", "125%"),
			slices.Index(zooms, a.zoomPercent()), func(i int) { a.setZoom(zooms[i]) }),
		toggle("Shape and motion", "Reduce motion", "Pages and controls change at once.", "animation", look.Still,
			func(v bool) { a.setLook(func(l *library.Look) { l.Still = v }) }),
		toggle("Home", "Greeting card", "The greeting at the top of Home, with this week's listening.", "home up late card week banner", !st.NoHomeCard,
			a.showHomeCard),
	}
	tabs = append(tabs, settingsTab{"Appearance", "Theme, colour and motion", icons.Sun, appearance})

	sizes := []int{21, 0, 36, 46}
	size := -1
	for i, v := range sizes {
		if look.LyricSize == v {
			size = i
		}
	}
	styles := []string{"", "wheel", "pill"}
	transport := 0
	for i, v := range styles {
		if look.Transport == v {
			transport = i
		}
	}
	playerItems := []setting{
		block("Full player", "Background", "", "full screen gradient blur mesh glow apple", func() { a.backgroundTiles(c, s) }),
		pick("Full player", "Play buttons", "", "round wheel pill transport", named("Round", "Wheel", "Pill"), transport, func(i int) {
			a.setLook(func(l *library.Look) { l.Transport = styles[i] })
		}),
		block("Player bar", "Floating player background", "", "bottom bar mini", func() {
			ui.Row(c).Gap(8).Wrap().Children(func() {
				for _, choice := range backgrounds {
					if smallChip(c, s, "bar-"+choice.label, choice.label, look.Bar == choice.key) {
						a.setLook(func(l *library.Look) { l.Bar = choice.key })
					}
				}
			})
		}),
		block("Seek bar", "Style", "Point at one to see it move.", "progress wave", func() { a.seekTiles(c, s) }),
		toggle("Seek bar", "Show the codec", "What is playing, such as OPUS · 160 kbps, in the player bar and the full player.", "format bitrate quality flac", look.Codec,
			func(v bool) { a.setLook(func(l *library.Look) { l.Codec = v }) }),
	}
	tabs = append(tabs, settingsTab{"Player", "How the player looks", icons.MusicNote, playerItems})

	under := st.Under
	change := func(set func(*library.Under)) { keep(func(n *library.Settings) { set(&n.Under) }) }
	lyricItems := []setting{
		pick("Look", "Text size", "", "font words lyrics", named("Small", "Medium", "Large", "Huge"), size, func(i int) {
			a.setLook(func(l *library.Look) { l.LyricSize = sizes[i] })
		}),
		toggle("Look", "Centre the lyrics", "", "align words", look.LyricCentred,
			func(v bool) { a.setLook(func(l *library.Look) { l.LyricCentred = v }) }),
		toggle("Look", "Blur the lines not being sung", "", "focus words lyrics", look.LyricBlur,
			func(v bool) { a.setLook(func(l *library.Look) { l.LyricBlur = v }) }),
		toggle("Under each line", "Lyrics in English letters", "Hindi, Urdu, Malayalam, Tamil, Telugu, Punjabi and other Indian languages, Korean, Japanese kana, Russian and Greek. Works without the internet and needs no account.",
			"lyrics romanize romanise hinglish transliteration roman", !under.NoRoman,
			func(v bool) { change(func(u *library.Under) { u.NoRoman = !v }) }),
		toggle("Under each line", "Other alphabets through the translation service", "Chinese, Thai and the rest that cannot be sounded out on this PC.",
			"lyrics romanize romaji korean japanese russian greek", under.AllScripts,
			func(v bool) { change(func(u *library.Under) { u.AllScripts = v }) }),
		toggle("Translation", "Translate other languages", "English and Bangla are left as they are. Needs a free key below.",
			"lyrics translate meaning", !under.NoTranslate,
			func(v bool) { change(func(u *library.Under) { u.NoTranslate = !v }) }),
		block("Translation", "Translate into", "", "lyrics language english bangla hindi urdu spanish", func() {
			ui.Row(c).Gap(8).Wrap().Children(func() {
				for _, language := range lyrics.Languages {
					if smallChip(c, s, "to-"+language.Code, language.Name, lyrics.LanguageFor(under.To) == language) {
						change(func(u *library.Under) { u.To = language.Code })
					}
				}
			})
		}),
		block("Translation", "Service and key", "Only the lines in other languages are sent to it.",
			"lyrics api key gemini groq openrouter mistral deepl", func() { a.translationKey(c, s) }),
		pick("Translation", "Style", "", "lyrics natural poetic literal", named("Natural", "Word for word"), map[bool]int{true: 1}[under.Literal], func(i int) {
			change(func(u *library.Under) { u.Literal = i == 1 })
		}),
	}
	tabs = append(tabs, settingsTab{"Lyrics", "How the words look, and what goes under them", icons.MicrophoneStage, lyricItems})

	snd := a.sound()
	fade := 0
	var fades []choice
	for i, v := range crossfades {
		label, shown := "No crossfade", "Off"
		if v > 0 {
			shown = itoa(int(v)) + " s"
			label = "Crossfade " + shown
		}
		fades = append(fades, choice{label: label, shown: shown})
		if st.Crossfade == v {
			fade = i
		}
	}
	rate := -1
	var rates []choice
	for i, v := range speeds {
		shown := strconv.FormatFloat(v, 'f', -1, 64) + "×"
		rates = append(rates, choice{label: shown, shown: shown})
		if snd.Rate() == v {
			rate = i
		}
	}
	playback := []setting{}
	if a.outputs.list != nil {
		playback = append(playback, block("Output", "Play on", "Which speakers or headphones MuseFlow uses. Other programs stay where they are.",
			"output device speakers headphones monitor hdmi", func() { a.outputChips(c, s) }))
	}
	playback = append(playback, []setting{
		action("Sound", "Equalizer and sleep timer", "Ten bands, presets, and when to stop. "+a.sleepSummary(), "eq bass treble sleep",
			"Sound settings", icons.Equalizer, a.openSound),
		toggle("Sound", "Even loudness", "Quiet and loud songs play at a like level.", "normalise volume", snd.Loudness,
			func(v bool) { a.setSound(func(n *audio.Sound) { n.Loudness = v }) }),
		pick("Sound", "Crossfade", "How long one song fades into the next.", "gapless transition", fades, fade, func(i int) { a.setCrossfade(crossfades[i]) }),
		pick("Sound", "Audio quality", "Below Best (about 160 kbps), downloads are smaller too and no songs are kept for replaying. From the next song.",
			"data saver bitrate kbps medium low opus streaming", named("Best", "Medium", "Data saver", "Lowest"),
			max(0, slices.IndexFunc(qualities, func(q struct {
				key, name string
				kbps      int
			}) bool {
				return q.key == st.Quality
			})), func(i int) {
				keep(func(n *library.Settings) { n.Quality = qualities[i].key })
				a.applyQuality()
			}),
		pick("Sound", "Loudness level", "Turns every song down or up, holding the peaks so that loud does not crackle.", "quiet normal loud aggressive gain volume",
			named("Quiet", "Normal", "Loud", "Aggressive"), max(0, slices.Index([]string{"quiet", "", "loud", "aggressive"}, snd.Level)), func(i int) {
				a.setSound(func(n *audio.Sound) { n.Level = audio.Levels[i].Key })
			}),
		pick("Sound", "Speed", "", "tempo faster slower", rates, rate, func(i int) {
			a.setSound(func(n *audio.Sound) { n.Speed = speeds[i] })
		}),
		toggle("Queue", "Skip disliked songs", "Songs you have disliked here are passed over. Picking one yourself still plays it.", "dislike thumbs down auto", st.SkipDisliked,
			func(v bool) { keep(func(n *library.Settings) { n.SkipDisliked = v }) }),
		toggle("Queue", "Skip songs made with AI", "Those YouTube marks as made with AI. Music nobody labelled may still play.", "artificial generated filter", st.SkipAI,
			func(v bool) {
				keep(func(n *library.Settings) { n.SkipAI = v })
				if t, ok := a.track(a.current); ok && v && a.player.Playing() {
					a.checkAI(t)
				}
			}),
		toggle("Queue", "Play similar songs when an online queue ends", "Radio keeps the music going, as on your phone.", "autoplay", !st.NoAutoplay,
			func(v bool) { keep(func(n *library.Settings) { n.NoAutoplay = !v }) }),
		toggle("Privacy", "Private session", "What you play is not remembered: not in history, stats, Wrapped or recommendations, and not sent to Last.fm or Discord. It stays on until you switch it off.",
			"incognito history private listening", st.Private, func(v bool) { a.setPrivate(v) }),
		toggle("Internet", "Search and stream from YouTube Music",
			"What you search for and play is sent to YouTube Music, and a song's name to free lyrics services (LyricsPlus, BetterLyrics, LRCLIB, KuGou, SimpMusic) for its words.", "online offline privacy", !st.Offline,
			func(v bool) { keep(func(n *library.Settings) { n.Offline = !v }) }),
		block("Replaying", "Songs kept on this PC", "A song you have played for half a minute is kept, to start at once and without the internet. The least lately played make room.",
			"cache offline replay storage folder", func() { a.cacheSettings(c, s) }),
	}...)
	if a.tool.path != "" {
		playback = append(playback,
			block("Helper program", "yt-dlp", "Used when the direct request for a song fails. It is looked at once a day; only the project's own release is ever installed, after checking it.",
				"youtube download update version", func() { a.toolSettings(c, s) }),
			toggle("Helper program", "Update yt-dlp by itself", "A newer release is installed as soon as it is found.", "automatic update", st.ToolAuto,
				func(v bool) {
					keep(func(n *library.Settings) { n.ToolAuto = v })
					if v {
						a.updateTool()
					}
				}))
	}
	tabs = append(tabs, settingsTab{"Playback", "Sound and the queue", icons.SlidersHorizontal, playback})
	tabs = append(tabs, settingsTab{"Desktop", "The window, and MuseFlow alongside your other programs", icons.SquaresFour, a.desktopSettings(c, s, toggle, keep)})

	if a.control.path != "" {
		note := "An assistant on this PC, such as Claude, can then search, queue and control what plays. Nothing is opened to the network."
		ai := []setting{toggle("Assistants", "Let AI assistants control MuseFlow", note, "mcp claude ai assistant model context protocol", st.Control,
			func(v bool) {
				keep(func(n *library.Settings) { n.Control = v })
				a.syncControl()
			})}
		if st.Control {
			ai = append(ai, block("Assistants", "Connect one", "MuseFlow has to be open while the assistant uses it.", "mcp setup configuration copy",
				func() { a.controlCard(c, s) }))
		}
		tabs = append(tabs, settingsTab{"AI control", "Let an assistant on this PC drive the player", icons.Waveform, ai})
	}

	var folders []setting
	for _, folder := range a.lib.Folders() {
		folders = append(folders, setting{"Watched folders", folder, "", "remove folder", func(key string) {
			settingRow(c, s, key, folder, "", func() {
				if iconButton(c, "remove", "Remove "+folder, icons.Trash, 34, s.OnSurfaceVariant, ui.Transparent).Clicked() {
					a.removeFolder(folder)
				}
			})
		}})
	}
	if len(folders) == 0 {
		folders = append(folders, setting{"Watched folders", "No folder yet", "Add one, and its music joins your library.", "", func(key string) {
			settingRow(c, s, key, "No folder yet", "Add one, and its music joins your library.", func() {})
		}})
	}
	folders = append(folders, setting{"Watched folders", "Add or scan", "New files are picked up by a scan.", "add folder scan rescan music files", func(key string) {
		settingRow(c, s, key, "Add or scan", "New files are picked up by a scan.", func() {
			if button(c, "settings-scan", "Scan again", icons.ArrowClockwise, s.SurfaceHighest, s.OnSurface).Clicked() {
				a.rescan()
			}
			if button(c, "settings-add", "Add folder", icons.FolderPlus, s.Primary, s.OnPrimary).Clicked() {
				a.addFolder()
			}
		})
	}})
	tabs = append(tabs, settingsTab{"Music folders", "The music on this PC", icons.FolderOpen, folders})

	tabs = append(tabs, settingsTab{"Devices", "Use your phone with this PC", phoneIcon, []setting{
		action("Remote", "Control from your phone", "Change songs and volume from your phone over your own network.", "remote connect wifi qr",
			"Phone control", phoneIcon, a.openPhone),
	}})

	tabs = append(tabs, settingsTab{"Backup", "Keep your library safe, or bring it over", icons.Download, []setting{
		toggle("Automatic", "Back up every day", "A copy of songs, likes, playlists, history and settings, made once a day on this PC. Music files are not included.",
			"automatic daily auto backup", !st.NoAutoBackup, func(v bool) { keep(func(n *library.Settings) { n.NoAutoBackup = !v }) }),
		block("Automatic", "Daily backups", "", "automatic daily restore folder", func() { a.backupCard(c, s) }),
		action("Backup", "Back up this PC", "Songs, likes, playlists, history and settings in one file. Music files are not included.", "export save",
			"Back up", icons.Download, a.exportBackup),
		action("Restore", "Restore a backup", "From this PC or from the phone app.", "import phone android", "Restore…", icons.ArrowClockwise, a.chooseFile),
		block("Listening history", "What you have played", "It stays on this PC and makes your stats and Wrapped.", "history clear stats privacy delete",
			func() { a.historyCard(c, s) }),
	}})

	keys := []setting{{"Keyboard", "Change a shortcut", "Click one, then press the new keys. Esc leaves it as it was.", "shortcut key reset", func(key string) {
		settingRow(c, s, key, "Change a shortcut", "Click one, then press the new keys. Esc leaves it as it was.", func() {
			if button(c, "keys-reset", "Reset all", icons.ArrowClockwise, s.SurfaceHighest, s.OnSurface).Clicked() {
				a.resetKeys()
			}
		})
	}}}
	for _, action := range keyActions {
		keys = append(keys, setting{"Keyboard", action.does, "", a.keysFor(action) + " shortcut key", func(key string) { a.keyRow(c, s, key, action) }})
	}
	for _, k := range []struct{ does, keys string }{
		{"Full screen in the player", "F11"}, {"Go back", "Esc"}, {"Bigger or smaller", "Ctrl + / âˆ’, Ctrl + 0"},
		{"More for a song, album or card", "Right-click"}, {"Turn the volume", "Mouse wheel over it"},
	} {
		keys = append(keys, setting{"Always", k.does, "", k.keys + " shortcut key mouse", func(key string) {
			settingRow(c, s, key, k.does, "", func() {
				line(c, k.keys, 12.5, 800, s.OnSurface).Padding(5, 10, 5, 10).Radius(theme.RadiusSmall).Background(s.SurfaceHighest)
			})
		}})
	}
	tabs = append(tabs, settingsTab{"Shortcuts", "Quicker ways round", icons.ListBullets, keys})

	about := []setting{
		block("MuseFlow", "MuseFlow for PC", "Written in Go with MyGo, ffmpeg and oto. Licensed under GPL-3.0.", "version licence", func() {
			ui.Image(c, mark).Size(44, 44)
		}),
	}
	version := "This version of MuseFlow"
	if a.upd.current != "" {
		version = "Version " + a.upd.current
	}
	about = append(about,
		block("Updates", version, "", "update upgrade newer release check version download", func() { a.updatesCard(c, s) }),
		toggle("Updates", "Check for updates by itself", "Once a day, MuseFlow asks GitHub for a newer version. Nothing about you or your music is sent.",
			"automatic update startup", !st.NoUpdateCheck, func(v bool) {
				keep(func(n *library.Settings) { n.NoUpdateCheck = !v })
				if v {
					a.upd.checked = time.Time{}
					a.checkUpdate(false)
				}
			}),
		action("Updates", "What’s new", "What this version changed.", "changelog release notes", "Read", icons.ListBullets,
			func() { a.notesOpen = true }),
		block("People", "Who makes MuseFlow", "", "about developer contributor tester linux contact email github star author credits", func() {
			a.maker(c, s)
			a.contributorRows(c, s)
		}))
	about = append(about, block("Help", "Something not working?", "The log records what went wrong, with no passwords or cookies in it.", "log logs report bug ffmpeg version support",
		func() { a.helpCard(c, s) }))
	if a.help.systemTool != "" || st.SystemTool {
		about = append(about, toggle("Help", "Use the yt-dlp installed on this PC", "In place of MuseFlow's own copy. From the next start.", "system path youtube", st.SystemTool,
			func(v bool) { keep(func(n *library.Settings) { n.SystemTool = v }) }))
	}
	tabs = append(tabs, settingsTab{"About", "MuseFlow for PC", icons.Info, about})
	return tabs
}

// sleepSummary says whether the sleep timer runs.
func (a *App) sleepSummary() string {
	if a.sleepAfterSong || !a.sleepUntil.IsZero() {
		return a.sleepLabel() + "."
	}
	return ""
}

// backgroundTiles shows each full player background as it looks.
func (a *App) backgroundTiles(c *ui.Context, s theme.Scheme) {
	look := a.lib.Settings().Look
	sample := a.sampleTrack()
	ui.Row(c).Gap(10).Wrap().Children(func() {
		for _, choice := range backgrounds {
			chosen := look.Player == choice.key
			tile := ui.ButtonBase(c.Key("background-" + choice.label)).Column().Width(108).Gap(6).AlignItems(ui.Center).
				Cursor(ui.CursorPointer).Label(choice.label + " background")
			pressed(tile, 0.95)
			tile.Children(func() {
				frame := ui.Box(c).Size(108, 70).Radius(theme.RadiusMedium).Center()
				sf := a.newSurface(c, s, frame, sample, choice.key, false)
				sf.radius, sf.moving, sf.name = theme.RadiusMedium, false, "preview-"+choice.key
				frame.Draw(func(p *ui.Painter, r ui.Rect) {
					a.paint(p, r, sf)
					if choice.key == "halo" {
						a.halo(p, sf, ui.Rect{X: r.X + r.W/2 - 16, Y: r.Y + r.H/2 - 16, W: 32, H: 32}, 8, 0)
					}
					if chosen {
						p.Stroke(r, s.Primary, theme.RadiusMedium, 3)
					}
				})
				frame.Children(func() {
					ui.Box(c).Size(32, 32).Radius(8).Background(white.Alpha(0.22))
				})
				ink := s.OnSurfaceVariant
				if chosen {
					ink = s.OnSurface
				}
				line(c, choice.label, 11.5, 700, ink)
			})
			if tile.Clicked() {
				a.setLook(func(l *library.Look) { l.Player = choice.key })
			}
		}
	})
}

// seekTiles shows each seek bar, moving under the pointer.
func (a *App) seekTiles(c *ui.Context, s theme.Scheme) {
	look := a.lib.Settings().Look
	ui.Row(c).Gap(8).Wrap().Children(func() {
		peaks := sketch("preview")
		for _, style := range seekStyles {
			chosen := look.Seek == style.key
			tile := ui.ButtonBase(c.Key("seek-" + style.label)).Column().Width(116).Gap(4).Padding(8).Radius(theme.RadiusMedium).
				Cursor(ui.CursorPointer).Label(style.label + " seek bar").Background(s.SurfaceHigh)
			if chosen {
				tile.Border(2, s.Primary)
			}
			pressed(tile, 0.95)
			tile.Children(func() {
				playing := tile.Hovered() && !a.still(c)
				ui.Box(c).Width(96).Height(30).Draw(func(p *ui.Painter, r ui.Rect) {
					drawSeek(p, r, style.key, 0.45, false, playing, peaks, s.Primary, s.OnSurface.Alpha(0.2), s.OnSurface)
				})
				line(c, style.label, 11.5, 700, s.OnSurface).TextAlign(ui.Center)
			})
			if tile.Clicked() {
				a.setLook(func(l *library.Look) { l.Seek = style.key })
			}
		}
	})
}

// settingsNav is the list of categories; the mark slides to the chosen one.
func (a *App) settingsNav(c *ui.Context, s theme.Scheme, tabs []settingsTab, chosen int) {
	ui.Column(c.Key("settings-nav")).Width(214).Shrink(0).Gap(10).Children(func() {
		ui.Row(c.Key("settings-find")).Height(40).Padding(0, 6, 0, 14).Gap(8).AlignItems(ui.Center).
			Radius(theme.RadiusFull).Background(s.SurfaceHigh).Children(func() {
			ui.Icon(c, icons.MagnifyingGlass).FontSize(16).TextColor(s.OnSurfaceVariant)
			ui.TextInputBase(c.Key("settings-query"), &a.settingsQuery).Grow(1).MinWidth(0).FontSize(13.5).
				TextColor(s.OnSurface).Label("Find a setting").Placeholder("Find a setting")
			if a.settingsQuery != "" && iconButton(c, "clear", "Clear the search", icons.X, 28, s.OnSurfaceVariant, ui.Transparent).Clicked() {
				a.settingsQuery = ""
			}
		})
		list := ui.Column(c.Key("categories")).Gap(2)
		var at, tall float32
		list.Children(func() {
			for i, tab := range tabs {
				on := i == chosen && a.settingsQuery == ""
				b := ui.ButtonBase(c.Key(tab.name)).Row().Height(42).Gap(12).Padding(0, 14, 0, 16).AlignItems(ui.Center).Justify(ui.Start).
					Radius(theme.RadiusMedium).Cursor(ui.CursorPointer).Label(tab.name)
				fill, ink := state(b, ui.Transparent, s.OnSurface), s.OnSurfaceVariant
				if on {
					ink = s.OnSurface
					if r := b.LayoutBounds(); r.H > 0 {
						at, tall = r.Y-list.LayoutBounds().Y, r.H
						fill = ui.Transparent
					} else {
						fill = s.OnSurface.Alpha(0.1)
						c.Invalidate()
					}
				}
				b.Background(fill)
				b.Children(func() {
					ui.Icon(c, tab.icon).FontSize(18).TextColor(ink)
					line(c, tab.name, 13.5, 700, ink)
				})
				if b.Clicked() {
					a.settingsTab, a.settingsQuery = tab.name, ""
					a.scrollFor(pageSettings).Y = 0
				}
			}
		})
		if tall > 0 {
			y := at
			if !a.still(c) {
				y = list.AnimateTo("mark", at, ui.Animation{Duration: 340 * time.Millisecond, Ease: settle})
			}
			list.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(ui.Rect{X: r.X, Y: r.Y + y, W: r.W, H: tall}, s.OnSurface.Alpha(0.1), theme.RadiusMedium)
				p.Fill(ui.Rect{X: r.X, Y: r.Y + y + tall*0.28, W: 3, H: tall * 0.44}, s.Primary, 1.5)
			})
		}
	})
}

// settingsGroups draws the items under their group's name, as one card each.
func settingsGroups(c *ui.Context, s theme.Scheme, prefix string, items []setting) {
	for from := 0; from < len(items); {
		to := from
		for to < len(items) && items[to].group == items[from].group {
			to++
		}
		ui.Column(c.Key(prefix + items[from].group)).Gap(8).Children(func() {
			// The welcome shows a few settings without a group's name over them.
			if items[from].group != "" {
				line(c, items[from].group, 12.5, 800, s.OnSurfaceVariant).PaddingX(4)
			}
			ui.Column(c).Radius(theme.RadiusLarge).Clip().Gap(2).Children(func() {
				for i := from; i < to; i++ {
					items[i].show(prefix + items[i].title + itoa(i))
				}
			})
		})
		from = to
	}
}

func (a *App) settingsPage(c *ui.Context, s theme.Scheme) {
	a.header(c, s, "Settings", nil)
	tabs := a.settingsTabs(c, s)
	chosen := 0
	for i, tab := range tabs {
		if tab.name == a.settingsTab {
			chosen = i
		}
	}
	ui.Row(c.Key("settings-body")).Grow(1).MinHeight(0).Gap(22).PaddingX(pagePad).AlignItems(ui.Stretch).Children(func() {
		a.settingsNav(c, s, tabs, chosen)
		ui.Scroll(c.Key("settings")).TrackScroll(a.scrollFor(pageSettings)).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
			shown := tabs[chosen].name
			if a.settingsQuery != "" {
				shown = "search"
			}
			change := ui.ElementTransition{Duration: 300 * time.Millisecond, Ease: arrive, ExitDuration: -1, Enter: &ui.Motion{Y: 16}}
			if a.still(c) {
				change.Duration = -1
			}
			ui.Column(c.Key(shown)).Gap(20).Padding(0, 4, a.clearance(), 4).MaxWidth(760).Transition(change).Children(func() {
				if a.settingsQuery == "" {
					tab := tabs[chosen]
					ui.Column(c).Gap(2).PaddingX(4).Children(func() {
						line(c, tab.name, 22, 800, s.OnSurface)
						line(c, tab.about, 13, 600, s.OnSurfaceVariant)
					})
					settingsGroups(c, s, "", tab.items)
					return
				}
				found := 0
				for _, tab := range tabs {
					var items []setting
					for _, item := range tab.items {
						if tab.matches(item, a.settingsQuery) {
							item.group = tab.name + " · " + item.group
							items = append(items, item)
						}
					}
					found += len(items)
					settingsGroups(c, s, "found-", items)
				}
				if found == 0 {
					text(c, "No setting matches “"+a.settingsQuery+"”.", 14, 600, s.OnSurfaceVariant).PaddingX(4)
				}
			})
		})
	})
}
