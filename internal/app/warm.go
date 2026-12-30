package app

import "museflow/internal/ytm"

// Pictures are fetched before they are scrolled to, or their song begins, so
// that they are there when looked at.

// warmPictures downloads the pictures of what has just been read.
func (a *App) warmPictures(value any) {
	if a.art == nil {
		return
	}
	var out []string
	add := func(items []ytm.Item) {
		for _, item := range items {
			switch {
			case item.Thumbnail != "":
				out = append(out, item.Thumbnail)
			case item.VideoID != "":
				out = append(out, still(item.VideoID))
			}
		}
	}
	switch v := value.(type) {
	case ytm.Page:
		out = append(out, v.Thumbnail)
		for _, section := range v.Sections {
			add(section.Items[:min(shelfLimit, len(section.Items))])
		}
	case []ytm.Section:
		for _, section := range v {
			add(section.Items[:min(shelfLimit, len(section.Items))])
		}
	case []ytm.Item:
		add(v[:min(60, len(v))])
	default:
		return
	}
	a.art.Warm(out...)
}

// warmAhead fetches the large covers of the songs that come next.
func (a *App) warmAhead() {
	if a.art == nil || !a.web() {
		return
	}
	var out []string
	for i := a.index + 1; i < len(a.queue) && i <= a.index+3; i++ {
		if t, ok := a.track(a.queue[i]); ok && t.Video != "" {
			path, _ := artOf(t)
			out = append(out, sharper(path, 640))
		}
	}
	a.art.Warm(out...)
}
