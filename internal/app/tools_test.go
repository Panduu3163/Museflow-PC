package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"museflow/internal/toolup"
)

func TestAnOldYtDlpIsPointedOut(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.tool.version = "2026.10.26"
	a.tool.latest = toolup.Release{Version: "2026.12.12"}
	a.newerTool()
	if a.message == "" || a.toolNote() != "Version 2026.10.26. A newer one, 2026.12.12, is out." {
		t.Fatal(a.message, a.toolNote())
	}
	a.tool.latest = toolup.Release{Version: "2026.10.26"}
	if a.toolNote() != "Version 2026.10.26, the newest." {
		t.Fatal(a.toolNote())
	}
	a.tool.latest = toolup.Release{}
	a.tool.version = time.Now().AddDate(0, -4, 0).Format("2006.01.02")
	if note := a.toolNote(); note != "Version "+a.tool.version+", over two months old. Check for a newer one." {
		t.Fatal(note)
	}
}

func TestACopyInTheDataFolderCanBeLookedAfter(t *testing.T) {
	root := t.TempDir()
	program, data := filepath.Join(root, "bin", "museflow"), filepath.Join(root, "data", "museflow")
	kept := filepath.Join(root, "data", "resolver", "yt-dlp")
	if err := os.MkdirAll(filepath.Dir(kept), 0o700); err != nil {
		t.Fatal(err)
	}
	if writableCopy(kept, program, data) != kept {
		t.Error("the copy in the data folder was passed over")
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(kept), ".write-*")); len(left) != 0 {
		t.Error("left behind", left)
	}
	if other := filepath.Join(root, "elsewhere", "yt-dlp"); writableCopy(other, program, data) != "" {
		t.Error("took charge of", other)
	}
}

func TestOnlyTheCopyBesideTheAppIsLookedAfter(t *testing.T) {
	root := t.TempDir()
	program := filepath.Join(root, "bin", "MuseFlow.exe")
	beside := filepath.Join(root, "bin", "resolver", "yt-dlp.exe")
	if ownCopy(beside, program) != beside {
		t.Error("its own copy was passed over")
	}
	for _, other := range []string{filepath.Join(root, "tools", "yt-dlp.exe"), "", `Z:\elsewhere\yt-dlp.exe`} {
		if ownCopy(other, program) != "" {
			t.Error("took charge of", other)
		}
	}
}

func TestTheAutostartEntryIsNotTakenForTheApp(t *testing.T) {
	const name = "GIO_LAUNCHED_DESKTOP_FILE"
	for entry, kept := range map[string]bool{
		"/home/a/.config/autostart/com.museflow.pc.desktop": false,
		"/usr/share/applications/museflow.desktop":          true,
	} {
		t.Setenv(name, entry)
		forgetLoginEntry()
		if (os.Getenv(name) != "") != kept {
			t.Error(entry, "kept:", os.Getenv(name))
		}
	}
}
