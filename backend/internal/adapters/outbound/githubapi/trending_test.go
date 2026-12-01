package githubapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOfficialTrendingPreservesOrderAndCapsAtFifteen(t *testing.T) {
	var body strings.Builder
	body.WriteString(`<html><body><h2><a href="/wrong/repo">Outside a row</a></h2>`)
	for i := range 20 {
		fmt.Fprintf(&body, `<article class="Box-row"><template><h2>Unstar?</h2></template><h2><a href="/owner/repo%d">owner / repo%d</a></h2><p>Description claims 9,999 stars today.</p><span class="float-sm-right">%d stars today</span></article>`, i, i, i)
	}
	body.WriteString(`</body></html>`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/trending" || r.URL.Query().Get("since") != "daily" || r.Header.Get("Authorization") != "" {
			t.Error("must fetch the official web board without API credentials")
		}
		_, _ = w.Write([]byte(body.String()))
	}))
	defer server.Close()
	client, err := NewTrendingClient(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := client.GetTrending(context.Background(), "daily")
	if err != nil || len(entries) != 15 || entries[0].Repository != "owner/repo0" || entries[0].Growth != 0 || entries[14].Repository != "owner/repo14" || entries[14].Growth != 14 {
		t.Fatal("must keep website order, cap at fifteen and use the growth span", entries, err)
	}
}

func TestOfficialTrendingShortBoardAndChangedMarkup(t *testing.T) {
	for _, test := range []struct {
		name, body, period string
		valid              bool
	}{
		{"short board", `<article class="Box-row"><h2><a href="/owner/repo">Repo</a></h2><span class="float-sm-right">1,234 stars this week</span></article>`, "weekly", true},
		{"missing growth", `<article class="Box-row"><h2><a href="/owner/repo">Repo</a></h2></article>`, "daily", false},
		{"wrong period", `<article class="Box-row"><h2><a href="/owner/repo">Repo</a></h2><span class="float-sm-right">5 stars this month</span></article>`, "daily", false},
		{"error page", `<html>GitHub is unavailable</html>`, "daily", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			entries, err := parseTrending(strings.NewReader(test.body), test.period)
			if (err == nil) != test.valid {
				t.Fatal(entries, err)
			}
			if test.valid && (len(entries) != 1 || entries[0].Growth != 1234) {
				t.Fatal("must keep short real boards without padding", entries)
			}
		})
	}
}
