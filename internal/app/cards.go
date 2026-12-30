package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/assets"
	"museflow/internal/theme"
)

// The phone app's category cards: each mood and genre has its own picture and
// the colour that picture was made to sit on, which blends in from the left
// under the name.

type cardArtwork struct {
	picture, tint string
}

var categoryCards = map[string]cardArtwork{
	"muse charts": {"charts", "#b45309"}, "fresh drops": {"fresh", "#4338ca"},
	"chill": {"chill", "#1e293b"}, "relax": {"chill", "#1e293b"}, "commute": {"commute", "#0e7490"},
	"energize": {"energize", "#c2410c"}, "feel good": {"feelgood", "#d97706"}, "focus": {"focus", "#4d7c0f"},
	"gaming": {"gaming", "#6d28d9"}, "party": {"party", "#047857"}, "romance": {"romance", "#be185d"},
	"sad": {"sad", "#334155"}, "sleep": {"sleep", "#1e1b4b"}, "workout": {"workout", "#b91c1c"},
	"african": {"african", "#9a3412"}, "arabic": {"arabic", "#92400e"}, "bengali": {"bengali", "#166534"},
	"bhojpuri": {"bhojpuri", "#a16207"}, "carnatic classical": {"carnatic", "#7c2d12"}, "classical": {"classical", "#713f12"},
	"country & americana": {"country", "#854d0e"}, "dance & electronic": {"dance", "#059669"}, "decades": {"decades", "#7c3aed"},
	"desi hip-hop": {"desihiphop", "#1d4ed8"}, "family": {"family", "#0369a1"}, "folk & acoustic": {"folk", "#3f6212"},
	"gujarati": {"gujarati", "#be123c"}, "haryanvi": {"haryanvi", "#4d7c0f"}, "hindi": {"hindi", "#1e40af"},
	"hindustani classical": {"hindustani", "#78350f"}, "hip-hop": {"hiphop", "#2563eb"}, "indian indie": {"indianindie", "#0f766e"},
	"indian pop": {"indianpop", "#c026d3"}, "indie & alternative": {"indie", "#0891b2"}, "j-pop": {"jpop", "#db2777"},
	"jazz": {"jazz", "#854d0e"}, "k-pop": {"kpop", "#7e22ce"}, "kannada": {"kannada", "#b45309"},
	"latin": {"latin", "#dc2626"}, "malayalam": {"malayalam", "#15803d"}, "marathi": {"marathi", "#c2410c"},
	"metal": {"metal", "#27272a"}, "pop": {"pop", "#be185d"}, "punjabi": {"punjabi", "#ca8a04"},
	"r&b & soul": {"rnb", "#5b21b6"}, "reggae & caribbean": {"reggae", "#15803d"}, "rock": {"rock", "#991b1b"},
	"tamil": {"tamil", "#9f1239"}, "telugu": {"telugu", "#6b21a8"}, "hits": {"hits", "#d97706"},
	"alternative": {"alternative", "#4d7c0f"}, "indie": {"indie", "#0891b2"},
}

// artworkFor finds the card of a name the service gave, by the whole name or
// by a word in it.
func artworkFor(title string) cardArtwork {
	lower := strings.ToLower(strings.TrimSpace(title))
	if found, ok := categoryCards[lower]; ok {
		return found
	}
	for _, guess := range []struct{ word, card string }{
		{"chart", "muse charts"}, {"trending", "muse charts"}, {"new", "fresh drops"}, {"happy", "feel good"},
		{"sleep", "sleep"}, {"work", "workout"}, {"love", "romance"}, {"study", "focus"}, {"dance", "dance & electronic"},
		{"hip", "hip-hop"}, {"rap", "hip-hop"}, {"rock", "rock"}, {"pop", "pop"}, {"bangla", "bengali"},
	} {
		if strings.Contains(lower, guess.word) {
			return categoryCards[guess.card]
		}
	}
	return categoryCards["hits"]
}

func (a *App) cardBitmap(name string) *ui.Bitmap {
	if a.fx.cards == nil {
		a.fx.cards = map[string]*ui.Bitmap{}
	}
	if b, ok := a.fx.cards[name]; ok {
		return b
	}
	var b *ui.Bitmap
	if data, err := assets.Cards.ReadFile("cards/" + name + ".webp"); err == nil {
		b, _ = ui.DecodeBitmap(data)
	}
	a.fx.cards[name] = b
	return b
}

// categoryCard is one of them, width by height; the picture comes nearer under
// the pointer.
func (a *App) categoryCard(c *ui.Context, key, title, note string, width, height float32) bool {
	art := artworkFor(title)
	tint := ui.Hex(art.tint)
	bitmap := a.cardBitmap(art.picture)
	card := ui.ButtonBase(c.Key(key)).Column().Size(width, height).Shrink(0).Radius(theme.RadiusLarge).Clip().
		Padding(14, 16, 14, 16).Justify(ui.End).AlignItems(ui.Start).Gap(2).Cursor(ui.CursorPointer).Label(title)
	near := float32(0)
	if card.Hovered() || card.FocusVisible() {
		near = 1
	}
	if !a.still(c) {
		near = card.AnimateTo("near", near, ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut})
	}
	pressed(card, 0.97)
	still := a.still(c)
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, tint, theme.RadiusLarge)
		p.Clip(r, theme.RadiusLarge, func() {
			if bitmap != nil {
				grow := 1 + 0.07*near
				w, h := r.W*grow, r.H*grow
				a.fadeIn(p, bitmap, ui.Rect{X: r.X - (w-r.W)/2, Y: r.Y - (h-r.H)/2, W: w, H: h}, !still)
			}
			p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: tint, At: 0}, {Color: tint.Alpha(0.85), At: 0.3}, {Color: tint.Alpha(0), At: 0.75},
			}}, 0)
		})
		if near > 0 {
			p.Stroke(r, white.Alpha(0.35*near), theme.RadiusLarge, 2)
		}
	})
	card.Children(func() {
		poster(c, title, max(19, min(30, height*0.22)), white).MaxWidth(width - 32)
		if note != "" {
			line(c, note, 12.5, 600, white.Alpha(0.88)).MaxWidth(width - 32)
		}
	})
	return card.Clicked()
}

// cardColumns is how many cards of about want fit across a page, and how wide
// each is then, so that a row fills it.
func cardColumns(c *ui.Context, want, gap float32) (int, float32) {
	width, _ := c.Size()
	inner := width - railWidth - 8 - 2*pagePad
	n := max(1, int((inner+gap)/(want+gap)))
	return n, (inner - gap*float32(n-1)) / float32(n)
}

// toolbar holds a page's small buttons together, one size and one spacing.
func toolbar(c *ui.Context, s theme.Scheme, key string, buttons func()) {
	ui.Row(c.Key(key)).Padding(4).Gap(2).AlignItems(ui.Center).Radius(theme.RadiusFull).Background(s.SurfaceHigh).
		Shrink(0).Children(buttons)
}
