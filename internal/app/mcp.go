package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/library"
	"museflow/internal/mcp"
	"museflow/internal/theme"
	"museflow/internal/ytm"
)

// AI control lets an assistant on this PC search, queue and play, as Echo
// Music's does. It is off until turned on.

const mcpInstructions = "MuseFlow is the user's music player. Read now_playing or queue_list before changing what plays. " +
	"Songs are named by the id numbers that search and queue_list give; ids last until MuseFlow closes. " +
	"Queue places are counted from zero. Clear the queue only when the user asks."

func socketPath(dataDir string) string { return filepath.Join(dataDir, "mcp.sock") }

// Bridge is what --mcp runs: the assistant's side of the connection.
func bridge(dataDir string) {
	if err := mcp.Bridge(socketPath(dataDir), os.Stdin, os.Stdout); err != nil {
		log.Print(err)
	}
}

type control struct {
	// path is the socket's; empty where there is none.
	path     string
	server   *mcp.Server
	problem  string
	searched time.Time
}

// syncControl starts or stops listening to match the setting.
func (a *App) syncControl() {
	on := a.lib.Settings().Control
	switch {
	case !on:
		if a.control.server != nil {
			a.control.server.Close()
			a.control.server = nil
		}
		a.control.problem = ""
	case a.control.server == nil && a.control.path != "":
		server, err := mcp.Listen(a.control.path, mcpInstructions, mcpTools(), a.mcpCall)
		if err != nil {
			log.Printf("AI control: %v", err)
			a.control.problem = err.Error()
			return
		}
		a.control.server, a.control.problem = server, ""
	}
}

func mcpTools() []mcp.Tool {
	number := map[string]any{"type": "integer"}
	text := map[string]any{"type": "string"}
	enum := func(values ...string) map[string]any { return map[string]any{"type": "string", "enum": values} }
	span := func(low, high int) map[string]any {
		return map[string]any{"type": "number", "minimum": low, "maximum": high}
	}
	yes := map[string]any{"type": "boolean"}
	obj := mcp.Object
	tool := func(name, about string, input map[string]any) mcp.Tool {
		return mcp.Tool{Name: name, Description: about, Input: input}
	}
	return []mcp.Tool{
		tool("now_playing", "The song playing and the state of the player.", obj(nil)),
		tool("queue_list", "The queue in the order it plays, from offset (0), at most limit (30) songs.", obj(map[string]any{"offset": number, "limit": span(1, 100)})),
		tool("search", "Find songs in the library and on YouTube Music, or albums and playlists, which give a collection_id.", obj(map[string]any{"query": text, "kind": enum("songs", "albums", "playlists")}, "query")),
		tool("playback", "Play, pause, or move to the next or previous song.", obj(map[string]any{"action": enum("play", "pause", "next", "previous")}, "action")),
		tool("play_now", "Play one song by id, or replace the queue with an album or playlist by collection_id.", obj(map[string]any{"id": number, "collection_id": text})),
		tool("queue_add", "Add songs, right after this one (next) or after those already added (end).", obj(map[string]any{"ids": map[string]any{"type": "array", "items": number, "minItems": 1, "maxItems": 25}, "position": enum("next", "end")}, "ids", "position")),
		tool("queue_remove", "Take out the upcoming song at a queue place.", obj(map[string]any{"index": number}, "index")),
		tool("queue_clear", "Remove every upcoming song. Only when the user asked; pass confirm true.", obj(map[string]any{"confirm": yes}, "confirm")),
		tool("seek", "Go to a time in seconds in the song playing.", obj(map[string]any{"seconds": span(0, 86400)}, "seconds")),
		tool("set_volume", "Set the volume from 0 to 100.", obj(map[string]any{"volume": span(0, 100)}, "volume")),
		tool("set_shuffle", "Turn shuffle on or off.", obj(map[string]any{"enabled": yes}, "enabled")),
		tool("set_repeat", "Repeat nothing, the queue or this song.", obj(map[string]any{"mode": enum("off", "queue", "song")}, "mode")),
		tool("like", "Like the song with this id, or the one playing; liked false takes it back.", obj(map[string]any{"id": number, "liked": yes}, "liked")),
	}
}

type mcpArgs struct {
	Offset       int     `json:"offset"`
	Limit        int     `json:"limit"`
	Query        string  `json:"query"`
	Kind         string  `json:"kind"`
	Action       string  `json:"action"`
	ID           *int    `json:"id"`
	CollectionID string  `json:"collection_id"`
	IDs          []int   `json:"ids"`
	Position     string  `json:"position"`
	Index        int     `json:"index"`
	Confirm      bool    `json:"confirm"`
	Seconds      float64 `json:"seconds"`
	Volume       float64 `json:"volume"`
	Enabled      bool    `json:"enabled"`
	Mode         string  `json:"mode"`
	Liked        bool    `json:"liked"`
}

