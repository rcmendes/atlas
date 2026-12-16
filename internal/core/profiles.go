package core

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
)

// StoredProfile is a Unit profile as kept in the Map. Fingerprint and TreeHash are the Unit's state when the profile
// was written; Stale is derived on each scan.
type StoredProfile struct {
	domain.UnitProfile
	Provenance  domain.Provenance `json:"provenance"`
	Stale       bool              `json:"stale,omitempty"`
	Fingerprint string            `json:"fingerprint,omitempty"`
	TreeHash    string            `json:"treeHash,omitempty"`
	// FingerprintVersion is the form of fingerprint() the profile was written with; 0 on profiles that predate it.
	FingerprintVersion int `json:"fingerprintVersion,omitempty"`
	// GlossaryHash is GlossaryHash(terms) when the profile was written; empty on profiles stored before it existed.
	GlossaryHash string `json:"glossaryHash,omitempty"`
	// DocHashes are the Root docs hashes of the Unit's Repository when the profile was written; empty on profiles stored
	// before they existed, which get no Docs drift hint. Unlike GlossaryHash they never make the profile stale.
	DocHashes map[string]string `json:"docHashes,omitempty"`
	// StaleReason is "glossary changed" when only the glossary made the profile stale; empty otherwise.
	StaleReason string `json:"staleReason,omitempty"`
}

// GlossaryHash hashes the glossary terms enrichment is given, independent of their order. It is never empty.
// shortcut: every Unit profile goes stale on any glossary change, not just those the term touches; refine if that is too noisy.
func GlossaryHash(terms []domain.GlossaryTerm) string {
	lines := make([]string, len(terms))
	for i, t := range terms {
		lines[i] = fmt.Sprintf("%q %q %q", t.Repository, t.Term, t.Definition)
	}
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:8])
}

// fingerprintVersion changes whenever fingerprint() takes in more facts, so profiles written under an older form go
// stale once even when their tree is unchanged. Version 1: contract Entry points.
const fingerprintVersion = 1

// fingerprint hashes what a Unit profile depends on: Components, Interfaces and dependencies by name.
// Pins, SHAs and file contents are left out, so edits that leave these alone do not change it.
func fingerprint(u MapUnit) string {
	var parts []string
	add := func(kind, v string) { parts = append(parts, kind+" "+v) }
	for _, c := range u.Components {
		add("component", string(c.Key))
	}
	for _, i := range u.Interfaces {
		add("interface", string(i.Kind)+" "+i.Name)
	}
	for _, in := range u.UsedInterfaces {
		if in.Direction == domain.Publishes { // a consumed type keeps its old fingerprint, so profiles made before do not go stale
			add("published message", in.Name)
			continue
		}
		add("message", in.Name)
	}
	for _, d := range u.DependsOn {
		add("dependency", string(d.To))
	}
	for _, d := range u.ExternalLibraries {
		add("dependency", d.Name)
	}
	for _, d := range u.UnresolvedUses {
		add("dependency", d.Name)
	}
	for _, d := range u.InfraUses {
		add("dependency", d)
	}
	for _, d := range u.ExternalSystems {
		add("system", d.Name)
	}
	for _, d := range u.PublishesConsumes {
		if d.Direction != "" { // an undirected entry keeps its old fingerprint, so profiles made before it do not go stale
			add("topic", d.Name+" "+string(d.Direction))
			continue
		}
		add("topic", d.Name)
	}
	for _, d := range u.DataStores {
		add("datastore", d.Name)
	}
	for _, d := range u.Wraps {
		add("wraps", string(d.To))
	}
	for _, d := range u.Deployments {
		add("deployment", d.Tool)
		for _, n := range d.Topics {
			add("deployment-topic", n)
		}
		for _, n := range d.DataStores {
			add("deployment-store", n)
		}
	}
	for _, e := range u.EntryPoints {
		add("entrypoint", string(e.Component)+" "+string(e.Kind)+" "+e.Name)
	}
	for _, c := range u.Calls {
		add("call", string(c.To))
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte(fmt.Sprint(u.Kind, "\n", strings.Join(parts, "\n"))))
	return hex.EncodeToString(sum[:8])
}

// CarryProfiles carries Unit profiles forward from the previous Map and flags the stale ones. A Descriptor's profile
// (already on the Unit) is never replaced. A profile goes stale only when the Unit's tree changed and its fingerprint
// changed since the profile was written; it stays stale until rewritten.
func CarryProfiles(prev, units []MapUnit, glossaryHash string) {
	old := map[domain.UnitKey]MapUnit{}
	for _, p := range prev {
		old[p.Key] = p
	}
	for i := range units {
		u := &units[i]
		if u.Profile != nil {
			continue
		}
		p, ok := old[u.Key]
		for _, a := range u.Aliases {
			if !ok {
				p, ok = old[a]
			}
		}
		if !ok || p.Profile == nil || p.Profile.Provenance == domain.Descriptor {
			continue
		}
		sp := *p.Profile
		// An unknown tree ("") cannot prove the files are unchanged, so only the fingerprint decides.
		treeSame := sp.TreeHash != "" && sp.TreeHash == u.TreeHash
		sp.Stale = sp.Fingerprint != u.Fingerprint && (!treeSame || sp.FingerprintVersion != fingerprintVersion)
		sp.StaleReason = ""
		// A profile stored without a glossary hash predates it; it is not made stale by the glossary.
		if !sp.Stale && sp.GlossaryHash != "" && sp.GlossaryHash != glossaryHash {
			sp.Stale, sp.StaleReason = true, "glossary changed"
		}
		u.Profile = &sp
	}
}

// ProfileProblem says why a Unit profile needs writing: "missing", "stale" or "" when it does not.
func ProfileProblem(u MapUnit) string {
	switch {
	case u.Profile == nil:
		return "missing"
	case u.Profile.Provenance == domain.Descriptor:
		return ""
	case u.Profile.Stale && u.Profile.StaleReason != "":
		return u.Profile.StaleReason
	case u.Profile.Stale:
		return "stale"
	}
	return ""
}

// ErrDescriptorProfile is the refusal to overwrite a Unit profile stated in a Descriptor.
var ErrDescriptorProfile = errors.New("its Unit profile is stated in a Descriptor and is never overwritten")

// ApplyProfile records an agent-written profile on u after checking it has one section per Component of u.
func ApplyProfile(u *MapUnit, p domain.UnitProfile, glossaryHash string) error {
	if u.Profile != nil && u.Profile.Provenance == domain.Descriptor {
		return fmt.Errorf("%s: %w", u.Key, ErrDescriptorProfile)
	}
	p, err := domain.UnitProfileFrom(p)
	if err != nil {
		return err
	}
	var problems []string
	for _, c := range u.Components {
		if _, ok := p.Components[c.Key]; !ok {
			problems = append(problems, "components: missing section for "+string(c.Key))
		}
	}
	for k := range p.Components {
		found := false
		for _, c := range u.Components {
			found = found || c.Key == k
		}
		if !found {
			problems = append(problems, "components: "+string(k)+" is not a Component of "+string(u.Key))
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	u.Profile = &StoredProfile{UnitProfile: p, Provenance: domain.Inferred, Fingerprint: u.Fingerprint, FingerprintVersion: fingerprintVersion, TreeHash: u.TreeHash, GlossaryHash: glossaryHash}
	return nil
}
