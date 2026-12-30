package artwork

import "testing"

func TestOnlyKnownServersGivePictures(t *testing.T) {
	for address, want := range map[string]bool{
		"https://lh3.googleusercontent.com/a":            true,
		"https://i.ytimg.com/vi/x/hqdefault.jpg":         true,
		"https://avatars.githubusercontent.com/u/1?s=1":  true,
		"https://raw.githubusercontent.com/a/b/c.png":    false,
		"https://avatars.githubusercontent.com.evil.io/": false,
		"http://avatars.githubusercontent.com/u/1":       false,
		"https://user@i.ytimg.com/vi/x/hqdefault.jpg":    false,
		"https://example.com/a.jpg":                      false,
	} {
		if got := pictureHost(address); got != want {
			t.Errorf("pictureHost(%q) = %v", address, got)
		}
	}
}
