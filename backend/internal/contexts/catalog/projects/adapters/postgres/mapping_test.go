package postgres

import (
	"testing"
	"time"

	"gitdaily/api/internal/adapters/outbound/github"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestLanguageWithoutGitHubLanguage(t *testing.T) {
	p := projectFromRow(projectCatalogRow{SyncedAt: timestamp(time.Now()), Language: pgtype.Text{}})
	if p.Language != "未指定语言" {
		t.Fatal("null upstream language should not retain guessed language")
	}
}

func TestLicenseLabel(t *testing.T) {
	for _, test := range []struct {
		name    string
		license *github.License
		want    string
	}{
		{"missing", nil, ""},
		{"empty", &github.License{}, ""},
		{"SPDX", &github.License{SPDXID: "MIT", Name: "MIT License"}, "MIT"},
		{"unrecognized", &github.License{SPDXID: "NOASSERTION", Name: "Custom License"}, "Custom License"},
		{"missing SPDX", &github.License{Name: "Custom License"}, "Custom License"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := licenseLabel(test.license)
			if test.want == "" {
				if got != nil {
					t.Fatal("missing license must remain null")
				}
				return
			}
			if got == nil || *got != test.want {
				t.Fatalf("want %s, got %v", test.want, got)
			}
		})
	}
}
