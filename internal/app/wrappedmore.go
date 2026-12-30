package app

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"museflow/internal/icons"
	"museflow/internal/theme"
)

// The chapters about days, songs, albums and habits.

const chapterHold = 8 * time.Second

var (
	gold   = ui.Hex("#ffd479")
	violet = ui.Hex("#9d86ff")
	sea    = ui.Hex("#6fd8ff")
	// raceInks tell the five artists of the race apart.
	raceInks = []ui.Color{ui.Hex("#ffd479"), ui.Hex("#9d86ff"), ui.Hex("#6fd8ff"), ui.Hex("#ff8fb1"), ui.Hex("#7ee2a8")}
)

// turning says the chapters are turning by themselves. The question waits for
// its answer, and the last chapter stays.
func (a *App) turning() bool {
	r := &a.replay
	return r.auto && r.chapter < len(r.cards)-1 && (r.chapter != r.quizAt || r.guess != 0)
}

func (a *App) autoTurn(c *ui.Context) {
	if !a.turning() || a.replay.chapter != a.replay.shown {
		return
	}
	if time.Since(a.replay.autoSince) >= chapterHold {
		a.replayStep(1)
		return
	}
	c.After(60 * time.Millisecond)
}

// ----- drawing -----

// moment is the time the drawings move by, standing still if motion is off.
func moment(p *ui.Painter, still bool) float64 {
	if still {
		return 0
	}
	p.AnimationFrameRate(30)
	return seconds()
}

func disc(p *ui.Painter, x, y, radius float32, ink ui.Color) {
	p.Fill(ui.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}, ink, radius)
}

// halo is light round a point.
func halo(p *ui.Painter, x, y, radius float32, ink ui.Color, strength float32) {
	p.FillRadialGradient(ui.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius},
		ui.RadialGradient{Oklab: true, Center: ui.Point{X: 0.5, Y: 0.5}, Radius: radius, Stops: []ui.GradientStop{
			{Color: ink.Alpha(strength), At: 0}, {Color: ink.Alpha(strength * 0.3), At: 0.5}, {Color: ink.Alpha(0), At: 1}}}, 0)
}

