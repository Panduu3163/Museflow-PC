// Package artwork finds the cover of a track and keeps decoded pictures
// within a fixed memory budget. Work happens on background goroutines; the
// view asks, gets nil while it loads, and is told when to draw again.
package artwork

import (
	"container/list"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"math"
	"museflow/internal/backdrop"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"museflow/internal/fsutil"
	"museflow/internal/proc"
)

const (
	// Most of a web picture's wait is the network, so many are asked at once.
	workers    = 8
	queueLimit = 96
	sourceSide = 640
	// Pictures not on screen yet are downloaded a few at a time, so that
	// one that is wanted never waits for them.
	warmers   = 3
	warmLimit = 400
)

// Picture is a decoded cover and the colour that stands for it.
type Picture struct {
	Bitmap *ui.Bitmap
	Accent ui.Color
	// Tones are the cover's four colours and Soft a small blurred copy, for
	// the player's backgrounds.
	Tones [4]ui.Color
	Soft  *ui.Bitmap
	bytes int
}

type request struct {
	key, path string
	stamp     int64
	side      int
}

// Cache is safe for use from the view and from its workers.
type Cache struct {
	dir, ffmpeg string
	budget      int
	notify      func()

	mu      sync.Mutex
	wake    *sync.Cond
	ready   map[string]*list.Element // value: *entry
	recent  *list.List
	used    int
	missing map[string]time.Time // asked again after this
	pending map[string]bool
	queue   []request // newest last: what was asked last is wanted first
	loads   int
	closed  bool
	done    sync.WaitGroup
	// warm are web pictures to have on disk before they are asked for.
	warm    []string
	warming map[string]bool // being downloaded ahead now
}

type entry struct {
	key     string
	picture *Picture
}

// New starts a cache that writes extracted covers to dir and keeps at most
// budget bytes of decoded pixels. An empty ffmpeg leaves embedded covers out.
func New(dir, ffmpeg string, budget int, notify func()) *Cache {
	c := &Cache{
		dir: dir, ffmpeg: ffmpeg, budget: budget, notify: notify,
		ready: map[string]*list.Element{}, recent: list.New(),
		missing: map[string]time.Time{}, pending: map[string]bool{},
		warming: map[string]bool{},
	}
	c.wake = sync.NewCond(&c.mu)
	for range workers {
		c.done.Go(c.work)
	}
	return c
}

// Close stops the workers.
func (c *Cache) Close() {
	c.mu.Lock()
	c.closed = true
	c.queue = nil
	c.mu.Unlock()
	c.wake.Broadcast()
	c.done.Wait()
}

// Clear drops every decoded picture, as when the window is minimised.
func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ready = map[string]*list.Element{}
	c.recent.Init()
	c.used = 0
}

// Get returns the cover of the file at path scaled to a square of side
// pixels, or nil while it loads and when the file has none.
func (c *Cache) Get(path string, stamp int64, side int) *Picture {
	key := path + "|" + strconv.FormatInt(stamp, 10) + "|" + strconv.Itoa(side)
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.ready[key]; ok {
		c.recent.MoveToFront(el)
		return el.Value.(*entry).picture
	}
	if time.Now().Before(c.missing[key]) || c.pending[key] || c.closed {
		return nil
	}
	c.pending[key] = true
	c.queue = append(c.queue, request{key, path, stamp, side})
	if len(c.queue) > queueLimit {
		// Forget the oldest request; it will be asked again if still in view.
		delete(c.pending, c.queue[0].key)
		c.queue = c.queue[1:]
	}
	c.wake.Signal()
	return nil
}

// Warm downloads web pictures to disk ahead of their being shown, so that
// they appear at once. Nothing is decoded or kept in memory.
func (c *Cache) Warm(addresses ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	for _, address := range addresses {
		if pictureHost(address) {
			c.warm = append(c.warm, address)
		}
	}
	// What was asked last is nearest to being seen.
	if extra := len(c.warm) - warmLimit; extra > 0 {
		c.warm = c.warm[extra:]
	}
	c.wake.Broadcast()
}

// Ready is the cover if it is already in memory; nothing is loaded.
func (c *Cache) Ready(path string, stamp int64, side int) *Picture {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.ready[path+"|"+strconv.FormatInt(stamp, 10)+"|"+strconv.Itoa(side)]; ok {
		c.recent.MoveToFront(el)
		return el.Value.(*entry).picture
	}
	return nil
}

