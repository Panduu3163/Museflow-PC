package ytm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestARefusedSearchSaysSo(t *testing.T) {
	status := http.StatusForbidden
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	defer server.Close()
	c := New()
	c.base = server.URL
	for _, code := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		status = code
		if _, err := c.Search(context.Background(), "a song", Songs); !errors.Is(err, ErrRefused) {
			t.Errorf("a search answered %d gave %v", code, err)
		}
	}
	// A page kept for accounts is a different matter.
	status = http.StatusForbidden
	if _, err := c.Open(context.Background(), "VLPLsomething"); err == nil || errors.Is(err, ErrRefused) {
		t.Errorf("a private page gave %v", err)
	}
}