func oval(p *ui.Painter, cx, cy, rx, ry, width float32, ink ui.Color) {
	var path ui.Path
	for k := range 73 {
		angle := float64(k) / 72 * 2 * math.Pi
		x, y := cx+rx*float32(math.Cos(angle)), cy+ry*float32(math.Sin(angle))
		if k == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	p.StrokePath(&path, width, ink)
}

// part is how far the i-th of n has come when the whole has come so far.
func part(risen float32, i, n int) float32 {
	return max(0, min(1, risen*1.8-float32(i)/float32(max(1, n))*0.8))
}

// ----- chapters -----

// chapterNonstop is the year's listening as days end to end.
func (a *App) chapterNonstop(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	overline(c, "PLAYED BACK TO BACK")
	width, height := c.Size()
	total := int(d.minutes + 0.5)
	days, hours := total/1440, total%1440/60
	span := func(n int, word string) string {
		if n == 1 {
			return "1 " + word
		}
		return itoa(n) + " " + word + "s"
	}
	words := span(hours, "hour")
	if days > 0 {
		words = span(days, "day") + " " + words
	}
	huge(c, words, min(92, width/13))
	text(c, "without a single pause, and without any sleep", 16, 600, white.Alpha(0.75))
	ui.Box(c).Height(16)
	unit, name := 1440, "day"
	if total/unit > 30 {
		unit, name = 7*1440, "week"
	}
	n := (total + unit - 1) / unit
	columns := min(n, 10)
	rows := (n + columns - 1) / columns
	cell := max(34, min(72, min((width-240)/float32(columns), (height-390)/float32(max(1, rows)))))
	risen := a.replay.risen
	ui.Box(c.Key("discs")).Size(cell*float32(columns), cell*float32(rows)).Shrink(0).Label(span(n, name)).Draw(func(p *ui.Painter, r ui.Rect) {
		for i := range n {
			x := r.X + cell*(float32(i%columns)+0.5)
			y := r.Y + cell*(float32(i/columns)+0.5)
			radius := cell * 0.36
			disc(p, x, y, radius, white.Alpha(0.09))
			share := min(1, float32(total-i*unit)/float32(unit)) * part(risen, i, n)
			if share <= 0.001 {
				continue
			}
			halo(p, x, y, radius*1.9, violet, 0.22*share)
			var path ui.Path
			path.MoveTo(x, y)
			for k := range 37 {
				angle := -math.Pi/2 + float64(share)*2*math.Pi*float64(k)/36
				path.LineTo(x+radius*float32(math.Cos(angle)), y+radius*float32(math.Sin(angle)))
			}
			path.Close()
			p.FillPath(&path, violet)
		}
	})
	line(c, "Each circle is a "+name+" of music", 13, 700, white.Alpha(0.6))
}

// chapterCalendar is every day of the year as a star, bright as it was full.
func (a *App) chapterCalendar(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	overline(c, "EVERY DAY OF YOUR YEAR")
	huge(c, itoa(len(d.days))+" days", 74)
	text(c, "had music in them", 16, 600, white.Alpha(0.75))
	ui.Box(c).Height(18)
	width, _ := c.Size()
	const columns = 54
	cell := max(11, min(22, (width-220)/columns))
	start := time.Date(d.year, time.January, 1, 12, 0, 0, 0, d.first.Location())
	lead := (int(start.Weekday()) + 6) % 7
	count := time.Date(d.year, time.December, 31, 12, 0, 0, 0, start.Location()).YearDay()
	place := func(i int) (float32, float32) {
		return cell * (float32((i+lead)/7) + 0.5), cell * (float32((i+lead)%7) + 0.5)
	}
	risen := a.replay.risen
	calendar := ui.Box(c.Key("calendar")).Size(cell*columns, cell*7+20).Shrink(0).Label("Plays on each day of the year")
	pointed := ""
	if x, y, over := calendar.PointerPosition(); over && y < cell*7 {
		if i := int(x/cell)*7 + int(y/cell) - lead; i >= 0 && i < count {
			pointed = start.AddDate(0, 0, i).Format("2006-01-02")
			a.replay.day = pointed
		}
	}
	calendar.Draw(func(p *ui.Painter, r ui.Rect) {
		at := moment(p, a.lib.Settings().Look.Still)
		for i := range count {
			key := start.AddDate(0, 0, i).Format("2006-01-02")
			x, y := place(i)
			x, y = r.X+x, r.Y+y
			grown := part(risen, (i+lead)/7, columns)
			n := d.days[key]
			if n == 0 {
				disc(p, x, y, cell*0.1*grown, white.Alpha(0.2))
			} else {
				t := float32(math.Sqrt(float64(n) / float64(max(1, d.inDay))))
				ink := violet.Mix(gold, t)
				if n == d.inDay {
					halo(p, x, y, cell*(1.6+0.25*float32(math.Sin(at*2.4))), gold, 0.5*grown)
				}
				disc(p, x, y, cell*(0.18+0.24*t)*grown, ink.Alpha(0.55+0.45*t))
			}
			if key == a.replay.day {
				p.Stroke(ui.Rect{X: x - cell/2, Y: y - cell/2, W: cell, H: cell}, white.Alpha(0.8), cell/2, 1.2)
			}
		}
		last := float32(-100)
		for month := time.January; month <= time.December; month++ {
			x, _ := place(time.Date(d.year, month, 1, 12, 0, 0, 0, start.Location()).YearDay() - 1)
			if x-last > 24 {
				p.Text(r.X+x-cell/2, r.Y+cell*7+5, monthNames[month-1][:3], 10.5, white.Alpha(0.55))
				last = x
			}
		}
	})
	caption := "Point at a star to see its day."
	if day, err := time.ParseInLocation("2006-01-02", a.replay.day, start.Location()); err == nil {
		caption = day.Format("Monday 2 January") + " · " + plays(d.days[a.replay.day])
		if d.days[a.replay.day] == 0 {
			caption = day.Format("Monday 2 January") + " · a quiet day"
		}
	}
	line(c, caption, 14, 700, white.Alpha(0.75))
}

// chapterBurst is the biggest day, going off like a star.
func (a *App) chapterBurst(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	key := d.day.Format("2006-01-02")
	ids := d.daySongs[key]
	if len(ids) == 0 {
		return
	}
	t, ok := a.track(ids[0])
	if !ok {
		return
	}
	overline(c, "YOUR BRIGHTEST DAY")
	_, height := c.Size()
	side := max(200, min(height-380, 360))
	risen := a.replay.risen
	still := a.still(c)
	ui.Box(c.Key("burst")).Size(side*1.6, side).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		at := moment(p, still)
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		halo(p, cx, cy, r.H*0.8, gold, 0.4*risen)
		for i := range 72 {
			angle := float64(i)/72*2*math.Pi + at*0.05
			inner := float64(r.H) * 0.29
			long := (0.25 + 0.75*spread(i, 9)) * (0.85 + 0.15*math.Sin(at*1.7+float64(i)))
			outer := inner + float64(r.H)*0.18*long*float64(risen)
			var path ui.Path
			path.MoveTo(cx+float32(inner*math.Cos(angle)), cy+float32(inner*math.Sin(angle)))
			path.LineTo(cx+float32(outer*math.Cos(angle)), cy+float32(outer*math.Sin(angle)))
			p.StrokePath(&path, 2, gold.Mix(violet, float32(spread(i, 10))).Alpha(0.75))
			disc(p, cx+float32((outer+8)*math.Cos(angle)), cy+float32((outer+8)*math.Sin(angle)), 1.6, white.Alpha(0.7*risen))
		}
		a.orbitPicture(p, t, cx, cy, r.H*0.54*(0.8+0.2*risen), gold)
	})
	huge(c, d.day.Format("2 January"), 58)
	text(c, plays(d.inDay)+" in one day, led by “"+t.Title+"”", 15, 600, white.Alpha(0.8)).TextAlign(ui.Center).MaxWidth(620).MaxLines(2)
	if button(c, "wrapped-play-day", "Play that day again", icons.PlayFill, white, night).Clicked() {
		a.playList(ids, 0)
	}
}

