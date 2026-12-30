package app

import (
	"crypto/sha1"
	"encoding/hex"
	"path/filepath"
	"strconv"

	"museflow/internal/library"
)

// lyricsKept is where a song's words are kept, without the extension.
func (a *App) lyricsKept(t library.Track) string {
	sum := sha1.Sum([]byte(t.Title + "\x00" + t.Artist + "\x00" + strconv.Itoa(int(t.Seconds))))
	return filepath.Join(filepath.Dir(a.libraryFile), "lyrics", hex.EncodeToString(sum[:]))
}