type mcpSong struct {
	ID        int    `json:"id,omitempty"`
	Title     string `json:"title"`
	Artist    string `json:"artist,omitempty"`
	Album     string `json:"album,omitempty"`
	Length    string `json:"length,omitempty"`
	Liked     bool   `json:"liked,omitempty"`
	Index     *int   `json:"index,omitempty"`
	CollectID string `json:"collection_id,omitempty"`
}

func asSong(t library.Track) mcpSong {
	out := mcpSong{ID: t.ID, Title: t.Title, Artist: t.Artist, Album: t.Album, Liked: t.Liked}
	if t.Seconds > 0 {
		out.Length = clock(t.Seconds)
	}
	return out
}

type mcpState struct {
	Song     *mcpSong `json:"song"`
	State    string   `json:"state"`
	Position float64  `json:"position_seconds"`
	Index    int      `json:"queue_index"`
	Total    int      `json:"queue_length"`
	Shuffle  bool     `json:"shuffle"`
	Repeat   string   `json:"repeat"`
	Volume   int      `json:"volume"`
}

var repeatNames = []string{"off", "queue", "song"}

func (a *App) mcpState() mcpState {
	out := mcpState{State: "stopped", Index: a.index, Total: len(a.queue), Shuffle: a.shuffle,
		Repeat: repeatNames[int(a.repeat)%3], Volume: int(a.volume*100 + 0.5)}
	if a.muted {
		out.Volume = 0
	}
	if t, ok := a.track(a.current); ok {
		song := asSong(t)
		out.Song, out.Position, out.State = &song, a.position(), "paused"
		switch {
		case a.loading != 0:
			out.State = "loading"
		case a.player.Playing():
			out.State = "playing"
		}
	}
	return out
}

// onApp runs fn where the app's state may be touched and waits for it.
func (a *App) onApp(ctx context.Context, fn func() (any, error)) (any, error) {
	type answer struct {
		value any
		err   error
	}
	done := make(chan answer, 1)
	a.onMain(func() {
		var out answer
		defer func() { done <- out }()
		defer guard("an assistant's request")
		if ctx.Err() != nil {
			out.err = errors.New("MuseFlow is closing")
			return
		}
		out.value, out.err = fn()
		a.syncMedia()
		a.redraw()
	})
	select {
	case out := <-done:
		return out.value, out.err
	case <-ctx.Done():
		return nil, errors.New("MuseFlow did not answer in time")
	}
}

func (a *App) mcpCall(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	var args mcpArgs
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, errors.New("the arguments could not be read")
		}
	}
	switch name {
	case "search":
		return a.mcpSearch(ctx, args)
	case "play_now":
		if args.CollectionID != "" {
			return a.mcpCollection(ctx, args.CollectionID)
		}
	}
	return a.onApp(ctx, func() (any, error) { return a.mcpDo(name, args) })
}

// mcpDo is every tool that needs nothing from the internet first.
func (a *App) mcpDo(name string, args mcpArgs) (any, error) {
	known := func(id int) error {
		if _, ok := a.track(id); !ok {
			return errors.New("there is no song with id " + strconv.Itoa(id) + "; search for it again")
		}
		return nil
	}
	switch name {
	case "now_playing":
	case "queue_list":
		limit := args.Limit
		if limit <= 0 || limit > 100 {
			limit = 30
		}
		from := max(0, min(args.Offset, len(a.queue)))
		songs := []mcpSong{}
		for i := from; i < min(len(a.queue), from+limit); i++ {
			if t, ok := a.track(a.queue[i]); ok {
				song, at := asSong(t), i
				song.Index = &at
				songs = append(songs, song)
			}
		}
		return map[string]any{"songs": songs, "current_index": a.index, "total": len(a.queue)}, nil
	case "playback":
		switch args.Action {
		case "play":
			if !a.player.Playing() && a.loading == 0 {
				a.toggle()
			}
		case "pause":
			if a.player.Playing() || a.loading != 0 {
				a.toggle()
			}
		case "next":
			a.next(false)
		case "previous":
			a.previous()
		default:
			return nil, errors.New("action is play, pause, next or previous")
		}
	case "play_now":
		if args.ID == nil {
			return nil, errors.New("give an id or a collection_id")
		}
		if err := known(*args.ID); err != nil {
			return nil, err
		}
		if len(a.queue) == 0 {
			a.playList([]int{*args.ID}, 0)
		} else {
			a.playNext(*args.ID)
			a.playIndex(a.index + 1)
		}
	case "queue_add":
		for _, id := range args.IDs {
			if err := known(id); err != nil {
				return nil, err
			}
		}
		ids := slices.Clone(args.IDs)
		if args.Position == "next" {
			// Each goes right after this song, so the last goes first.
			slices.Reverse(ids)
		}
		for _, id := range ids {
			if args.Position == "next" {
				a.playNext(id)
			} else {
				a.enqueue(id)
			}
		}
	case "queue_remove":
		if !a.upcoming(args.Index) {
			return nil, errors.New("only a song still to come can be removed")
		}
		a.removeQueued(args.Index)
	case "queue_clear":
		if !args.Confirm {
			return nil, errors.New("ask the user before clearing the queue, then pass confirm true")
		}
		a.clearUpcoming()
	case "seek":
		if a.current == 0 {
			return nil, errors.New("nothing is playing")
		}
		a.seekTo(args.Seconds)
	case "set_volume":
		a.setVolume(args.Volume / 100)
	case "set_shuffle":
		if a.shuffle != args.Enabled {
			a.toggleShuffle()
		}
	case "set_repeat":
		mode := slices.Index(repeatNames, args.Mode)
		if mode < 0 {
			return nil, errors.New("mode is off, queue or song")
		}
		for int(a.repeat) != mode {
			a.cycleRepeat()
		}
	case "like":
		id := a.current
		if args.ID != nil {
			id = *args.ID
		}
		if err := known(id); err != nil {
			return nil, err
		}
		if t, _ := a.track(id); t.Liked != args.Liked {
			a.like(id)
		}
	default:
		return nil, errors.New("unknown tool")
	}
	return a.mcpState(), nil
}

