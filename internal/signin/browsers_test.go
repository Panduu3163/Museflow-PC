package signin

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func only(paths ...string) func(string) bool {
	return func(path string) bool {
		for _, p := range paths {
			if filepath.ToSlash(path) == p {
				return true
			}
		}
		return false
	}
}

func TestLinuxBrowsersAreFound(t *testing.T) {
	none := func(string) (string, error) { return "", errors.New("not on PATH") }
	for _, name := range []string{"google-chrome-stable", "chromium-browser", "microsoft-edge", "brave-browser"} {
		look := func(asked string) (string, error) {
			if asked == name {
				return "/usr/bin/" + name, nil
			}
			return none(asked)
		}
		if got, ok := findLinux("/home/a", look, only()); !ok || got != "/usr/bin/"+name {
			t.Errorf("%s: got %q, %v", name, got, ok)
		}
	}
	for _, path := range []string{
		"/snap/bin/chromium",
		"/var/lib/flatpak/exports/bin/com.brave.Browser",
		"/home/a/.local/share/flatpak/exports/bin/com.google.Chrome",
	} {
		if got, ok := findLinux("/home/a", none, only(path)); !ok || filepath.ToSlash(got) != path {
			t.Errorf("got %q, %v, want %s", got, ok, path)
		}
	}
	if got, ok := findLinux("/home/a", none, only()); ok {
		t.Errorf("found %q with nothing installed", got)
	}
}

func TestSandboxedBrowsersGetAProfileTheyCanSee(t *testing.T) {
	for browser, want := range map[string]string{
		"/usr/bin/google-chrome-stable":                  os.TempDir(),
		"/usr/bin/chromium-browser":                      "/home/a/snap/chromium/common",
		"/snap/bin/chromium":                             "/home/a/snap/chromium/common",
		"/snap/bin/brave":                                "/home/a/snap/brave/common",
		"/var/lib/flatpak/exports/bin/com.brave.Browser": "/home/a/.var/app/com.brave.Browser/cache",
	} {
		got := profileParent(browser, "/home/a", only("/snap/bin/chromium"))
		if filepath.ToSlash(got) != filepath.ToSlash(want) {
			t.Errorf("%s: got %s, want %s", browser, got, want)
		}
	}
}
