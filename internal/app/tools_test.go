package app

import (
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