// chapterStreak is the longest run of days, a chain of lights.
func (a *App) chapterStreak(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	overline(c, "UNBROKEN")
	huge(c, itoa(d.streak), 170)
	text(c, "days in a row with music", 20, 800, white)
	ui.Box(c).Height(10)
	width, _ := c.Size()
	w := min(width-240, 900)
	n := min(d.streak, 45)
	risen := a.replay.risen
	still := a.still(c)
	ui.Box(c.Key("chain")).Size(w, 130).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		at := moment(p, still)
		point := func(i int) (float32, float32) {
			share := float32(i) / float32(max(1, n-1))
			return r.X + 14 + share*(r.W-28), r.Y + r.H/2 + 34*float32(math.Sin(float64(share)*3*math.Pi+at*0.8))
		}
		var path ui.Path
		for i := range n {
			x, y := point(i)
			if i == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
		p.StrokePath(path.Trim(0, min(1, risen)), 2, white.Alpha(0.3))
		for i := range n {
			x, y := point(i)
			grown := part(risen, i, n)
			ink := violet.Mix(sea, float32(i)/float32(max(1, n-1)))
			if i == n-1 {
				ink = gold
				halo(p, x, y, 34, gold, 0.6*grown)
			}
			halo(p, x, y, 16, ink, 0.45*grown)
			disc(p, x, y, 5*grown, ink)
		}
	})
	line(c, "From "+d.streakFrom.Format("2 January")+" to "+d.streakTo.Format("2 January"), 14, 700, white.Alpha(0.7))
}

