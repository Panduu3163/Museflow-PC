package theme

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTextStaysReadableInBothModes(t *testing.T) {
	for _, seed := range []ui.Color{Seed, ui.Hex("#d92d0e"), ui.Hex("#f59e0b"), ui.Hex("#2e8b3a"), ui.Hex("#808080")} {
		for _, dark := range []bool{true, false} {
			s := New(seed, dark)
			pairs := map[string]struct {
				fg, bg ui.Color
				least  float64
			}{
				"text":     {s.OnSurface, s.Surface, 7},
				"muted":    {s.OnSurfaceVariant, s.SurfaceHigh, 4.5},
				"primary":  {s.OnPrimary, s.Primary, 4.5},
				"selected": {s.OnPrimaryContainer, s.PrimaryContainer, 4.5},
				"accent":   {s.Primary, s.Surface, 4.5},
			}
			for name, pair := range pairs {
				if got := Contrast(pair.fg, pair.bg); got < pair.least {
					t.Errorf("seed %v dark=%v: %s contrast %.2f, want %.1f", seed, dark, name, got, pair.least)
				}
			}
		}
	}
}
