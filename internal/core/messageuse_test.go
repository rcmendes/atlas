package core_test

import (
	"reflect"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

func messageFact(uses ...domain.InterfaceUse) domain.UnitFact {
	return domain.UnitFact{UnitKey: "acme/shop", DisplayName: "shop", Kind: domain.Service, Provenance: domain.Extracted,
		Source: domain.Source{Repository: "acme/shop", Extractor: "jvmmessaging"}, Uses: uses}
}

func TestMergeTurnsMessageUsesIntoSortedUsedInterfacesWithTheirTopics(t *testing.T) {
	src := func(file string) domain.Source {
		return domain.Source{Repository: "acme/shop", Extractor: "jvmmessaging", Location: file}
	}
	u := core.MergeFacts([]domain.UnitFact{messageFact(
		domain.InterfaceUse{Kind: domain.MessageUse, Name: "p.Zed", Topics: []string{"b"}, Source: src("Z.java")},
		domain.InterfaceUse{Kind: domain.MessageUse, Name: "p.Alpha", Topics: []string{"t2"}, Source: src("B.java")},
		domain.InterfaceUse{Kind: domain.MessageUse, Name: "p.Alpha", Topics: []string{"t1", "t2"}, Source: src("A.java")},
		domain.InterfaceUse{Kind: domain.UnresolvedPayloadUse, Name: "Mystery", Source: src("M.java")},
	)}, core.Classifier{})[0]
	var got []string
	for _, in := range u.UsedInterfaces {
		got = append(got, string(in.Kind)+" "+in.Name+" "+string(in.Provenance)+" "+in.Source.Location+" "+join(in.Topics))
	}
	want := []string{"message p.Alpha Extracted A.java t1,t2", "message p.Zed Extracted Z.java b"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("UsedInterfaces = %q, want %q", got, want)
	}
	if !reflect.DeepEqual(u.UnresolvedUses, []core.UnresolvedUse{{Name: "Mystery", Kind: "message-type"}}) {
		t.Errorf("UnresolvedUses = %+v, want the payload as an Unresolved use", u.UnresolvedUses)
	}
	if len(u.Calls) != 0 || len(u.ExternalSystems) != 0 {
		t.Errorf("a Message type use must not become a call or External system: %+v %+v", u.Calls, u.ExternalSystems)
	}
}

func join(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += ","
		}
		out += v
	}
	return out
}

func TestMessageUsesChangeTheFingerprintButAUnitWithoutThemKeepsItsOld(t *testing.T) {
	base := core.MergeFacts([]domain.UnitFact{messageFact()}, core.Classifier{})[0].Fingerprint
	with := core.MergeFacts([]domain.UnitFact{messageFact(domain.InterfaceUse{Kind: domain.MessageUse, Name: "p.A"})}, core.Classifier{})[0].Fingerprint
	if base == with {
		t.Error("consuming a Message type left the Unit's fingerprint unchanged, so its Unit profile would not go stale")
	}
}