// chapterFirst is the first song of the year, arriving as a comet.
func (a *App) chapterFirst(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	t, ok := a.track(d.firstID)
	if !ok {
		return
	}
	overline(c, "FIRST LIGHT")
	width, height := c.Size()
	side := max(170, min(height-400, 270))
	risen := a.replay.risen
	still := a.still(c)
	ui.Box(c.Key("comet")).Size(min(width-240, side*3), side*1.25).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		at := moment(p, still)
		// The head comes to rest right of the middle; the tail trails left.
		hx, hy := r.X+r.W*(0.2+0.45*ui.EaseOut(risen)), r.Y+r.H/2
		for i := range 140 {
			along := float32(spread(i, 21))
			x := hx - along*(hx-r.X)
			wide := r.H * 0.3 * (1 - along*0.6)
			y := hy + along*r.H*0.18 + float32(spread(i, 22)-0.5)*wide + float32(math.Sin(at*2+float64(i)))*2
			disc(p, x, y, 0.8+3*(1-along)*float32(spread(i, 23)), sea.Mix(violet, along).Alpha((1-along)*0.85*risen))
		}
		halo(p, hx, hy, r.H*0.75, sea, 0.35)
		a.orbitPicture(p, t, hx, hy, r.H*0.62, sea)
	})
	text(c, t.Title, 34, 800, white).TextAlign(ui.Center).MaxWidth(width - 260).MaxLines(2)
	line(c, t.Artist, 15, 700, white.Alpha(0.75)).MaxWidth(width - 260)
	line(c, "The first song on record this year · "+d.first.Format("Monday 2 January"), 13, 600, white.Alpha(0.6))
	if button(c, "wrapped-play-first", "Hear it again", icons.PlayFill, white, night).Clicked() {
		a.playFrom([]int{t.ID}, t.ID)
	}
}

// quizChoices are the top song and two others, in an order that does not give
// it away.
func (d *wrappedData) quizChoices() []int {
	ids := []int{d.top[0].id, d.top[1].id, d.top[2].id}
	at := 1 + d.plays%2
	ids[0], ids[at] = ids[at], ids[0]
	return ids
}

func (a *App) chapterQuiz(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	overline(c, "A QUICK GUESS")
	text(c, "Which one did you play the most?", 34, 800, white).TextAlign(ui.Center)
	ui.Box(c).Height(18)
	width, height := c.Size()
	side := max(110, min(min((width-340)/3, height-440), 210))
	answered := a.replay.guess != 0
	ui.Row(c).Gap(28).AlignItems(ui.Start).Children(func() {
		for _, id := range d.quizChoices() {
			t, ok := a.track(id)
			if !ok {
				continue
			}
			right := id == d.top[0].id
			choice := ui.ButtonBase(c.Key(id)).Column().Width(side+40).Padding(20, 16, 18, 16).Gap(10).AlignItems(ui.Center).
				Radius(theme.RadiusXXL).Label("Guess " + t.Title)
			fill := state(choice, white.Alpha(0.06), white)
			if answered && right {
				fill = gold.Alpha(0.22)
			}
			choice.Background(fill)
			if answered {
				if !right {
					choice.Opacity(0.45)
				}
			} else {
				choice.Cursor(ui.CursorPointer)
				pressed(choice, 0.96)
			}
			choice.Children(func() {
				a.cover(c, t, side, side, side/2, 320)
				line(c, t.Title, 15, 800, white).MaxWidth(side)
				line(c, t.Artist, 12.5, 600, white.Alpha(0.66)).MaxWidth(side)
				count := "?"
				if answered {
					for _, item := range d.top {
						if item.id == id {
							count = plays(item.plays)
						}
					}
				}
				line(c, count, 16, 800, white.Alpha(0.9))
			})
			if choice.Clicked() && !answered {
				a.replay.guess, a.replay.autoSince = id, time.Now()
				c.Invalidate()
			}
		}
	})
	ui.Box(c).Height(8)
	switch {
	case !answered:
		line(c, "Pick one to find out", 14, 700, white.Alpha(0.6))
	case a.replay.guess == d.top[0].id:
		line(c, "Spot on. You know yourself.", 18, 800, gold)
	default:
		line(c, "Not quite. It was the gold one.", 18, 800, white)
	}
}