// Loads counts the pictures read so far.
func (c *Cache) Loads() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loads
}

// Failed says whether a picture could not be had when it was last asked for.
func (c *Cache) Failed(path string, stamp int64, side int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.missing[path+"|"+strconv.FormatInt(stamp, 10)+"|"+strconv.Itoa(side)]
	return ok
}

// File is the cover as a file already on disk, or empty while there is none.
func (c *Cache) File(path string, stamp int64) string {
	out := filepath.Join(c.dir, coverName(path, stamp)+".jpg")
	if info, err := os.Stat(out); err == nil && info.Size() > 0 {
		return out
	}
	if strings.HasPrefix(path, "https://") {
		return ""
	}
	return Beside(path)
}

// pictureHost limits web pictures to Google's picture servers, for covers, and
// GitHub's for the faces of those who made the app.
func pictureHost(address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	if u.Hostname() == "avatars.githubusercontent.com" {
		return true
	}
	for _, domain := range []string{".googleusercontent.com", ".ytimg.com", ".ggpht.com", ".gstatic.com"} {
		if strings.HasSuffix(u.Hostname(), domain) {
			return true
		}
	}
	return false
}

var web = &http.Client{Timeout: 15 * time.Second}

// download keeps a web cover in the cache folder.
func (c *Cache) download(address, out string) string {
	if !pictureHost(address) {
		return ""
	}
	resp, err := web.Get(address)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20+1))
	if err != nil || resp.StatusCode != http.StatusOK || len(data) > 4<<20 {
		return ""
	}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return ""
	}
	// Another worker may have fetched it meanwhile. Replacing a file that is
	// being read fails on Windows, and so does the reading.
	if info, err := os.Stat(out); err == nil && info.Size() > 0 {
		return out
	}
	if err := fsutil.WriteFileAtomic(out, data); err != nil {
		return ""
	}
	return out
}

func coverName(path string, stamp int64) string {
	sum := sha1.Sum([]byte(path + "|" + strconv.FormatInt(stamp, 10)))
	return hex.EncodeToString(sum[:])
}

// Waiting reports whether pictures are still being loaded.
func (c *Cache) Waiting() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.pending) > 0
}

func (c *Cache) work() {
	for {
		c.mu.Lock()
		for len(c.queue) == 0 && (len(c.warm) == 0 || len(c.warming) >= warmers) && !c.closed {
			c.wake.Wait()
		}
		if c.closed {
			c.mu.Unlock()
			return
		}
		if len(c.queue) == 0 {
			address := c.warm[0]
			c.warm = c.warm[1:]
			// Asked for twice, it is fetched once.
			if c.warming[address] {
				c.mu.Unlock()
				continue
			}
			c.warming[address] = true
			c.mu.Unlock()
			out := filepath.Join(c.dir, coverName(address, 0)+".jpg")
			if _, err := os.Stat(out); err != nil {
				c.download(address, out)
			}
			c.mu.Lock()
			delete(c.warming, address)
			c.mu.Unlock()
			continue
		}
		job := c.queue[len(c.queue)-1]
		c.queue = c.queue[:len(c.queue)-1]
		c.mu.Unlock()

		picture := c.safely(job)

		c.mu.Lock()
		delete(c.pending, job.key)
		if picture == nil {
			// A web picture may only be out of reach for now.
			wait := 24 * 365 * time.Hour
			if strings.HasPrefix(job.path, "https://") {
				wait = time.Minute
			}
			c.missing[job.key] = time.Now().Add(wait)
		} else {
			c.loads++
			c.ready[job.key] = c.recent.PushFront(&entry{job.key, picture})
			c.used += picture.bytes
			for c.used > c.budget && c.recent.Len() > 1 {
				old := c.recent.Remove(c.recent.Back()).(*entry)
				delete(c.ready, old.key)
				c.used -= old.picture.bytes
			}
		}
		c.mu.Unlock()
		if c.notify != nil {
			c.notify()
		}
	}
}