func (a *App) mcpSearch(ctx context.Context, args mcpArgs) (any, error) {
	query := strings.TrimSpace(args.Query)
	if query == "" || len(query) > 200 {
		return nil, errors.New("give a search of 1 to 200 characters")
	}
	filter := map[string]ytm.Filter{"": ytm.Songs, "songs": ytm.Songs, "albums": ytm.Albums, "playlists": ytm.Playlists}
	want, ok := filter[args.Kind]
	if !ok {
		return nil, errors.New("kind is songs, albums or playlists")
	}
	var online Catalogue
	found := []mcpSong{}
	if _, err := a.onApp(ctx, func() (any, error) {
		// Not so often that YouTube takes it for a program hammering it.
		if wait := 2*time.Second - time.Since(a.control.searched); wait > 0 {
			return nil, errors.New("searching again too soon; wait two seconds")
		}
		a.control.searched = time.Now()
		if a.web() {
			online = a.yt
		}
		if want != ytm.Songs {
			return nil, nil
		}
		words := strings.Fields(strings.ToLower(query))
		for _, t := range a.tracks {
			all := strings.ToLower(t.Title + " " + t.Artist + " " + t.Album)
			if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(all, w) }) {
				found = append(found, asSong(t))
				if len(found) == 10 {
					break
				}
			}
		}
		return nil, nil
	}); err != nil {
		return nil, err
	}
	if online == nil {
		return map[string]any{"library": found, "youtube_music": "turned off"}, nil
	}
	sections, err := online.Search(ctx, query, want)
	if err != nil {
		return nil, err
	}
	return a.onApp(ctx, func() (any, error) {
		web := []mcpSong{}
		for _, section := range sections {
			for _, item := range section.Items {
				if len(web) == 15 {
					break
				}
				switch {
				case item.Kind == ytm.Song:
					if t, ok := a.track(a.songID(item)); ok {
						web = append(web, asSong(t))
					}
				case item.BrowseID != "":
					web = append(web, mcpSong{Title: item.Title, Artist: item.Artist, CollectID: item.BrowseID})
				}
			}
		}
		return map[string]any{"library": found, "youtube_music": web}, nil
	})
}

func (a *App) mcpCollection(ctx context.Context, id string) (any, error) {
	var online Catalogue
	if _, err := a.onApp(ctx, func() (any, error) {
		if !a.web() {
			return nil, errors.New("online music is turned off")
		}
		online = a.yt
		return nil, nil
	}); err != nil {
		return nil, err
	}
	page, err := online.Open(ctx, id)
	if err != nil {
		return nil, err
	}
	return a.onApp(ctx, func() (any, error) {
		ids := a.songIDs(page.Songs())
		if len(ids) == 0 {
			return nil, errors.New("that has no songs")
		}
		a.playList(ids, 0)
		return a.mcpState(), nil
	})
}

// controlCard says how an assistant is told about MuseFlow.
func (a *App) controlCard(c *ui.Context, s theme.Scheme) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if a.control.problem != "" {
		text(c, "It could not start: "+a.control.problem, 12.5, 600, s.OnSurface).LineHeight(1.4)
	}
	config, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{"museflow": map[string]any{"command": exe, "args": []string{"--mcp"}}}}, "", "  ")
	for _, way := range []struct{ name, about, text string }{
		{"Claude Code", "Run this once in a terminal.", "claude mcp add museflow -- \"" + exe + "\" --mcp"},
		{"Other assistants", "Add this to their MCP settings.", string(config)},
	} {
		ui.Column(c.Key(way.name)).Gap(6).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					line(c, way.name, 13, 800, s.OnSurface)
					line(c, way.about, 12, 500, s.OnSurfaceVariant)
				})
				if button(c, "copy-"+way.name, "Copy", icons.ListPlus, s.SurfaceHighest, s.OnSurface).Label("Copy for " + way.name).Clicked() {
					c.WriteClipboard(way.text)
					a.say("Copied")
				}
			})
			text(c, way.text, 12, 500, s.OnSurfaceVariant).Padding(10, 12, 10, 12).Radius(theme.RadiusSmall).Background(s.SurfaceHighest)
		})
	}
}