// chapterTopSong gives the song of the year a record of its own.
func (a *App) chapterTopSong(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	t, ok := a.track(d.top[0].id)
	if !ok {
		return
	}
	width, height := c.Size()
	side := max(280, min(min(height-200, width*0.42), 520))
	still := a.still(c)
	risen := a.replay.risen
	ui.Row(c).Gap(56).AlignItems(ui.Center).Children(func() {
		record := ui.Box(c.Key("record")).Size(side, side).Shrink(0).Center().Label("Your top song on a record")
		record.Draw(func(p *ui.Painter, r ui.Rect) {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			radius := r.W / 2 * (0.9 + 0.1*risen)
			halo(p, cx, cy, radius*1.25, gold, 0.3)
			disc(p, cx, cy, radius, ui.Hex("#0b0b12"))
			for i := range 22 {
				ring := radius * (0.52 + 0.022*float32(i))
				oval(p, cx, cy, ring, ring, 0.8, white.Alpha(0.05+0.05*float32(spread(i, 31))))
			}
			// The shine lies still while the record turns under it.
			for _, from := range []float64{-2.5, 0.65} {
				for k := range 3 {
					ring := float64(radius) * (0.64 + 0.12*float64(k))
					var path ui.Path
					for s := range 16 {
						angle := from + 0.55*float64(s)/15
						x, y := cx+float32(ring*math.Cos(angle)), cy+float32(ring*math.Sin(angle))
						if s == 0 {
							path.MoveTo(x, y)
						} else {
							path.LineTo(x, y)
						}
					}
					p.StrokePath(&path, radius*0.035, white.Alpha(0.07))
				}
			}
			oval(p, cx, cy, radius, radius, 1.5, white.Alpha(0.25))
		})
		record.Children(func() {
			label := a.cover(c, t, side*0.46, side*0.46, side*0.23, 640)
			if !still {
				label.Rotate(float32(math.Mod(seconds()*36, 360)))
				c.After(33 * time.Millisecond)
			}
		})
		ui.Column(c).Width(min(420, width*0.34)).Gap(10).AlignItems(ui.Start).Children(func() {
			overline(c, "YOUR SONG OF THE YEAR")
			text(c, t.Title, 40, 800, white).LineHeight(1.12).MaxLines(3)
			line(c, t.Artist, 17, 700, white.Alpha(0.75)).MaxWidth(min(420, width*0.34))
			ui.Box(c).Height(6)
			if d.source != "" {
				line(c, "At the top of your year", 16, 700, white.Alpha(0.75))
			} else {
				huge(c, plays(d.top[0].plays), 46)
			}
			if minutes := int(d.topTime/60 + 0.5); minutes > 0 {
				spent := itoa(minutes) + " minutes"
				if minutes >= 120 {
					spent = itoa(minutes/60) + " hours " + itoa(minutes%60) + " minutes"
				}
				line(c, spent+" spent together", 14, 700, white.Alpha(0.72))
			}
			if !d.topSince.IsZero() {
				line(c, "First heard on "+d.topSince.Format("2 January"), 14, 600, white.Alpha(0.6))
			}
			ui.Box(c).Height(8)
			if button(c, "wrapped-play-song", "Play it", icons.PlayFill, white, night).Clicked() {
				a.playFrom([]int{t.ID}, t.ID)
			}
		})
	})
}

