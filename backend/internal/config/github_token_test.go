package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGitHubTokenUsesEnvironmentOnly(t *testing.T) {
	t.Chdir(t.TempDir())
	legacyFile := filepath.Join(t.TempDir(), "legacy-token.md")
	if err := os.WriteFile(legacyFile, []byte("Token: ghp_legacy_test_token"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, token, file, want string
	}{
		{"environment-token", "  ghp_environment_test_token  ", legacyFile, "ghp_environment_test_token"},
		{"file-not-used-as-fallback", "", legacyFile, ""},
		{"missing-file-ignored", "", filepath.Join(t.TempDir(), "missing"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GITHUB_TOKEN", tc.token)
			t.Setenv("GITHUB_TOKEN_FILE", tc.file)
			cfg, err := Load()
			if err != nil {
				t.Fatal("configuration should not depend on a legacy credential file", err)
			}
			if cfg.GitHubToken != tc.want {
				t.Fatal("GitHub token must only come from GITHUB_TOKEN")
			}
		})
	}
}
