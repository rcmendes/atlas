package mapwriter_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/mapwriter"
)

func TestUnitPageShowsConsumedMessageTypesWithTheirTopicsAndUnresolvedPayloads(t *testing.T) {
	dir := t.TempDir()
	u := core.MapUnit{Key: "acme/orders", DisplayName: "orders", Kind: domain.Service, Repository: "acme/orders",
		UsedInterfaces: []domain.Interface{{Kind: domain.Message, Name: "org.example.events.RefundIssued", Topics: []string{"refunds", "refunds.retry"},
			Provenance: domain.Extracted, Source: domain.Source{Location: "src/main/java/R.java"}}},
		UnresolvedUses: []core.UnresolvedUse{{Name: "Mystery", Kind: core.MessageTypeKind}}}
	repos := []mapwriter.Repository{{Name: "acme/orders", DefaultBranch: "main", SHA: "abc", Partial: true}}
	if err := mapwriter.Write(dir, repos, []core.MapUnit{u}, nil); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "units", mapwriter.UnitFile(u.Key)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Interfaces used", "message `org.example.events.RefundIssued`", "Topics: refunds, refunds.retry", "Mystery (message type payload)"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("unit page lacks %q:\n%s", want, page)
		}
	}
	m, ok := mapwriter.Read(dir)
	if !ok || len(m.Units[0].UsedInterfaces) != 1 || !m.Repositories[0].Partial || m.Units[0].UsedInterfaces[0].Topics[1] != "refunds.retry" {
		t.Errorf("new fields did not round trip: %v %+v", ok, m)
	}
}

// A Map written before Message types existed has no usedInterfaces or partial: it loads, and writing it back adds none.
func TestMapWithoutMessageTypesLoadsAndGainsNoNewKeys(t *testing.T) {
	dir := t.TempDir()
	old := `{"repositories":[{"name":"acme/orders","defaultBranch":"main","sha":"abc"}],"units":[{"key":"acme/orders","displayName":"orders","kind":"Service","repository":"acme/orders","path":"",
"unresolvedUses":[{"name":"ACME_BILLING_URL"}]}],"requirementHistory":null,"externalSystems":[]}`
	if err := os.WriteFile(filepath.Join(dir, "map.json"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	m, ok := mapwriter.Read(dir)
	if !ok {
		t.Fatal("old map unreadable")
	}
	if err := mapwriter.Write(dir, m.Repositories, m.Units, m.History); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{`"usedInterfaces"`, `"partial"`, `"topics"`, `"kind": "message-type"`} {
		if strings.Contains(string(raw), k) {
			t.Errorf("rewritten old map gained %s:\n%s", k, raw)
		}
	}
}

func TestUnitPageShowsPublishedMessageTypesAndRelationshipsNamedByTheirJoinKey(t *testing.T) {
	dir := t.TempDir()
	src := domain.Source{Location: "src/main/java/P.java"}
	u := core.MapUnit{Key: "acme/orders", DisplayName: "orders", Kind: domain.Service, Repository: "acme/orders",
		UsedInterfaces: []domain.Interface{{Kind: domain.Message, Name: "p.OrderPlaced", Direction: domain.Publishes, Provenance: domain.Extracted, Source: src}},
		PublishesConsumes: []core.TopicRelationship{
			{Name: "audit.raw", Provenance: domain.Extracted, Direction: domain.Publishes, JoinKey: domain.JoinTopic, Source: &src},
			{Name: "p.OrderPlaced", Provenance: domain.Extracted, Direction: domain.Publishes, JoinKey: domain.JoinMessageType, Source: &src}}}
	if err := mapwriter.Write(dir, []mapwriter.Repository{{Name: "acme/orders", DefaultBranch: "main", SHA: "abc"}}, []core.MapUnit{u}, nil); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "units", mapwriter.UnitFile(u.Key)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"message `p.OrderPlaced` (Extracted) - publishes", "Topic `audit.raw` (Extracted) publishes, joined on topic", "Message type `p.OrderPlaced` (Extracted) publishes, joined on message-type"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("unit page lacks %q:\n%s", want, page)
		}
	}
}
