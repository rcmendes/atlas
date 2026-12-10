package core

import (
	"crypto/sha256"
	"encoding/hex"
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
}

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
func CarryProfiles(prev, units []MapUnit) {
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
		sp.Stale = !treeSame && sp.Fingerprint != u.Fingerprint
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
	case u.Profile.Stale:
		return "stale"
	}
	return ""
}

// ApplyProfile records an agent-written profile on u after checking it has one section per Component of u.
func ApplyProfile(u *MapUnit, p domain.UnitProfile) error {
	if u.Profile != nil && u.Profile.Provenance == domain.Descriptor {
		return fmt.Errorf("%s: its Unit profile is stated in a Descriptor and is never overwritten", u.Key)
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
	u.Profile = &StoredProfile{UnitProfile: p, Provenance: domain.Inferred, Fingerprint: u.Fingerprint, TreeHash: u.TreeHash}
	return nil
}
