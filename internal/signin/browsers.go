package signin

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

// linuxCommands are what the browsers' Linux packages and snaps install, and
// flatpaks their Flatpak ids. Unsandboxed packages come first.
var (
	linuxCommands = []string{"google-chrome-stable", "google-chrome", "microsoft-edge-stable",
		"microsoft-edge", "msedge", "brave-browser", "brave", "chromium", "chromium-browser"}
	flatpaks = []string{"com.google.Chrome", "com.microsoft.Edge", "com.brave.Browser",
		"org.chromium.Chromium", "io.github.ungoogled_software.ungoogled_chromium"}
)

// findLinux looks for a Chromium-based browser on PATH, among snaps and among
// Flatpaks. look and exists stand for the file system.
func findLinux(home string, look func(string) (string, error), exists func(string) bool) (string, bool) {
	for _, name := range linuxCommands {
		if found, err := look(name); err == nil {
			return found, true
		}
	}
	// A session that was started without /snap/bin on PATH still has snaps.
	for _, name := range []string{"chromium", "brave"} {
		if found := filepath.Join("/snap/bin", name); exists(found) {
			return found, true
		}
	}
	exports := []string{"/var/lib/flatpak/exports/bin"}
	if home != "" {
		exports = append(exports, filepath.Join(home, ".local/share/flatpak/exports/bin"))
	}
	for _, id := range flatpaks {
		for _, dir := range exports {
			if found := filepath.Join(dir, id); exists(found) {
				return found, true
			}
		}
	}
	return "", false
}

// profileParent is where the throwaway profile goes. A Snap or Flatpak browser
// has a /tmp of its own, so its profile goes in a folder that both it and
// MuseFlow see.
func profileParent(browser, home string, exists func(string) bool) string {
	if home == "" {
		return os.TempDir()
	}
	slashed := filepath.ToSlash(browser)
	dir, name := path.Dir(slashed), path.Base(slashed)
	switch {
	case strings.HasSuffix(dir, "flatpak/exports/bin"):
		return filepath.Join(home, ".var/app", name, "cache")
	case dir == "/snap/bin":
		name, _, _ = strings.Cut(name, ".")
		return filepath.Join(home, "snap", name, "common")
	// Ubuntu's chromium-browser package is a script that starts the snap.
	case slashed == "/usr/bin/chromium-browser" && exists(filepath.Join("/snap/bin", "chromium")):
		return filepath.Join(home, "snap/chromium/common")
	}
	return os.TempDir()
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
