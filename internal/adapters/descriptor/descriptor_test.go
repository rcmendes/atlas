package descriptor_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/descriptor"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/testutil"
)

func tree(files map[string]string) testutil.FileTree {
	return testutil.FileTree{Repo: "acme/orders", Rev: "abc", Tree: files}
}

func TestAtlasYamlStatesUnitsComponentsAndKnowledge(t *testing.T) {
	d, err := descriptor.Read(tree(map[string]string{".atlas.yaml": `
knowledge: true
units:
  - path: services/api
    name: Orders API
    kind: Service
    owner: team-orders
    domains: [Payments]
    components:
      - {path: crates/billing, name: Billing, domains: [Payments]}
      - {path: crates/old, remove: true}
  - path: legacy
    remove: true
`}))
	if err != nil || !d.Knowledge || len(d.Facts) != 2 {
		t.Fatal(err, d)
	}
	u := d.Facts[0]
	if u.UnitKey != "acme/orders/services/api" || u.DisplayName != "Orders API" || u.Kind != domain.Service || u.Owner != "team-orders" ||
		u.Provenance != domain.Descriptor || u.Source.SHA != "abc" || u.Source.Location != ".atlas.yaml" {
		t.Fatalf("%+v", u)
	}
	if c := u.Components; len(c) != 2 || c[0].Key != "acme/orders/services/api/crates/billing" || c[0].DisplayName != "Billing" || !c[1].Removed {
		t.Fatalf("%+v", c)
	}
	if !d.Facts[1].Removed {
		t.Fatalf("%+v", d.Facts[1])
	}
}

func TestBackstageCatalogInfoIsReadWhenThereIsNoAtlasYaml(t *testing.T) {
	d, err := descriptor.Read(tree(map[string]string{"catalog-info.yaml": `
apiVersion: backstage.io/v1alpha1
kind: Component
metadata: {name: orders}
spec: {type: service, owner: "group:default/team-orders"}
---
kind: API
metadata: {name: ignored}
`}))
	if err != nil || len(d.Facts) != 1 {
		t.Fatal(err, d)
	}
	if f := d.Facts[0]; f.UnitKey != "acme/orders" || f.DisplayName != "orders" || f.Kind != domain.Service || f.Owner != "team-orders" ||
		f.Source.Location != "catalog-info.yaml" {
		t.Fatalf("%+v", f)
	}
}

func TestNoDescriptorIsEmptyAndBadOnesNameTheFile(t *testing.T) {
	if d, err := descriptor.Read(tree(nil)); err != nil || len(d.Facts) != 0 || d.Knowledge {
		t.Fatal(err, d)
	}
	for _, bad := range []string{"units: [{path: ../x}]", "units: [{kind: Nope}]", "units: [{path: a, components: [{name: x}]}]", "unknown: 1"} {
		_, err := descriptor.Read(tree(map[string]string{".atlas.yaml": bad}))
		if err == nil || !strings.Contains(err.Error(), "invalid .atlas.yaml in acme/orders") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestDescriptorProfileWithSecretIsRejected(t *testing.T) {
	_, err := descriptor.Read(tree(map[string]string{".atlas.yaml": `
units:
  - path: ""
    profile:
      purpose: "Uses password=hunter2hunter2 to connect"
      capabilities: [x]
      stack: [go]
`}))
	if err == nil || !strings.Contains(err.Error(), "secret") {
		t.Fatalf("want secret rejection, got %v", err)
	}
}

func TestAtlasYamlStatesDeploymentsWithSharedNames(t *testing.T) {
	d, err := descriptor.Read(tree(map[string]string{".atlas.yaml": `
units:
  - path: services/api
    deployments:
      - tool: kubernetes
        topics: [orders.events, orders.commands]
        data_stores: [orders-db]
      - topics: [audit.events]
`}))
	if err != nil || len(d.Facts) != 1 {
		t.Fatal(err, d)
	}
	deps := d.Facts[0].Deployments
	if len(deps) != 2 || deps[0].Tool != "kubernetes" || deps[0].Unit != "acme/orders/services/api" ||
		!reflect.DeepEqual(deps[0].Topics, []string{"orders.events", "orders.commands"}) ||
		!reflect.DeepEqual(deps[0].DataStores, []string{"orders-db"}) ||
		deps[1].Tool != "" || !reflect.DeepEqual(deps[1].Topics, []string{"audit.events"}) {
		t.Fatalf("%+v", deps)
	}
}

func TestDescriptorEntryPointsAndUses(t *testing.T) {
	d, err := descriptor.Read(tree(map[string]string{".atlas.yaml": `
units:
  - path: svc
    entry_points:
      - {name: svc run, path: svc/cmd/run.go, line: 7}
      - {name: svc gc, path: svc/cmd/gc.go}
    uses: [svc/vendor/openapi.yaml]
`}))
	if err != nil || len(d.Facts) != 1 {
		t.Fatal(err, d)
	}
	f := d.Facts[0]
	e := f.EntryPoints
	if len(e) != 2 || e[0].Kind != domain.CommandEntry || e[0].Name != "svc run" || e[0].Interface != nil ||
		e[0].Source.Location != "svc/cmd/run.go" || e[0].Source.Line != 7 || e[1].Source.Line != 0 {
		t.Fatalf("%+v", e)
	}
	if len(f.Uses) != 1 || f.Uses[0].Kind != domain.ContractUse || f.Uses[0].Name != "svc/vendor/openapi.yaml" {
		t.Fatalf("%+v", f.Uses)
	}
	for _, bad := range []string{"units: [{path: a, entry_points: [{name: x}]}]", "units: [{path: a, entry_points: [{path: p}]}]",
		"units: [{path: a, entry_points: [{name: x, path: ../p}]}]", "units: [{path: a, uses: [../p]}]"} {
		if _, err := descriptor.Read(tree(map[string]string{".atlas.yaml": bad})); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
