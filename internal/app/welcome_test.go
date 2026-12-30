package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/assets"
	"museflow/internal/selfupdate"
)

// picture saves what the tester shows when MUSEFLOW_SHOTS names a folder.
func picture(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	out := os.Getenv("MUSEFLOW_SHOTS")
	if out == "" {
		return
	}
	for range 30 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	f, err := os.Create(filepath.Join(out, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func has(t *testing.T, tt *ui.Tester, texts ...string) {
	t.Helper()
	for _, want := range texts {
		if !tt.HasText(want) {
			t.Fatalf("missing %q", want)
		}
	}
}

func TestTheWelcomeGoesThroughItsPages(t *testing.T) {
	a, _ := fixtureApp(t, "")
	var opened []string
	a.openURL = func(address string) error { opened = append(opened, address); return nil }
	a.upd.current = "0.1.0"
	a.openWelcome()
	tt := ui.NewTester(a.view, 1280, 820)
	has(t, tt, "Music without the noise.", "Set it up", "Skip")
	picture(t, tt, "welcome-1-hello")
	click(t, tt, "Set it up")
	has(t, tt, "Bring your music", "Restore a backup from your phone", "Add your music folder", "Import from Spotify or a playlist")
	picture(t, tt, "welcome-2-music")
	click(t, tt, "Next")
	has(t, tt, "Make it yours", "Accent colour")
	picture(t, tt, "welcome-3-look")
	click(t, tt, "Next")
	has(t, tt, "A few choices", "Check for updates by itself", "Keep playing in the tray", "Open when Windows starts")
	picture(t, tt, "welcome-4-choices")
	click(t, tt, "Next")
	has(t, tt, "Who makes MuseFlow", developerName, "Developer", "Star MuseFlow on GitHub")
	if tt.HasText(contributors[0].name) {
		t.Fatal("contributors are named under Settings, About only")
	}
	picture(t, tt, "welcome-5-maker")
	click(t, tt, "Star MuseFlow on GitHub")
	if len(opened) != 1 || opened[0] != repoURL {
		t.Fatalf("opened %v", opened)
	}
	click(t, tt, "Start listening")
	if a.intro.open || !a.lib.Settings().Welcomed {
		t.Fatal("the welcome is not finished")
	}
	has(t, tt, "Recommended for today")
}

func TestTheWelcomeCanBeSkipped(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.openWelcome()
	tt := ui.NewTester(a.view, 940, 600)
	picture(t, tt, "welcome-small")
	click(t, tt, "Skip")
	if a.intro.open || !a.lib.Settings().Welcomed {
		t.Fatal("skipping does not finish the welcome")
	}
}

func TestSettingsAboutNamesTheContributors(t *testing.T) {
	a, _ := fixtureApp(t, "")
	var opened []string
	a.openURL = func(address string) error { opened = append(opened, address); return nil }
	noPictures(t)
	a.showSettings("About")
	// The search brings the card into view.
	a.settingsQuery = "tester"
	tt := ui.NewTester(a.view, 1280, 820)
	has(t, tt, "Contributors", "Md Sakib Rahman", "Tester · MuseFlow for Linux")
	for range 200 {
		tt.Frame()
		if !a.art.Waiting() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	for range 14 {
		tt.Scroll(700, 500, 0, 120)
	}
	picture(t, tt, "settings-contributors")
	click(t, tt, "Md Sakib Rahman")
	if len(opened) != 1 || opened[0] != "https://github.com/Md-Sakib-Rahman" {
		t.Fatalf("opened %v", opened)
	}
}

// The welcome's logo fills once and then glows; it never starts over.
func TestTheWelcomesLogoFillsOnceThenGlows(t *testing.T) {
	up, glow := helloAt(0)
	if up > 0.01 || glow > 0.01 {
		t.Fatalf("at the start %v %v", up, glow)
	}
	up, glow = helloAt(helloWait + helloFill/2)
	if up < 0.3 || up > 0.95 || glow > 0.01 {
		t.Fatalf("half way %v %v", up, glow)
	}
	for _, later := range []time.Duration{helloWait + helloFill + helloGlow, time.Minute, time.Hour} {
		if up, glow = helloAt(later); up < 0.99 || glow < 0.99 {
			t.Fatalf("after %v: %v %v", later, up, glow)
		}
	}
	a, _ := fixtureApp(t, "")
	st := a.lib.Settings()
	st.Look.Still = false
	a.lib.SetSettings(st)
	a.openWelcome()
	tt := ui.NewTester(a.view, 1280, 820)
	if out := os.Getenv("MUSEFLOW_SHOTS"); out != "" {
		for _, at := range []time.Duration{900 * time.Millisecond, 3 * time.Second} {
			frames(tt, at)
			f, err := os.Create(filepath.Join(out, "hello-"+at.String()+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// noPictures keeps a test off the internet; with MUSEFLOW_SHOTS the real
// pictures are wanted.
func noPictures(t *testing.T) {
	if os.Getenv("MUSEFLOW_SHOTS") != "" {
		return
	}
	saved := contributors
	t.Cleanup(func() { contributors = saved })
	contributors = append([]contributor(nil), saved...)
	for i := range contributors {
		contributors[i].picture = ""
	}
}

// The welcome shows settings by their titles, so a renamed one is noticed.
func TestTheWelcomesSettingsExist(t *testing.T) {
	a, _ := fixtureApp(t, "")
	var found []setting
	tt := ui.NewTester(func(c *ui.Context) {
		s := a.applyTheme(c)
		found = pickSettings(a.settingsTabs(c, s), append(append([]string{}, welcomeLook...), welcomeChoices...))
	}, 800, 600)
	tt.Frame()
	if want := len(welcomeLook) + len(welcomeChoices); len(found) != want {
		var titles []string
		for _, item := range found {
			titles = append(titles, item.title)
		}
		t.Fatalf("found %d of %d: %v", len(found), want, titles)
	}
}

// updating gives the app a release of its own to find.
func updating(t *testing.T, a *App, version string) *[]string {
	t.Helper()
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" {
			w.Write([]byte("setup program"))
			return
		}
		json.NewEncoder(w).Encode([]map[string]any{{
			"tag_name": "pc-v" + version,
			"body":     "## Better\n- Plays **more** music",
			"assets": []map[string]any{{
				"name":                 "museflow-setup-" + version + "-amd64.exe",
				"browser_download_url": s.URL + "/releases/download/pc-v" + version + "/setup.exe",
				"size":                 13,
				// The checksum of "setup program".
				"digest": "sha256:" + checksum("setup program"),
			}},
		}})
	}))
	t.Cleanup(s.Close)
	var ran []string
	a.spawn = func(fn func()) { fn() }
	a.upd = updateState{current: "0.1.0", source: selfupdate.Source{API: s.URL + "/api", Repo: s.URL}, client: s.Client(),
		installed: true, folder: t.TempDir(), launch: func(setup string) error { ran = append(ran, setup); return nil }}
	return &ran
}

func TestAnUpdateIsOfferedAndInstalled(t *testing.T) {
	a, _ := fixtureApp(t, "")
	ran := updating(t, a, "0.2.0")
	a.checkUpdate(false)
	tt := ui.NewTester(a.view, 1280, 820)
	has(t, tt, "Update available", "Version 0.2.0", "Update now", "Later")
	picture(t, tt, "update-dialog")
	click(t, tt, "Update now")
	if len(*ran) != 1 || !strings.HasSuffix((*ran)[0], "museflow-setup-0.2.0-amd64.exe") {
		t.Fatalf("ran %v (%s)", *ran, a.upd.problem)
	}
}

func TestLaterPutsTheUpdateAwayUntilTheNextStart(t *testing.T) {
	a, _ := fixtureApp(t, "")
	updating(t, a, "0.2.0")
	a.checkUpdate(false)
	tt := ui.NewTester(a.view, 1280, 820)
	click(t, tt, "Later")
	a.upd.checked = time.Time{}
	a.checkUpdate(false)
	if a.upd.show {
		t.Fatal("the same version is offered again in the same run")
	}
	a.showSettings("About")
	tt.Frame()
	has(t, tt, "Version 0.2.0 is out.", "Check for updates")
	picture(t, tt, "settings-about")
}

func TestNoUpdateIsSaidSo(t *testing.T) {
	a, _ := fixtureApp(t, "")
	updating(t, a, "0.1.0")
	a.checkUpdate(true)
	if a.upd.show || a.upd.result != "You have the newest version." {
		t.Fatalf("show=%v result=%q problem=%q", a.upd.show, a.upd.result, a.upd.problem)
	}
}

func TestTurnedOffItDoesNotCheckByItself(t *testing.T) {
	a, _ := fixtureApp(t, "")
	updating(t, a, "0.2.0")
	st := a.lib.Settings()
	st.NoUpdateCheck = true
	a.lib.SetSettings(st)
	a.checkUpdate(false)
	if a.upd.found.Version != "" {
		t.Fatal("it checked by itself")
	}
	a.checkUpdate(true)
	if a.upd.found.Version != "0.2.0" {
		t.Fatal("asked, it did not check")
	}
}

// Every release must say what it changed.
func TestTheVersionHasItsNotes(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "mygo.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct{ Version string }
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(assets.Changelog, "## "+config.Version) {
		t.Fatalf("internal/assets/changelog.md has no section for %s", config.Version)
	}
	got := notesOf("## 2\n- new\n\n## 1\n- old\n", "1")
	if got != "- old" {
		t.Fatalf("got %q", got)
	}
}

func checksum(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// A copy may keep its data in a folder it names beside itself.
func TestTheDataFolderNamedBesideTheProgram(t *testing.T) {
	folder := t.TempDir()
	if got := dataBeside(folder); got != "" {
		t.Fatalf("without the file: %q", got)
	}
	note := filepath.Join(folder, "portable-data-dir.txt")
	if err := os.WriteFile(note, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := dataBeside(folder); got != filepath.Join(folder, "data") {
		t.Fatalf("left empty: %q", got)
	}
	named := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.WriteFile(note, []byte("\ufeff"+named+"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := dataBeside(folder); got != named {
		t.Fatalf("named: %q", got)
	}
}