// chapterRepeat is the song that would not leave, ringing outwards.
func (a *App) chapterRepeat(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	t, ok := a.track(d.repeatID)
	if !ok {
		return
	}
	overline(c, "ON REPEAT")
	width, height := c.Size()
	side := max(230, min(height-370, 380))
	still := a.still(c)
	risen := a.replay.risen
	ui.Box(c.Key("echo")).Size(side*1.8, side).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		at := moment(p, still)
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		for i := range 6 {
			out := float32(math.Mod(at*0.22+float64(i)/6, 1))
			ring := r.H * (0.26 + 0.33*out)
			oval(p, cx, cy, ring, ring*0.82, 2.2, violet.Mix(ui.Hex("#ff8fb1"), out).Alpha((1-out)*0.7*risen))
		}
		a.orbitPicture(p, t, cx, cy, r.H*0.5*(1+0.02*float32(math.Sin(at*5))), violet)
	})
	huge(c, itoa(d.repeats)+" times", 72)
	text(c, "in one day, "+d.repeatDay.Format("2 January")+", you played “"+t.Title+"”", 16, 600, white.Alpha(0.8)).
		TextAlign(ui.Center).MaxWidth(min(640, width-260)).MaxLines(2)
	if button(c, "wrapped-play-repeat", "Once more", icons.PlayFill, white, night).Clicked() {
		a.playFrom([]int{t.ID}, t.ID)
	}
}

// chapterRace draws how the top artists overtook each other.
func (a *App) chapterRace(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	overline(c, "THE RACE")
	text(c, "How your top artists moved", 34, 800, white)
	ui.Box(c).Height(14)
	width, height := c.Size()
	const names = 230
	w := min(width-220, 1080)
	h := max(230, min(height-350, 420))
	months, places := d.race.months, d.race.places
	n := len(places)
	at := func(month, place int) (float32, float32) {
		return 24 + float32(month)/float32(max(1, len(months)-1))*(w-names-48), 26 + float32(place)/float32(max(1, n-1))*(h-78)
	}
	chart := ui.Box(c.Key("race")).Size(w, h).Shrink(0).Label("Places of your top artists by month")
	hover := -1
	if _, y, over := chart.PointerPosition(); over {
		for i := range n {
			if _, row := at(0, places[i][len(months)-1]); float32(math.Abs(float64(y-row))) < 20 {
				hover = i
			}
		}
	}
	risen := a.replay.risen
	chart.Draw(func(p *ui.Painter, r ui.Rect) {
		for i, month := range months {
			x, _ := at(i, 0)
			p.Fill(ui.Rect{X: r.X + x, Y: r.Y + 8, W: 1, H: h - 42}, white.Alpha(0.08), 0)
			p.Text(r.X+x-10, r.Y+h-24, monthNames[month][:3], 11.5, white.Alpha(0.6))
		}
		for i := range n {
			ink := raceInks[i%len(raceInks)]
			thick := float32(4)
			if hover >= 0 && hover != i {
				ink = ink.Alpha(0.22)
			} else if hover == i {
				thick = 7
			}
			var path ui.Path
			x, y := at(0, places[i][0])
			path.MoveTo(r.X+x, r.Y+y)
			for m := 1; m < len(months); m++ {
				x0, y0 := at(m-1, places[i][m-1])
				x1, y1 := at(m, places[i][m])
				path.CubeTo(r.X+(x0+x1)/2, r.Y+y0, r.X+(x0+x1)/2, r.Y+y1, r.X+x1, r.Y+y1)
			}
			p.StrokePath(path.Trim(0, min(1, risen*1.15)), thick, ink)
			for m := range months {
				if float32(m)/float32(max(1, len(months)-1)) <= risen {
					x, y := at(m, places[i][m])
					disc(p, r.X+x, r.Y+y, thick*1.25, ink)
				}
			}
		}
	})
	chart.Children(func() {
		for i := range n {
			artist := d.artists[i]
			_, y := at(0, places[i][len(months)-1])
			ui.Row(c.Key(artist.name)).Absolute().Left(w - names + 10).Top(y - 19).Width(names - 10).Gap(10).AlignItems(ui.Center).PassThrough().
				Children(func() {
					if t, ok := a.track(artist.songs[0]); ok {
						a.cover(c, t, 36, 36, 18, 96)
					}
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						line(c, artist.name, 13.5, 800, white)
						line(c, "No. "+itoa(places[i][len(months)-1]+1)+" · "+plays(artist.plays), 11.5, 700, raceInks[i%len(raceInks)])
					})
				})
		}
	})
	line(c, "Point at a name to follow its line.", 13, 700, white.Alpha(0.6))
}

