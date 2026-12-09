package domain_test

import (
	"testing"

	"github.com/apoema/atlas/internal/domain"
)

func TestRepositoryNameOfRemote(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:acme/orders.git":      "acme/orders",
		"https://github.com/acme/orders":      "acme/orders",
		"https://gitlab.com/g/sub/orders.git": "g/sub/orders",
	} {
		got, err := domain.RepositoryNameOfRemote(in)
		if err != nil || string(got) != want {
			t.Errorf("%s: got %q %v", in, got, err)
		}
	}
	if _, err := domain.RepositoryNameOfRemote("nonsense"); err == nil {
		t.Error("want error")
	}
}

func TestUnitKey(t *testing.T) {
	if k, _ := domain.UnitKeyOf("acme/orders", "libs/x"); k != "acme/orders/libs/x" {
		t.Error(k)
	}
	if _, err := domain.UnitKeyFrom(""); err == nil {
		t.Error("want error")
	}
	if n, _ := domain.RepositoryNameFrom("acme/orders"); n.Folder() != "orders" {
		t.Error(n.Folder())
	}
}
