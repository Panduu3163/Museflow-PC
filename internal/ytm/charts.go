package ytm

import (
	"context"
	"slices"
	"strings"
)

// Country is a place YouTube Music keeps charts for.
type Country struct {
	Code, Name string
}

// Worldwide is the code of the charts of everywhere.
const Worldwide = "ZZ"

// Charts is what is popular in one country.
type Charts struct {
	Country   Country
	Countries []Country
	// Lists are the chart playlists; Artists are the most heard artists,
	// with their ranks.
	Lists   []Item
	Artists []Item
}

// ChartName is the short name of a chart for a tab: "Top 100 Music Videos
// India" reads as "Top 100", "Top 50 Rock Music Videos …" as "Rock".
func ChartName(title string) string {
	switch {
	case strings.HasPrefix(title, "Top 50 "):
		if genre, _, ok := strings.Cut(strings.TrimPrefix(title, "Top 50 "), " Music Videos"); ok {
			return genre
		}
	case strings.Contains(title, "Live Performances"):
		return "Live"
	case strings.HasPrefix(title, "Trending"):
		return "Trending"
	case strings.HasPrefix(title, "Daily"):
		return "Daily"
	case strings.HasPrefix(title, "Top 100"):
		return "Top 100"
	}
	return title
}

// Charts reads the charts of a country, or with an empty code, the ones the
// service picks.
func (c *Client) Charts(ctx context.Context, country string) (Charts, error) {
	payload := map[string]any{"browseId": "FEmusic_charts"}
	if country != "" {
		payload["formData"] = map[string]any{"selectedValues": []string{country}}
	}
	root, err := c.post(ctx, webMusic, "browse", nil, payload)
	if err != nil {
		return Charts{}, err
	}
	return parseCharts(root, country), nil
}

func parseCharts(root map[string]any, asked string) Charts {
	var out Charts
	// The names are on the menu's rows and the two-letter codes in the form
	// behind it.
	names := map[string]string{}
	walk(root, 0, func(key string, r map[string]any) bool {
		if key == "musicMultiSelectMenuItemRenderer" {
			names[str(r, "formItemEntityKey")] = text(r["title"])
			return true
		}
		return false
	})
	selected := ""
	walk(root, 0, func(key string, r map[string]any) bool {
		if key != "musicFormBooleanChoice" {
			return false
		}
		name, code := names[str(r, "id")], str(r, "opaqueToken")
		if name != "" && code != "" && !slices.ContainsFunc(out.Countries, func(c Country) bool { return c.Code == code }) {
			out.Countries = append(out.Countries, Country{code, name})
			if at(r, "selected") == true {
				selected = code
			}
		}
		return true
	})
	if asked != "" {
		selected = asked
	}
	out.Country = Country{Worldwide, "Global"}
	for _, country := range out.Countries {
		if country.Code == selected {
			out.Country = country
		}
	}
	for _, section := range sections(root) {
		for _, item := range section.Items {
			switch {
			case item.Kind == Playlist:
				out.Lists = append(out.Lists, item)
			case item.Kind == Artist && item.Rank > 0:
				out.Artists = append(out.Artists, item)
			}
		}
	}
	return out
}

// NewReleases are the new albums, singles and videos the service shows.
func (c *Client) NewReleases(ctx context.Context) ([]Section, error) {
	var out []Section
	var first error
	seen := map[string]bool{}
	for _, id := range []string{"FEmusic_explore", "FEmusic_new_releases"} {
		root, err := c.post(ctx, webMusic, "browse", nil, map[string]any{"browseId": id})
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		for _, section := range sections(root) {
			fresh := section.Items[:0]
			for _, item := range section.Items {
				if key := item.VideoID + item.BrowseID; !seen[key] && item.Kind != Artist {
					seen[key] = true
					fresh = append(fresh, item)
				}
			}
			title := strings.ToLower(section.Title)
			if len(fresh) > 0 && (strings.Contains(title, "new") || strings.Contains(title, "video")) {
				out = append(out, Section{Title: section.Title, Items: fresh})
			}
		}
	}
	if len(out) == 0 {
		return nil, first
	}
	return out, nil
}