// chapterAlbums puts the albums gone back to on a shelf.
func (a *App) chapterAlbums(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	overline(c, "ON THE SHELF")
	title := "Albums you kept opening"
	if d.source != "" {
		title = "Albums in your year"
	}
	text(c, title, 34, 800, white)
	ui.Box(c).Height(22)
	width, height := c.Size()
	n := len(d.albums)
	side := max(130, min(min((width-220-float32(n-1)*30)/float32(n), height-400), 240))
	ui.Row(c).Gap(30).AlignItems(ui.End).Children(func() {
		for i, album := range d.albums {
			t, ok := a.track(album.songs[0])
			if !ok {
				continue
			}
			big := side
			if i == 0 {
				big = side * 1.12
			}
			card := ui.Column(c.Key(i)).Width(big).Gap(8).AlignItems(ui.Start).Radius(theme.RadiusXL)
			if !a.still(c) {
				arriving := ui.Animation{Spring: ui.Snappy.Spring, Delay: time.Duration(i) * 130 * time.Millisecond}
				card.Transition(ui.ElementTransition{Animation: &arriving, Enter: &ui.Motion{Y: 60, Blur: 8}})
				if card.Hovered() {
					card.Translate(0, -8)
				}
			}
			card.Children(func() {
				huge(c, itoa(i+1), 44)
				cover := a.cover(c, t, big, big, theme.RadiusXL, 640)
				if i == 0 {
					cover.Shadow(0, 0, 50, 6, gold.Alpha(0.45))
				}
				ui.Row(c).Width(big).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Start).Children(func() {
						line(c, album.title, 15, 800, white).MaxWidth(big - 46)
						line(c, album.artist+" · "+d.tally(album.plays), 12.5, 600, white.Alpha(0.66)).MaxWidth(big - 46)
					})
					if iconButton(c, "play-album", "Play the album "+album.title, icons.PlayFill, 38, white, white.Alpha(0.14)).Clicked() {
						a.playList(album.songs, 0)
					}
				})
			})
		}
	})
}

// galaxy is where each artist sits: a spiral from the most played outwards.
func galaxy(w, h float32, n int, at float64) [][3]float32 {
	out := make([][3]float32, n)
	for i := range n {
		far := math.Sqrt((float64(i) + 0.5) / float64(n))
		if i == 0 {
			far = 0
		}
		angle := float64(i)*2.399963 + at*0.05*(1.25-far)
		out[i] = [3]float32{w/2 + float32(far*math.Cos(angle))*(w/2-24), h/2 + float32(far*math.Sin(angle))*(h/2-24), 0}
	}
	return out
}

