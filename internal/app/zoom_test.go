package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTheWholeAppIsDrawnLargerOrSmaller(t *testing.T) {
	a, _ := fixtureApp(t, "")
	tt := ui.NewTester(a.view, 1280, 820)
	at := func() float32 {
		r, ok := tt.Find("Settings")
		if !ok {
			t.Fatal("no rail")
		}
		return r.H
	}
	usual := at()
	tt.Key(ui.Cmd, ui.KeyEqual)
	tt.Key(ui.Cmd, ui.KeyEqual)
	tt.Frame()
	if a.zoomPercent() != 125 || at() <= usual {
		t.Fatal("not larger", a.zoomPercent(), at(), usual)
	}
	// It goes no further than the sizes offered.
	tt.Key(ui.Cmd, ui.KeyEqual)
	if a.zoomPercent() != 125 {
		t.Fatal(a.zoomPercent())
	}
	tt.Key(ui.Cmd, ui.Key0)
	tt.Key(ui.Cmd, ui.KeyMinus)
	tt.Frame()
	if a.zoomPercent() != 90 || at() >= usual {
		t.Fatal("not smaller", a.zoomPercent())
	}
}

func TestASmallWindowIsNotZoomedOutOfShape(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.setZoom(125)
	var zoom, width float32
	tt := ui.NewTester(func(c *ui.Context) {
		a.view(c)
		zoom = c.Zoom()
		width, _ = c.Size()
	}, 940, 600)
	tt.Frame()
	if zoom > 1.05 || width < narrowest {
		t.Fatal("too large for the window", zoom, width)
	}
}
