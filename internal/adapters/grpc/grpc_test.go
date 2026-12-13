package grpc_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/adapters/grpc"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/testutil"
)

var prior = []domain.UnitFact{{
	UnitKey: "acme/orders", DisplayName: "orders", Kind: domain.Service, Provenance: domain.Extracted,
	Source:     domain.Source{Repository: "acme/orders"},
	Components: []domain.Component{{Key: "acme/orders#api", Path: "api"}},
}}

const twoServices = `syntax = "proto3";
// service Ghost { rpc Hidden(A) returns (B); }
package orders.v1;

message Order { string id = 1; /* rpc Fake(A) returns (B); */ }

service OrderService {
  // Creates an order.
  rpc CreateOrder(Order) returns (Order);
  rpc Watch(stream Order) returns (stream Order) {
    option deprecated = true;
  }
}

service AdminService {
  rpc Purge(Order) returns (Order);
}
`

func TestServicesAndMethodsBecomeEntryPointsUnderOneInterface(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/orders", Rev: "abc", Tree: map[string]string{"api/orders.proto": twoServices}}
	got, err := grpc.Extractor{}.Extract(v, prior)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	f := got[0]
	if len(f.Provides) != 1 || f.Provides[0].Kind != domain.GRPC || f.Provides[0].Source.Location != "api/orders.proto" {
		t.Fatalf("%+v", f.Provides)
	}
	type row struct {
		name string
		line int
	}
	var rows []row
	for _, e := range f.EntryPoints {
		if e.Kind != domain.OperationEntry || e.Component != "acme/orders#api" || e.Source.Location != "api/orders.proto" ||
			e.Interface == nil || *e.Interface != (domain.InterfaceRef{Kind: domain.GRPC, Name: f.Provides[0].Name}) {
			t.Fatalf("%+v", e)
		}
		rows = append(rows, row{e.Name, e.Source.Line})
	}
	want := []row{{"orders.v1.OrderService/CreateOrder", 9}, {"orders.v1.OrderService/Watch", 10}, {"orders.v1.AdminService/Purge", 16}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("%v", rows)
	}
	if strings.Contains(strings.Join([]string{f.Provides[0].Name, rows[0].name}, " "), "Ghost") {
		t.Fatal("comment leaked")
	}
}

func TestProtoWithOnlyMessagesAndNoPackage(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/orders", Tree: map[string]string{
		"m.proto": "message A {}\n",
		"s.proto": "service S { rpc M(A) returns (A); }\n",
	}}
	got, err := grpc.Extractor{}.Extract(v, prior)
	if err != nil || len(got) != 1 || len(got[0].EntryPoints) != 1 || got[0].EntryPoints[0].Name != "S/M" {
		t.Fatal(got, err)
	}
}

func TestMalformedProtoIsSkippedWithAWarning(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/orders", Tree: map[string]string{
		"bad.proto": "service S { rpc M(A) returns (A); \n/* open",
		"ok.proto":  twoServices,
	}}
	got, err := grpc.Extractor{}.Extract(v, prior)
	var w ports.Warnings
	if !errors.As(err, &w) || len(w) != 1 || !strings.Contains(w[0], "bad.proto") || len(got) != 1 {
		t.Fatal(got, err)
	}
}

func TestVendoredProtoIsSkipped(t *testing.T) {
	v := testutil.FileTree{Repo: "acme/orders", Tree: map[string]string{"node_modules/x/o.proto": twoServices}}
	got, err := grpc.Extractor{}.Extract(ports.Filtered(v, nil), prior)
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}
