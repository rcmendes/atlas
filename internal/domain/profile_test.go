package domain_test

import (
	"testing"

	"github.com/rcmendes/atlas/internal/domain"
)

func TestLooksLikeSecret(t *testing.T) {
	for s, want := range map[string]bool{
		"AKIAABCDEFGHIJKLMNOP":                     true,
		"postgres://app:s3cr3t@db.internal/orders": true,
		"api_key = abcd1234efgh":                   true,
		"-----BEGIN RSA PRIVATE KEY-----":          true,
		"reads DATABASE_URL and API_KEY env vars":  false,
		"issues access tokens":                     false,
	} {
		if got := domain.LooksLikeSecret(s); got != want {
			t.Errorf("%q: got %v", s, got)
		}
	}
}

func TestUnitProfileFromValidates(t *testing.T) {
	ok := domain.UnitProfile{Purpose: "p", Capabilities: []string{"c"}, OwningTeam: "t", Stack: []string{"Go"}}
	if p, err := domain.UnitProfileFrom(ok); err != nil || p.Concepts == nil || p.Components == nil {
		t.Fatal(p, err)
	}
	// An unknown owning team stays blank, never guessed (docs/design.md section 4).
	if _, err := domain.UnitProfileFrom(domain.UnitProfile{Purpose: "p", Capabilities: []string{"c"}, Stack: []string{"Go"}}); err != nil {
		t.Fatalf("blank owningTeam: %v", err)
	}
	for name, mutate := range map[string]func(*domain.UnitProfile){
		"purpose":    func(p *domain.UnitProfile) { p.Purpose = " " },
		"capability": func(p *domain.UnitProfile) { p.Capabilities = []string{""} },
		"stack":      func(p *domain.UnitProfile) { p.Stack = nil },
		"section":    func(p *domain.UnitProfile) { p.Components = map[domain.ComponentKey]string{"a/b/c": ""} },
	} {
		p := ok
		mutate(&p)
		if _, err := domain.UnitProfileFrom(p); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}
