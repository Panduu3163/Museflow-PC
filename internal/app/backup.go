package app

import (
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/theme"
)

// Once a day the library is copied: beside it, and to a folder of the
// listener's own if one is chosen. A week of days is kept, so that a mistake
// noticed late can still be undone.

const backupsKept = 7

// dailyName is what the automatic copies are called; only files so named are
// ever removed.
var dailyName = regexp.MustCompile(`^museflow-daily-\d{4}-\d{2}-\d{2}\.json$`)

type backupState struct {
	// checked is when it was last asked whether a copy is due; working says
	// one is being written; failed that the last folder of the listener's own
	// could not be.
	checked time.Time
	working bool
	problem string
}

// backupDir is where MuseFlow keeps its own copies.
func (a *App) backupDir() string {
	if a.libraryFile == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.libraryFile), "backups")
}

// dailies are the automatic copies in a folder, the newest first.
func dailies(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && dailyName.MatchString(e.Name()) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	// Named by date, so by name is by age.
	slices.Sort(out)
	slices.Reverse(out)
	return out
}

// backUpDaily writes today's copy if there is none yet. It is asked often and
// looks now and then.
func (a *App) backUpDaily(now time.Time) {
	b := &a.backup
	own := a.backupDir()
	if own == "" || b.working || now.Sub(b.checked) < 10*time.Minute && now.Day() == b.checked.Day() {
		return
	}
	b.checked = now
	s := a.lib.Settings()
	// An empty library must not push good copies out.
	if s.NoAutoBackup || len(a.lib.Tracks()) == 0 {
		return
	}
	name := "museflow-daily-" + now.Format(time.DateOnly) + ".json"
	var into []string
	for _, dir := range []string{own, s.BackupDir} {
		if dir == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			into = append(into, dir)
		}
	}
	if len(into) == 0 {
		return
	}
	b.working = true
	a.spawn(func() {
		problem := ""
		for _, dir := range into {
			err := os.MkdirAll(dir, 0o700)
			if err == nil {
				err = a.lib.Export(filepath.Join(dir, name))
			}
			if err != nil {
				log.Printf("backing up to %s: %v", dir, err)
				problem = "Today's backup could not be written to " + dir
				continue
			}
			for _, old := range dailies(dir)[min(backupsKept, len(dailies(dir))):] {
				if err := os.Remove(old); err != nil {
					log.Printf("removing an old backup: %v", err)
				}
			}
		}
		a.update(func() {
			a.backup.working, a.backup.problem = false, problem
			if problem != "" {
				a.say(problem)
			}
		})
	})
}

func (a *App) chooseBackupFolder() {
	win := a.win
	a.run(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "Choose a folder for daily backups", Directory: true})
		if err != nil || len(paths) == 0 {
			return
		}
		a.update(func() { a.setBackupFolder(paths[0]) })
	})
}

func (a *App) setBackupFolder(dir string) {
	s := a.lib.Settings()
	s.BackupDir = dir
	a.lib.SetSettings(s)
	a.save()
	a.backup.checked = time.Time{}
	a.backUpDaily(time.Now())
}

// backupCard says where the daily copies are and brings one back.
func (a *App) backupCard(c *ui.Context, s theme.Scheme) {
	settings := a.lib.Settings()
	own := dailies(a.backupDir())
	latest := "No automatic backup yet."
	if len(own) > 0 {
		day := own[0][len(own[0])-len("2006-01-02.json") : len(own[0])-len(".json")]
		if when, err := time.Parse(time.DateOnly, day); err == nil {
			latest = "Latest: " + when.Format("2 January 2006") + ". The last " + itoa(backupsKept) + " days are kept."
		}
	}
	line(c, latest, 12.5, 600, s.OnSurfaceVariant)
	if settings.BackupDir != "" {
		line(c, "Also copied to "+settings.BackupDir, 12.5, 600, s.OnSurfaceVariant)
	}
	if a.backup.problem != "" {
		line(c, a.backup.problem, 12.5, 700, s.Primary)
	}
	ui.Row(c).Gap(8).Wrap().Children(func() {
		if len(own) > 0 && button(c, "backup-restore", "Restore the latest", icons.ArrowClockwise, s.SurfaceHighest, s.OnSurface).Clicked() {
			latest := own[0]
			a.ask("Replace your library?", "Likes, playlists, history and settings become those of the latest automatic backup. Your music files are not touched.",
				"Restore", "", false, func(string) { a.restoreBackup(latest) })
		}
		if button(c, "backup-folder", "Also copy to a folder…", icons.FolderPlus, s.SurfaceHighest, s.OnSurface).Clicked() {
			a.chooseBackupFolder()
		}
		if settings.BackupDir != "" && button(c, "backup-folder-off", "Stop copying there", nil, s.SurfaceHighest, s.OnSurface).Clicked() {
			a.setBackupFolder("")
		}
	})
}