// chapterGalaxy is every artist of the year at once.
func (a *App) chapterGalaxy(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	overline(c, "YOUR GALAXY")
	text(c, grouped(len(d.everyone))+" artists passed through", 34, 800, white)
	again := 0
	for _, artist := range d.everyone {
		if artist.plays > 2 {
			again++
		}
	}
	came := " of them you came back to three times or more"
	if d.source != "" {
		came = " of them with three songs or more"
	}
	line(c, grouped(again)+came, 15, 600, white.Alpha(0.72))
	width, height := c.Size()
	h := max(240, min(height-330, 470))
	w := min(width-220, h*2.1)
	shown := d.everyone[:min(420, len(d.everyone))]
	most := float64(max(1, shown[0].plays))
	still := a.still(c)
	risen := a.replay.risen
	size := func(i int) float32 { return 2 + 11*float32(math.Sqrt(float64(shown[i].plays)/most)) }
	sky := ui.Box(c.Key("galaxy")).Size(w, h).Shrink(0).Label("Every artist you played")
	now := 0.0
	if !still {
		now = seconds()
	}
	hover := -1
	if x, y, over := sky.PointerPosition(); over {
		places := galaxy(w, h, len(shown), now)
		for i := range places {
			places[i][2] = 2 * size(i)
		}
		hover = nearest(places, x, y)
	}
	if hover >= 0 {
		a.replay.world = shown[hover].name
	}
	sky.Draw(func(p *ui.Painter, r ui.Rect) {
		at := moment(p, still)
		halo(p, r.X+r.W/2, r.Y+r.H/2, r.H*0.6, violet, 0.3)
		for i, place := range galaxy(r.W, r.H, len(shown), at) {
			ink := white.Alpha(0.45)
			switch {
			case i < 8:
				ink = gold
				halo(p, r.X+place[0], r.Y+place[1], size(i)*2.6, gold, 0.4)
			case shown[i].plays > 2:
				ink = violet
			}
			radius := size(i) * part(risen, i, len(shown))
			disc(p, r.X+place[0], r.Y+place[1], radius, ink)
			if strings.EqualFold(shown[i].name, a.replay.world) {
				p.Stroke(ui.Rect{X: r.X + place[0] - radius - 4, Y: r.Y + place[1] - radius - 4, W: 2*radius + 8, H: 2*radius + 8}, white, radius+4, 1.4)
			}
		}
	})
	caption := "Every dot is an artist. Point at one to see who."
	for _, artist := range shown {
		if artist.name == a.replay.world {
			caption = artist.name + " · " + d.tally(artist.plays)
		}
	}
	line(c, caption, 14, 700, white.Alpha(0.8)).MaxWidth(width - 220)
}

var weekdayNames = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}

// chapterWeek sizes a world for each day of the week.
func (a *App) chapterWeek(c *ui.Context, _ theme.Scheme) {
	d := &a.replay.year
	best := 0
	for i, n := range d.weekdays {
		if n > d.weekdays[best] {
			best = i
		}
	}
	overline(c, "YOUR WEEK")
	huge(c, weekdayNames[best]+"s", 80)
	text(c, "were when your music played the most", 16, 600, white.Alpha(0.75))
	ui.Box(c).Height(20)
	width, _ := c.Size()
	w := min(width-220, 880)
	const h = 230
	risen := a.replay.risen
	still := a.still(c)
	most := float64(max(1, d.weekdays[best]))
	week := ui.Box(c.Key("week")).Size(w, h).Shrink(0).Label("Plays on each day of the week")
	week.Draw(func(p *ui.Painter, r ui.Rect) {
		at := moment(p, still)
		for i, n := range d.weekdays {
			x := r.X + r.W*(float32(i)+0.5)/7
			y := r.Y + 96 + 10*float32(math.Sin(at*0.9+float64(i)))
			radius := (10 + min(46, r.W/22)*float32(math.Sqrt(float64(n)/most))) * part(risen, i, 7)
			ink := violet.Mix(sea, float32(i)/6)
			if i == best {
				ink = gold
				oval(p, x, y, radius*1.7, radius*0.5, 1.5, gold.Alpha(0.7))
			}
			halo(p, x, y, radius*2.1, ink, 0.35)
			disc(p, x, y, radius, ink)
			// A shadowed side makes each a world.
			p.FillRadialGradient(ui.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}, ui.RadialGradient{Center: ui.Point{X: 0.32, Y: 0.3}, Radius: radius * 1.7,
				Stops: []ui.GradientStop{{Color: night.Alpha(0), At: 0.3}, {Color: night.Alpha(0.7), At: 1}}}, radius)
		}
	})
	week.Children(func() {
		for i, name := range weekdayNames {
			ui.Column(c.Key(name)).Absolute().Left(w * float32(i) / 7).Top(h - 52).Width(w / 7).AlignItems(ui.Center).Children(func() {
				line(c, name[:3], 13, 800, white)
				line(c, plays(d.weekdays[i]), 11.5, 600, white.Alpha(0.6))
			})
		}
	})
}
