package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A release with no package for this system is not a newer version of it, and
// the web feed, which cannot tell, is not asked.
func TestAReleaseWithoutThisSystemsPackageIsPassedBy(t *testing.T) {
	var web *httptest.Server
	web = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			fmt.Fprint(w, `[{"tag_name":"pc-v0.3.0","assets":[{"name":"museflow-setup-0.3.0-amd64.exe"}]},`+
				`{"tag_name":"pc-v0.2.0","assets":[{"name":"museflow_0.2.0_amd64.deb"}]}]`)
		case "/feed":
			t.Error("the feed was asked")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(web.Close)
	source := Source{API: web.URL + "/api", Feed: web.URL + "/feed", Repo: web.URL}
	source.Asset = func(version string) string { return "museflow_" + version + "_amd64.deb" }
	found, err := source.Latest(context.Background(), web.Client())
	if err != nil || found.Version != "0.2.0" || found.URL != "" {
		t.Fatalf("%+v, %v", found, err)
	}
	source.API = source.Repo + "/gone"
	if _, err := source.Latest(context.Background(), web.Client()); err == nil || errors.Is(err, ErrNone) {
		t.Fatalf("err %v", err)
	}
}
