package app

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	sys "runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"museflow/internal/artwork"
	"museflow/internal/assets"
	"museflow/internal/discord"
	"museflow/internal/library"
	"museflow/internal/lyrics"
	"museflow/internal/player"
	"museflow/internal/proc"
	"museflow/internal/selfupdate"
	"museflow/internal/signin"
	"museflow/internal/toolup"
	"museflow/internal/ytm"
)

const (
	// Decoded covers make most of the heap; collect before it doubles.
	gcPercent     = 50
	artworkBudget = 128 << 20
)

// The development copy is built under a name of its own (tools\Build-Dev.ps1),
// so that it shares nothing with an installed MuseFlow: not the data folder,
// the saved keys, the lock that keeps one copy running, or the entry that
// starts it with Windows.
const devName = "MuseFlow Dev"

// appName is what this copy calls itself and its data folder.
var appName = "MuseFlow"

// Run opens the window and returns when the app quits.
func Run() {
	dataDir := flag.String("data-dir", "", "where the library is kept (default: the user data folder)")
	folder := flag.String("folder", "", "add this music folder at start")
	asBridge := flag.Bool("mcp", false, "connect an AI assistant to the running MuseFlow")
	flag.Parse()
	forgetLoginEntry()
	if mygo.App.Name() == devName {
		appName, signin.Service = devName, devName
	}

	// The assistant's side is a plain program on its input and output.
	if *asBridge {
		dir := *dataDir
		if dir == "" {
			dir = portableDir()
		}
		if dir == "" {
			base, err := os.UserConfigDir()
			if err != nil {
				log.Fatal(err)
			}
			dir = filepath.Join(base, appName)
		}
		bridge(dir)
		return
	}

	debug.SetGCPercent(gcPercent)
	// A copy with its data beside it keeps the window's place and MyGo's crash
	// log there too, so that nothing of it is in the user's profile.
	if dir := portableDir(); dir != "" && *dataDir == "" {
		mygo.App.SetPath(mygo.PathUserData, dir)
		mygo.App.SetPath(mygo.PathLogs, filepath.Join(dir, "logs"))
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.WhenReady(func() {
		dir := *dataDir
		// A portable copy keeps its data beside itself.
		if dir == "" {
			dir = portableDir()
		}
		if dir == "" {
			base, err := mygo.App.Path(mygo.PathAppData)
			if err != nil {
				log.Printf("finding the data folder: %v", err)
				base = os.TempDir()
			}
			dir = filepath.Join(base, appName)
		}
		closeLog := openLog(dir)

		lib, err := library.Open(filepath.Join(dir, "library.json"))
		ffmpeg, ffmpegErr := proc.Find("ffmpeg")
		ffprobe, ffprobeErr := proc.Find("ffprobe")

		var a *App
		art := artwork.New(filepath.Join(dir, "covers"), ffmpeg, artworkBudget, func() {
			if a != nil {
				a.redraw()
			}
		})
		a = newApp(lib, art, player.New(ffmpeg))
		a.ffprobe = ffprobe
		if ffmpegErr == nil {
			a.ffmpeg = ffmpeg
		}
		a.libraryFile = filepath.Join(dir, "library.json")
		// Only the user's own copy of the app reads where the program's folder
		// says to keep songs; one given its own data folder keeps them there.
		beside := ""
		if exe, err := os.Executable(); err == nil && *dataDir == "" {
			beside = filepath.Dir(exe)
		}
		a.openCache(songFolder(lib.Settings().SongFolder, beside, dir))
		// Copies fetched to play songs last only as long as the app.
		if err := os.RemoveAll(a.cacheDir()); err != nil {
			log.Print(err)
		}
		catalogue := ytm.New()
		catalogue.Ytdlp, catalogue.Runtime = downloader(dir)
		if lib.Settings().SystemTool {
			if found, err := exec.LookPath("yt-dlp"); err == nil {
				catalogue.Ytdlp = found
			}
		}
		if exe, err := os.Executable(); err == nil {
			a.tool.path = ownCopy(catalogue.Ytdlp, exe)
			if sys.GOOS != "windows" {
				a.tool.path = writableCopy(catalogue.Ytdlp, exe, filepath.Join(dir, "museflow"))
			}
		}
		a.tool.source, a.tool.client = toolup.YtDlp, &http.Client{Timeout: 10 * time.Minute}
		a.yt = catalogue
		catalogue.SetQuality(kbpsFor(lib.Settings().Quality))
		a.account.vault = signin.NewStore(filepath.Join(dir, "account.sealed"))
		a.account.window = func(ctx context.Context) (string, error) { return signin.Window(ctx, signin.Options{}) }
		scrobbles := signin.NewStore(filepath.Join(dir, "lastfm.sealed"))
		scrobbles.Name = "lastfm"
		a.openScrobbling(scrobbles, filepath.Join(dir, "lastfm-queue.json"))
		a.bulk.pause = bulkPause
		// Without a sound server, as on Linux with ALSA alone, there is nothing
		// to choose between.
		choosable := sys.GOOS == "windows"
		if !choosable {
			list, err := player.Outputs()
			choosable = err == nil && len(list) > 0
		}
		if choosable {
			a.outputs.list, a.outputs.use = player.Outputs, player.SetOutput
			player.SetOutput(lib.Settings().Output)
		}
		a.discord.open = func(id string) presence { return discord.New(id) }
		a.control.path = socketPath(dir)
		a.openURL = mygo.Shell.OpenExternal
		a.upd = updateState{current: mygo.App.Version(), source: selfupdate.MuseFlow, client: &http.Client{},
			folder: filepath.Join(dir, "updates"), launch: runSetup}
		if exe, err := os.Executable(); err == nil {
			a.upd.installed = installedBySetup(exe)
		}
		a.review.file = filepath.Join(dir, "review.json")
		a.yearly.file = filepath.Join(dir, "wrapped-account.json")
		a.noteInstall()
		// The first start begins with the welcome.
		if !lib.Settings().Welcomed {
			a.openWelcome()
		}
		a.openPath = mygo.Shell.OpenPath
		a.keepAwake = func(reason string) func() { return mygo.Power.KeepAwake(reason, true) }
		a.imports.copy = mygo.Clipboard.WriteText
		client := &http.Client{Timeout: 15 * time.Second}
		sources := lyrics.Public.Sources(client)
		sources = append(sources, youtubeWords(catalogue))
		a.words = func(ctx context.Context, title, artist, video string, seconds float64) (lyrics.Lyrics, error) {
			found, from, err := lyrics.Best(ctx, lyrics.Query{Title: title, Artist: artist, Video: video, Seconds: seconds}, sources)
			if from != "" {
				log.Printf("lyrics for %q from %s", title, from)
			}
			return found, err
		}
		slow := &http.Client{Timeout: time.Minute}
		a.translate = func(ctx context.Context, service lyrics.Translator, key string, lines []string, ask lyrics.Ask) ([]string, error) {
			return lyrics.Translate(ctx, slow, service, key, lines, ask)
		}
		a.keys = func(service string) vault {
			keep := signin.NewStore(filepath.Join(dir, "translate-"+service+".sealed"))
			keep.Name = "translate-" + service
			return keep
		}
		for _, problem := range []error{err, ffmpegErr, ffprobeErr} {
			if problem != nil {
				log.Print(problem)
				a.say(problem.Error())
			}
		}
		registerFonts()

		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:         appName,
			Width:         1280,
			Height:        820,
			MinWidth:      940,
			MinHeight:     600,
			StateKey:      "museflow",
			TitleBarStyle: mygo.TitleBarHidden,
			Content:       ui.View(a.view),
		})
		a.update = func(fn func()) {
			a.win.Update(func() {
				defer guard("an update")
				fn()
				if a.mini.win != nil {
					a.mini.win.Invalidate()
				}
				if a.tray.win != nil {
					a.tray.win.Invalidate()
				}
			})
		}
		// The window's own buttons can fall behind the app's drawing; put them
		// back when the window is shown or returned to, and once it has
		// settled after starting.
		again := func() {
			a.spawn(func() {
				a.update(func() {
					a.raiseWindowButtons()
					a.lyricsNow.line = -1
				})
			})
		}
		a.win.OnShow(again)
		a.win.OnFocus(again)
		a.win.OnRestore(again)
		a.win.OnLeaveFullScreen(again)
		for _, after := range []time.Duration{time.Second, 4 * time.Second} {
			time.AfterFunc(after, func() { a.update(a.raiseWindowButtons) })
		}

		// Pictures are re-made from disk when the window returns.
		// The memory goes back to the system then too: doing it on a clock
		// paused the app while it was in use.
		away := func() {
			a.art.Clear()
			a.run(debug.FreeOSMemory)
		}
		a.win.OnMinimize(away)
		a.win.OnHide(away)

		a.onMain = mygo.RunOnMain
		a.syncChrome()
		a.joinSystem()
		a.joinMini()
		a.joinPhone(filepath.Join(dir, "remote.key"))
		a.resumeSession()
		a.showSavedHome()
		a.syncControl()
		a.checkTool(false)
		a.clearUpdates()
		a.checkUpdate(false)
		if !a.account.signed {
			a.autoSync()
		}

		stop := make(chan struct{})
		go func() {
			ticker := time.NewTicker(250 * time.Millisecond)
			sync := time.NewTicker(2 * time.Minute)
			defer ticker.Stop()
			defer sync.Stop()
			var stalls stall
			for {
				select {
				case <-stop:
					return
				case <-ticker.C:
					posted := time.Now()
					mygo.RunOnMain(func() {
						stalls.watch(posted, func() {
							if a.tick() {
								a.redraw()
							}
							a.syncMedia()
							a.syncChrome()
						})
					})
				case <-sync.C:
					mygo.RunOnMain(a.autoSync)
					mygo.RunOnMain(func() { a.checkTool(false) })
					mygo.RunOnMain(func() { a.checkUpdate(false) })
				}
			}
		}()
		mygo.App.OnQuit(func() {
			close(stop)
			if a.phone.server != nil {
				a.phone.server.Close()
			}
			if a.control.server != nil {
				a.control.server.Close()
			}
			a.shutdown()
			art.Close()
			closeLog()
		})

		if *folder != "" {
			a.lib.AddFolder(*folder)
		}
		a.watching = true
		a.watchFolders()
		a.scanFolders(false)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// downloader finds yt-dlp and a JavaScript runtime for it, both optional: the
// audio of most songs is found without them. Elsewhere than Windows the
// program's folder is usually the system's, so a copy of yt-dlp in the data
// folder's resolver folder comes first: it is one the app can keep current.
func downloader(data string) (ytdlp, runtime string) {
	find := func(variable, name, folder string) string {
		if p := os.Getenv(variable); p != "" {
			return p
		}
		if exe, err := os.Executable(); err == nil {
			file := name
			if sys.GOOS == "windows" {
				file += ".exe"
			}
			beside := filepath.Join(filepath.Dir(exe), folder, file)
			if _, err := os.Stat(beside); err == nil {
				return beside
			}
		}
		p, err := exec.LookPath(name)
		if err != nil {
			return ""
		}
		return p
	}
	ytdlp = find("MUSEFLOW_YTDLP", "yt-dlp", "resolver")
	if own := filepath.Join(data, "resolver", "yt-dlp"); sys.GOOS != "windows" && os.Getenv("MUSEFLOW_YTDLP") == "" {
		if _, err := os.Stat(own); err == nil {
			ytdlp = own
		}
	}
	if deno := find("MUSEFLOW_DENO", "deno", "javascript"); deno != "" {
		runtime = "deno:" + deno
	} else if node, err := exec.LookPath("node"); err == nil {
		runtime = "node:" + node
	}
	return ytdlp, runtime
}

// installedBySetup says the setup program put the app at exe, so that a newer
// one can replace it.
func installedBySetup(exe string) bool {
	if sys.GOOS != "windows" {
		return false
	}
	_, err := os.Stat(filepath.Join(filepath.Dir(exe), "Uninstall.exe"))
	return err == nil
}

// runSetup runs a setup program over this copy, without its pages, and quits
// so that it can replace the files; it opens MuseFlow again when done.
func runSetup(setup string) error {
	cmd := exec.Command(setup, "/S", "/RELAUNCH")
	cmd.Dir = filepath.Dir(setup)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	go mygo.App.Quit()
	return nil
}

// portableDir is the data folder of a copy that has a portable-data-dir.txt
// beside it, or empty. The file may name the folder; left empty, it is "data"
// beside the program.
func portableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return dataBeside(filepath.Dir(exe))
}

func dataBeside(folder string) string {
	named, err := os.ReadFile(filepath.Join(folder, "portable-data-dir.txt"))
	if err != nil {
		return ""
	}
	if path := strings.TrimSpace(strings.TrimPrefix(string(named), "\ufeff")); filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(folder, "data")
}

// openLog writes the log to a file, keeping one earlier run.
func openLog(dir string) func() {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return func() {}
	}
	path := filepath.Join(dir, "museflow.log")
	_ = os.Rename(path, path+".1")
	f, err := os.Create(path)
	if err != nil {
		return func() {}
	}
	log.SetOutput(f)
	// A crash is written here too, since the window has no console.
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	return func() { _ = f.Close() }
}

func registerFonts() {
	if err := ui.RegisterFont(assets.PlusJakartaSans, fontUI); err != nil {
		log.Printf("loading the interface font: %v", err)
	}
	if err := ui.RegisterFont(assets.Anton, fontPoster); err != nil {
		log.Printf("loading the poster font: %v", err)
	}
}

// youtubeWords is YouTube Music's own lyrics, the last one preferred: it is
// seldom timed, but it is never another song's.
func youtubeWords(catalogue *ytm.Client) lyrics.Source {
	return lyrics.Source{Name: "YouTube Music", Exact: true, Get: func(ctx context.Context, q lyrics.Query) (lyrics.Lyrics, error) {
		if q.Video == "" {
			return lyrics.Lyrics{}, nil
		}
		timed, text, err := catalogue.Lyrics(ctx, q.Video)
		if len(timed) == 0 {
			return lyrics.Parse(text), err
		}
		out := lyrics.Lyrics{Synced: true}
		for _, line := range timed {
			out.Lines = append(out.Lines, lyrics.Line{At: line.At, Text: line.Text})
		}
		return out, nil
	}}
}
