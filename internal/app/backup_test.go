package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/library"
)

func TestTheLibraryIsBackedUpEveryDay(t *testing.T) {
	a, _ := fixtureApp(t, "")
	mine := t.TempDir()
	other := filepath.Join(mine, "keep me.json")
	if err := os.WriteFile(other, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.setBackupFolder(mine)
	a.work.Wait()
	day := time.Date(2026, time.May, 1, 9, 0, 0, 0, time.Local)
	for i := range 10 {
		a.backUpDaily(day.AddDate(0, 0, i))
		a.work.Wait()
	}
	a.backup.checked = time.Time{}
	for _, dir := range []string{a.backupDir(), mine} {
		got := dailies(dir)
		if len(got) != backupsKept {
			t.Fatalf("%s keeps %d copies", dir, len(got))
		}
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("a file that is not a backup was removed")
	}

	// A copy brings the library back.
	songs := len(a.lib.Tracks())
	latest := dailies(a.backupDir())[0]
	restored, err := library.Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := restored.Restore(latest); err != nil || len(restored.Tracks()) != songs {
		t.Fatalf("restored %d of %d: %v", len(restored.Tracks()), songs, err)
	}

	// Settings shows it, and switched off it writes no more.
	tt := ui.NewTester(a.view, 1280, 820)
	a.navigate(pageSettings)
	a.settingsQuery = "daily backup"
	tt.Frame()
	if !tt.HasText("Back up every day") || !tt.HasText("Restore the latest") {
		t.Fatal("settings does not show the backups", tt.Texts())
	}
	st := a.lib.Settings()
	st.NoAutoBackup = true
	a.lib.SetSettings(st)
	a.backup.checked = time.Time{}
	before := dailies(a.backupDir())[0]
	a.backUpDaily(day.AddDate(0, 1, 0))
	a.work.Wait()
	if dailies(a.backupDir())[0] != before {
		t.Fatal("switched off, it still wrote")
	}
}
