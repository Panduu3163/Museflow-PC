package app

import (
	"log"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	audio "museflow/internal/player"
	"museflow/internal/theme"
)

// Which speakers or headphones MuseFlow plays to. Only MuseFlow moves; the
// rest of the PC keeps using what Windows is set to.

const defaultOutput = "Windows default"

var headphonesIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 18v-6a8 8 0 0 1 16 0v6"/><path d="M4 15h3v6H5a1 1 0 0 1-1-1zM20 15h-3v6h2a1 1 0 0 0 1-1z"/></svg>`))

type outputs struct {
	// list and use are nil where the system chooses, and in tests that do not
	// set them.
	list func() ([]audio.Output, error)
	use  func(id string)

	seen   []audio.Output
	asked  time.Time
	asking bool
}

// outputsNow lists the outputs there are, asking again.
func (a *App) outputsNow() []audio.Output {
	o := &a.outputs
	if o.list == nil {
		return nil
	}
	found, err := o.list()
	if err != nil {
		log.Printf("listing the sound outputs: %v", err)
		return o.seen
	}
	o.seen, o.asked = found, time.Now()
	return found
}

// outputsLately is the last list, brought up to date in the background: it is
// asked for on every frame.
func (a *App) outputsLately() []audio.Output {
	o := &a.outputs
	if o.list != nil && !o.asking && time.Since(o.asked) > 3*time.Second {
		o.asking = true
		list := o.list
		a.spawn(func() {
			found, err := list()
			a.update(func() {
				a.outputs.asking, a.outputs.asked = false, time.Now()
				if err == nil {
					a.outputs.seen = found
				}
			})
		})
	}
	return o.seen
}

func (a *App) chooseOutput(id, name string) {
	s := a.lib.Settings()
	s.Output, s.OutputName = id, name
	a.lib.SetSettings(s)
	a.save()
	if a.outputs.use != nil {
		a.outputs.use(id)
	}
}

func hasOutput(list []audio.Output, id string) bool {
	return slices.ContainsFunc(list, func(o audio.Output) bool { return o.ID == id })
}

// outputName is what the player calls the output in use.
func (a *App) outputName(list []audio.Output) string {
	s := a.lib.Settings()
	switch {
	case s.Output == "":
		return defaultOutput
	case list != nil && !hasOutput(list, s.Output):
		return s.OutputName + " (off)"
	}
	return s.OutputName
}

// outputMenu lists where the music can go.
func (a *App) outputMenu(m *ui.Menu) {
	list := a.outputsNow()
	chosen := a.lib.Settings().Output
	if m.Item(defaultOutput).Radio(chosen == "").Chosen() {
		a.chooseOutput("", "")
	}
	m.Separator()
	for _, o := range list {
		if m.Item(o.Name).Radio(chosen == o.ID).Chosen() {
			a.chooseOutput(o.ID, o.Name)
		}
	}
	// The chosen one is remembered while it is away.
	if chosen != "" && !hasOutput(list, chosen) {
		m.Item(a.lib.Settings().OutputName + " (not connected)").Radio(true).Disabled(true)
	}
}

// outputButton is the full player's choice of output. It is lit while another
// than the default is chosen.
func (a *App) outputButton(c *ui.Context, s theme.Scheme) {
	if a.outputs.list == nil {
		return
	}
	ink := s.OnSurface.Alpha(0.8)
	if a.lib.Settings().Output != "" {
		ink = s.Primary
	}
	b := iconButton(c, "output", "Play on: "+a.outputName(a.outputsLately()), headphonesIcon, 38, ink, ui.Transparent)
	a.dropMenu(c, b, a.outputMenu)
}

// outputChips are the same choice in the settings.
func (a *App) outputChips(c *ui.Context, s theme.Scheme) {
	list := a.outputsLately()
	chosen := a.lib.Settings().Output
	ui.Row(c).Gap(8).Wrap().Children(func() {
		if smallChip(c, s, "output-default", defaultOutput, chosen == "") {
			a.chooseOutput("", "")
		}
		for _, o := range list {
			if smallChip(c, s, "output-"+o.ID, o.Name, chosen == o.ID) {
				a.chooseOutput(o.ID, o.Name)
			}
		}
	})
	if chosen != "" && list != nil && !hasOutput(list, chosen) {
		line(c, a.lib.Settings().OutputName+" is not connected; the default is used until it is.", 12.5, 600, s.OnSurfaceVariant)
	}
}
