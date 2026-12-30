package ytm

import (
	"encoding/json"
	"testing"
)

func TestAIMarkIsReadFromTheBadges(t *testing.T) {
	for _, c := range []struct {
		name, page    string
		marked, known bool
	}{
		{"marked", `{"a":{"videoPrimaryInfoRenderer":{"badges":[{"metadataBadgeRenderer":{"icon":{"iconType":"INFO"},"label":"AI"}}]}}}`, true, true},
		{"spoken", `{"videoPrimaryInfoRenderer":{"badges":[{"metadataBadgeRenderer":{"icon":{"iconType":"INFO"},"accessibilityData":{"label":"AI: altered content"}}}]}}`, true, true},
		{"another badge", `{"videoPrimaryInfoRenderer":{"badges":[{"metadataBadgeRenderer":{"label":"4K"}}]}}`, false, true},
		{"no badge", `{"videoPrimaryInfoRenderer":{}}`, false, true},
		{"no such part", `{"contents":{}}`, false, false},
	} {
		var root map[string]any
		if err := json.Unmarshal([]byte(c.page), &root); err != nil {
			t.Fatal(err)
		}
		if marked, known := aiMark(root); marked != c.marked || known != c.known {
			t.Errorf("%s: marked %v known %v", c.name, marked, known)
		}
	}
}