// safely loads a picture; one that breaks the decoder is left out rather than
// ending the app.
func (c *Cache) safely(job request) (picture *Picture) {
	defer func() {
		if p := recover(); p != nil {
			log.Printf("reading a cover failed: %v", p)
			picture = nil
		}
	}()
	return c.load(job)
}

func (c *Cache) load(job request) *Picture {
	source := c.source(job.path, job.stamp)
	if source == "" {
		return nil
	}
	f, err := os.Open(source)
	if err != nil {
		return nil
	}
	defer f.Close()
	config, _, err := image.DecodeConfig(f)
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width*config.Height > 40_000_000 {
		return nil
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	square := Square(img, job.side)
	soft := backdrop.Blur(square, 48, 1.25, 1)
	picture := &Picture{Bitmap: ui.NewBitmap(square), Accent: Accent(square), Soft: ui.NewBitmap(soft),
		bytes: len(square.Pix) + len(soft.Pix)}
	for i, c := range backdrop.Tones(square) {
		picture.Tones[i] = ui.RGB(c.R, c.G, c.B)
	}
	return picture
}

// source is the file holding the cover: one extracted from the audio file
// into the cache, or a picture beside it.
func (c *Cache) source(path string, stamp int64) string {
	name := coverName(path, stamp)
	out := filepath.Join(c.dir, name+".jpg")
	if info, err := os.Stat(out); err == nil && info.Size() > 0 {
		return out
	}
	if strings.HasPrefix(path, "https://") {
		return c.download(path, out)
	}
	none := filepath.Join(c.dir, name+".none")
	if _, err := os.Stat(none); err != nil && c.ffmpeg != "" {
		if err := os.MkdirAll(c.dir, 0o700); err != nil {
			return ""
		}
		tmp := out + ".part.jpg"
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		scale := "scale='min(" + strconv.Itoa(sourceSide) + ",iw)':-2"
		args := append([]string{"-v", "error", "-nostdin", "-y"}, proc.Allow(path)...)
		err := proc.Command(ctx, c.ffmpeg, append(args, "-i", path,
			"-an", "-map", "0:v:0", "-frames:v", "1", "-vf", scale, "-q:v", "3", tmp)...).Run()
		if info, statErr := os.Stat(tmp); err == nil && statErr == nil && info.Size() > 0 {
			if os.Rename(tmp, out) == nil {
				return out
			}
		}
		_ = os.Remove(tmp)
		_ = os.WriteFile(none, nil, 0o600)
	}
	return Beside(path)
}

// Beside finds a cover picture in the folder of an audio file.
func Beside(path string) string {
	dir := filepath.Dir(path)
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	for _, name := range []string{base, "cover", "folder", "front", "album"} {
		for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp"} {
			candidate := filepath.Join(dir, name+ext)
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Size() < 20<<20 {
				return candidate
			}
		}
	}
	return ""
}

// Square crops img to its middle and scales it to side pixels.
func Square(img image.Image, side int) *image.RGBA {
	b := img.Bounds()
	crop := min(b.Dx(), b.Dy())
	x, y := b.Min.X+(b.Dx()-crop)/2, b.Min.Y+(b.Dy()-crop)/2
	out := min(side, crop)
	dst := image.NewRGBA(image.Rect(0, 0, out, out))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, image.Rect(x, y, x+crop, y+crop), draw.Src, nil)
	return dst
}

// Accent is the colour that stands for a picture: the average of its pixels,
// weighted toward the saturated ones.
func Accent(img *image.RGBA) ui.Color {
	var r, g, b, total float64
	bounds := img.Bounds()
	step := max(1, bounds.Dx()/32)
	for y := bounds.Min.Y; y < bounds.Max.Y; y += step {
		for x := bounds.Min.X; x < bounds.Max.X; x += step {
			c := img.At(x, y).(color.RGBA)
			high := math.Max(float64(c.R), math.Max(float64(c.G), float64(c.B)))
			low := math.Min(float64(c.R), math.Min(float64(c.G), float64(c.B)))
			weight := 0.05 + (high-low)/255
			r += float64(c.R) * weight
			g += float64(c.G) * weight
			b += float64(c.B) * weight
			total += weight
		}
	}
	if total == 0 {
		return ui.RGB(124, 92, 255)
	}
	return ui.RGB(uint8(r/total), uint8(g/total), uint8(b/total))
}
