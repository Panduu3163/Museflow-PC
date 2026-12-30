// Package songcache keeps copies of songs already played, so that they start
// at once and need no internet the next time. It holds up to a set number of
// bytes and gives up the copies least lately played.
package songcache

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// kinds are the files a song is kept as.
var kinds = []string{".webm", ".m4a", ".ogg", ".audio"}

// Cache is a folder of songs, one file each, named by the song's video.
type Cache struct {
	mu    sync.Mutex
	dir   string
	limit int64
}

// Open uses the folder dir, holding up to limit bytes. Nothing is made until a
// song is kept.
func Open(dir string, limit int64) *Cache {
	dir = filepath.Clean(dir)
	c := &Cache{dir: dir, limit: limit}
	// Pieces left by a copy that was cut short are no use.
	if parts, err := filepath.Glob(filepath.Join(dir, "*.part")); err == nil {
		for _, part := range parts {
			os.Remove(part)
		}
	}
	return c
}

// Dir is where the songs are.
func (c *Cache) Dir() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dir
}

// Limit is the most bytes held; zero or less means nothing is kept.
func (c *Cache) Limit() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.limit
}

// SetLimit changes it, giving up songs at once when there is now too much.
func (c *Cache) SetLimit(limit int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.limit = limit
	c.trimLocked("")
}

func (c *Cache) find(video string) string {
	if video == "" || strings.ContainsAny(video, `/\.`) {
		return ""
	}
	for _, kind := range kinds {
		path := filepath.Join(c.dir, video+kind)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return path
		}
	}
	return ""
}

// Get returns the copy of a song, and marks it as lately played.
func (c *Cache) Get(video string) (string, bool) {
	if c == nil {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.limit <= 0 {
		return "", false
	}
	path := c.find(video)
	if path == "" {
		return "", false
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	return path, true
}

// Find returns the copy of a song without counting it as played.
func (c *Cache) Find(video string) (string, bool) {
	if c == nil {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	path := c.find(video)
	return path, path != ""
}

// Has says whether a song is kept, without counting it as played.
func (c *Cache) Has(video string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.find(video) != ""
}

// Remove forgets a song whose copy proved no good.
func (c *Cache) Remove(video string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if path := c.find(video); path != "" {
		os.Remove(path)
	}
}

type file struct {
	path string
	size int64
	used time.Time
}

// files are the songs held, the least lately played first.
func (c *Cache) files() []file {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return nil
	}
	var out []file
	for _, e := range entries {
		// Only its own files are ever counted or removed: the folder may hold
		// other things.
		if e.IsDir() || !slices.Contains(kinds, filepath.Ext(e.Name())) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, file{filepath.Join(c.dir, e.Name()), info.Size(), info.ModTime()})
	}
	slices.SortFunc(out, func(a, b file) int { return a.used.Compare(b.used) })
	return out
}

// Trim gives up the oldest songs until what is held fits, sparing keep.
func (c *Cache) Trim(keep string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.trimLocked(keep)
}

func (c *Cache) trimLocked(keep string) {
	held := c.files()
	var total int64
	for _, f := range held {
		total += f.size
	}
	spared := c.find(keep)
	for _, f := range held {
		if total <= max(0, c.limit) {
			return
		}
		if f.path == spared {
			continue
		}
		// One being played is left; it goes another time.
		if os.Remove(f.path) == nil {
			total -= f.size
		}
	}
}

// Size is how many songs are held and their bytes.
func (c *Cache) Size() (songs int, bytes int64) {
	if c == nil {
		return 0, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, f := range c.files() {
		songs++
		bytes += f.size
	}
	return songs, bytes
}

// Clear gives up every song.
func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, f := range c.files() {
		os.Remove(f.path)
	}
}
