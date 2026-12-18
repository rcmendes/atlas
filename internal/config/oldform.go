package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/domain"
)

// ErrOldForm marks a workspace.yaml still in the form Workspace profiles replaced; its message carries the
// equivalent profile, so `atlas setup` is no fix for it.
var ErrOldForm = errors.New("the old form is no longer read")

// placeholderHost stands in for the git host of an old org that no old remote shows.
const placeholderHost = "<host>"

// RefuseOldForm returns an error when workspace.yaml's raw bytes have a top-level repositories, internal or knowledge key,
// which Workspace profiles replaced (ADR-0019). The error carries an equivalent profiles block with one profile,
// default, so the user can paste it in place of those keys.
func RefuseOldForm(raw []byte) error {
	var top map[string]any
	if err := yaml.Unmarshal(raw, &top); err != nil {
		return fmt.Errorf("invalid workspace.yaml: %w", err)
	}
	var found []string
	for _, k := range []string{"repositories", "internal", "knowledge"} {
		if _, ok := top[k]; ok {
			found = append(found, k)
		}
	}
	if len(found) == 0 {
		return nil
	}
	var old struct {
		Repositories []string `yaml:"repositories"`
		Knowledge    []string `yaml:"knowledge"`
		Internal     struct {
			Prefixes []string `yaml:"prefixes"`
			GitOrgs  []string `yaml:"git_orgs"`
		} `yaml:"internal"`
	}
	if err := yaml.Unmarshal(raw, &old); err != nil {
		return fmt.Errorf("invalid workspace.yaml: %w", err)
	}
	// The hint repeats each remote, so one carrying credentials is refused first, without echoing it.
	for i, u := range old.Repositories {
		if err := checkRemote(fmt.Sprintf("repositories[%d]", i), u); err != nil {
			return err
		}
	}
	for i, u := range old.Knowledge {
		if err := checkRemote(fmt.Sprintf("knowledge[%d]", i), u); err != nil {
			return err
		}
	}
	core := slices.Clone(old.Repositories)
	knowledge := map[string]bool{}
	for _, k := range old.Knowledge {
		i := slices.IndexFunc(core, func(u string) bool { return sameRepository(u, k) })
		if i < 0 {
			core = append(core, k)
			i = len(core) - 1
		}
		knowledge[core[i]] = true
	}
	owners, placeholder := ownersOfOrgs(old.Internal.GitOrgs, core)
	var b strings.Builder
	b.WriteString("profiles:\n  - name: default\n")
	if len(core) == 0 {
		b.WriteString("    core: []\n")
	} else {
		b.WriteString("    core:\n")
	}
	for _, u := range core {
		fmt.Fprintf(&b, "      - url: %q\n", strings.TrimSpace(u))
		if knowledge[u] {
			b.WriteString("        knowledge: true\n")
		}
	}
	writeList(&b, "    owners", owners)
	writeList(&b, "    prefixes", old.Internal.Prefixes)
	fix := ""
	if placeholder {
		fix = fmt.Sprintf("; replace %s with the git host of each org no old remote shows", placeholderHost)
	}
	return fmt.Errorf("invalid workspace.yaml: %w (%s); replace those keys with this equivalent Workspace profile and keep the other keys%s:\n\n%s",
		ErrOldForm, strings.Join(found, ", "), fix, b.String())
}

// ownersOfOrgs turns each old host-less org into one Git owner per host on which an old remote's namespace starts
// with it, in order of first appearance; an org no remote shows gets placeholderHost, and placeholder reports that.
func ownersOfOrgs(orgs, remotes []string) (owners []string, placeholder bool) {
	for _, org := range orgs {
		org = strings.Trim(strings.TrimSpace(org), "/")
		matched := false
		for _, u := range remotes {
			o, err := domain.GitOwnerOfRemote(u)
			if err != nil {
				continue
			}
			candidate := o.Host() + "/" + org
			if domain.GitOwner(candidate).Covers(o) {
				matched = true
				if !slices.Contains(owners, candidate) {
					owners = append(owners, candidate)
				}
			}
		}
		if !matched {
			owners, placeholder = append(owners, placeholderHost+"/"+org), true
		}
	}
	return owners, placeholder
}

// sameRepository reports whether two remote URLs name the same Repository; an unreadable one matches only itself.
func sameRepository(a, b string) bool {
	na, errA := domain.RepositoryNameOfRemote(a)
	nb, errB := domain.RepositoryNameOfRemote(b)
	if errA != nil || errB != nil {
		return strings.TrimSpace(a) == strings.TrimSpace(b)
	}
	return na == nb
}

// writeList writes `key: ["a", "b"]`, or nothing when items is empty.
func writeList(b *strings.Builder, key string, items []string) {
	if len(items) == 0 {
		return
	}
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = fmt.Sprintf("%q", s)
	}
	b.WriteString(key + ": [" + strings.Join(quoted, ", ") + "]\n")
}
