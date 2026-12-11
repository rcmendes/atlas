package cli

import "testing"

func TestSameHomeMatchesEverySpellingOfOneMapHome(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"/maps/acme.git", "file:///maps/acme.git", true},
		{"/maps/acme.git", "file://localhost/maps/acme.git", true},
		{"file:///maps/acme.git", "file://localhost/maps/acme.git", true},
		{"git@github.com:acme/map.git", "https://github.com/acme/map", true},
		{"/maps/acme", "/maps/other", false},
		{"git@github.com:acme/map.git", "git@gitlab.com:acme/map.git", false},
	} {
		if got := sameHome(c.a, c.b); got != c.want {
			t.Errorf("sameHome(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
