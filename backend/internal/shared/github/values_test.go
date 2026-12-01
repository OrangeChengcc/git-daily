package github

import "testing"

func TestRepositoryRefFormat(t *testing.T) {
	for _, test := range []struct {
		path string
		want bool
	}{
		{"owner/repo", true},
		{"Owner-1/repo_name.js", true},
		{"owner/repo/", false},
		{"owner//repo", false},
		{"owner", false},
		{"owner/repo?x=1", false},
		{"", false},
	} {
		if got := RepositoryRef(test.path).Valid(); got != test.want {
			t.Fatalf("RepositoryRef(%q).Valid() = %v, want %v", test.path, got, test.want)
		}
	}
}

func TestVisibilityFailClosed(t *testing.T) {
	for _, test := range []struct {
		visibility          Visibility
		public, revokes, ok bool
	}{
		{Public, true, false, true},
		{Private, false, true, true},
		{Internal, false, true, true},
		{Visibility(""), false, false, false},
		{Visibility("unknown"), false, false, false},
	} {
		if got := test.visibility.IsPublic(); got != test.public {
			t.Fatalf("%q IsPublic() = %v", test.visibility, got)
		}
		if got := test.visibility.RevokesPublicAccess(); got != test.revokes {
			t.Fatalf("%q RevokesPublicAccess() = %v", test.visibility, got)
		}
		if got := test.visibility.Valid(); got != test.ok {
			t.Fatalf("%q Valid() = %v", test.visibility, got)
		}
	}
}
