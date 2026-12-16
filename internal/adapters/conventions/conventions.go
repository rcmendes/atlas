package conventions

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// Extractor applies the Workspace's Convention rules. A pinned-contract rule turns a matching file into a used
// Interface with a Pin (Extract); a topic-acl rule turns a per-service ACL file into Topic grants (ExtractGrants).
// Keys are top-level or dotted paths into nested objects of JSON/YAML files.
type Extractor struct{ Rules []domain.ConventionRule }

func (Extractor) Name() string       { return "conventions" }
func (Extractor) Stage() ports.Stage { return ports.Surface }

func (x Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	var out []domain.UnitFact
	for _, rule := range x.Rules {
		if rule.Kind == domain.TopicACLKind {
			continue // read by ExtractGrants
		}
		if rule.Kind != domain.PinnedContractKind {
			return nil, fmt.Errorf("convention rule %q: unknown kind %q", rule.Name, rule.Kind)
		}
		for _, file := range v.Files() {
			if ok, _ := path.Match(rule.File, path.Base(file)); !ok {
				continue
			}
			unit, ok := ports.UnitOf(prior, v.Name(), file)
			raw, _ := v.Read(file)
			var doc map[string]any // YAML parses JSON too
			if !ok || yaml.Unmarshal(raw, &doc) != nil {
				continue
			}
			provider, err := domain.RepositoryNameFrom(str(lookup(doc, rule.Provider)))
			tag, asset := str(lookup(doc, rule.Tag)), str(lookup(doc, rule.Asset))
			if err != nil || tag == "" || asset == "" {
				continue
			}
			src := ports.Source(v, "conventions", file)
			out = append(out, domain.UnitFact{
				UnitKey: unit.UnitKey, Path: unit.Path, DisplayName: unit.DisplayName, Kind: unit.Kind,
				Provenance: domain.Extracted, Source: src,
				Uses: []domain.InterfaceUse{{Kind: domain.ContractUse, Name: asset, Provider: provider, Pin: tag, Source: src}},
			})
		}
	}
	return out, nil
}

// topicName is what a Topic name may look like; anything else (a connection string, a number) is not recorded.
var topicName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,248}$`)

// ExtractGrants reads every file matching a topic-acl rule: the Unit name is what the rule's placeholder matched
// in the path, and the Topics are the entries of the rule's read and write lists. Only Topic names are kept; any
// other key of the file is never read, and a list entry that is not a Topic name is skipped with a Warning that
// does not repeat it. The grants are sorted by Unit, Topic, direction and file.
func (x Extractor) ExtractGrants(v ports.RepositoryView) ([]domain.TopicGrant, error) {
	var out []domain.TopicGrant
	var warns ports.Warnings
	for _, rule := range x.Rules {
		if rule.Kind != domain.TopicACLKind {
			continue
		}
		match := rule.UnitPathMatcher()
		for _, file := range v.Files() {
			unit, ok := match(file)
			if !ok {
				continue
			}
			raw, _ := v.Read(file)
			var doc map[string]any // YAML parses JSON too
			if err := yaml.Unmarshal(raw, &doc); err != nil {
				warns = append(warns, fmt.Sprintf("%s: topic ACL file skipped: not valid YAML or JSON", file))
				continue
			}
			src := ports.Source(v, "conventions", file)
			skipped := 0
			for _, list := range []struct {
				key string
				dir domain.Direction
			}{{rule.Read, domain.Consumes}, {rule.Write, domain.Publishes}} {
				if list.key == "" {
					continue
				}
				entries, _ := lookup(doc, list.key).([]any)
				for _, e := range entries {
					name, isString := e.(string)
					name = strings.TrimSpace(name)
					if !isString || !topicName.MatchString(name) {
						skipped++
						continue
					}
					out = append(out, domain.TopicGrant{Unit: unit, Topic: name, Direction: list.dir, Source: src})
				}
			}
			if skipped > 0 {
				warns = append(warns, fmt.Sprintf("%s: %d topic ACL entries skipped: not Topic names", file, skipped))
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Unit != b.Unit {
			return a.Unit < b.Unit
		}
		if a.Topic != b.Topic {
			return a.Topic < b.Topic
		}
		if a.Direction != b.Direction {
			return a.Direction < b.Direction
		}
		return a.Source.Location < b.Source.Location
	})
	out = slices.CompactFunc(out, func(a, b domain.TopicGrant) bool { return a == b })
	if len(warns) > 0 {
		return out, warns
	}
	return out, nil
}

func str(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// lookup finds key in doc: a literal top-level key first, else a dotted path through nested objects.
func lookup(doc map[string]any, key string) any {
	if v, ok := doc[key]; ok {
		return v
	}
	var cur any = doc
	for _, seg := range strings.Split(key, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		if cur, ok = m[seg]; !ok {
			return nil
		}
	}
	return cur
}
