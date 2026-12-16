// Package jvmmessaging reads production Java source for message listeners and publish sites: a method carrying an
// annotation named in the Extractor settings, or a call on a publisher type named there, whose payload type is a
// Message type its Unit consumes or publishes (ADR-0017). It reads files only, through an injected Parser, and runs
// no build.
package jvmmessaging

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// Name is the Extractor's name, the key of its section under extractors in workspace.yaml.
const Name = "jvmmessaging"

// Extractor finds the Message types the Units of a Repository consume and publish. Listener annotations and
// publisher types come only from its settings, so with none configured it reads nothing. The payload type is resolved from its own file's package and
// imports alone; one that cannot be resolved is reported as an Unresolved use, never guessed.
type Extractor struct {
	// NewParser builds a Parser for one Extract call. Nil means this binary has no parser build.
	NewParser func() Parser
	// Now is the clock the time budget reads; nil means time.Now.
	Now func() time.Time

	annotations []string
	publishers  []string
	topicAttrs  []string
	maxBytes    int
	budget      time.Duration
	badSetting  error
}

// Defaults of the caps; both can be set under extractors.jvmmessaging.
const (
	defaultMaxFileBytes = 1 << 20
	defaultTimeBudget   = 2 * time.Minute
)

// topicAttrs are the annotation attributes whose string literals name Topics unless topicAttributes says otherwise.
var defaultTopicAttrs = []string{"topics", "value"}

// Name returns the Extractor's name.
func (Extractor) Name() string { return Name }

// Stage returns the Surface stage: it reads the Units the Structure stage found.
func (Extractor) Stage() ports.Stage { return ports.Surface }

// SettingKeys lists the settings the Extractor accepts.
func (Extractor) SettingKeys() []string {
	return []string{"listenerAnnotations", "maxFileBytes", "publisherTypes", "timeBudget", "topicAttributes"}
}

// WithSettings returns the Extractor configured with s.
func (e Extractor) WithSettings(s ports.Settings) ports.Extractor {
	e.annotations, e.publishers, e.topicAttrs, e.maxBytes, e.budget, e.badSetting = nil, nil, nil, 0, 0, nil
	e.annotations = names(s["listenerAnnotations"])
	e.publishers = names(s["publisherTypes"])
	e.topicAttrs = names(s["topicAttributes"])
	if n, ok := s["maxFileBytes"].(int); ok {
		if n <= 0 {
			e.badSetting = fmt.Errorf("invalid workspace.yaml: extractors.%s.maxFileBytes: %d must be positive", Name, n)
		}
		e.maxBytes = n
	}
	if raw, ok := s["timeBudget"].(string); ok {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			e.badSetting = fmt.Errorf("invalid workspace.yaml: extractors.%s.timeBudget: %q must be a positive duration such as 90s", Name, raw)
		}
		e.budget = d
	}
	return e
}

// names reads a list of non-empty strings from a setting value.
func names(v any) []string {
	var out []string
	list, _ := v.([]any)
	for _, x := range list {
		if name, ok := x.(string); ok && strings.TrimSpace(name) != "" {
			out = append(out, strings.TrimSpace(name))
		}
	}
	return out
}

// testSourceDirs are folder names that hold test code, in the Maven and Gradle layouts and by habit.
var testSourceDirs = map[string]bool{"test": true, "tests": true, "testFixtures": true, "integrationTest": true, "intTest": true, "itest": true}

// isTestSource says whether a Java file is test code: it sits in a test folder or is named like a test class.
// shortcut: folder and file names only; production code in a folder named test is skipped too.
func isTestSource(file string) bool {
	dir, base := path.Split(file)
	for _, seg := range strings.Split(dir, "/") {
		if testSourceDirs[seg] {
			return true
		}
	}
	stem := strings.TrimSuffix(base, ".java")
	return strings.HasSuffix(stem, "Test") || strings.HasSuffix(stem, "Tests")
}

// topics returns the Topic names a listener's annotation states in literals; a placeholder is no name.
func (e Extractor) topics(l Listener) []string {
	attrs := e.topicAttrs
	if len(attrs) == 0 {
		attrs = defaultTopicAttrs
	}
	var lits []string
	for _, a := range attrs {
		lits = append(lits, l.Args[a]...)
	}
	return literalTopics(lits)
}

// literalTopics keeps the distinct Topic names among string literals, sorted; a placeholder is no name.
func literalTopics(lits []string) []string {
	var out []string
	for _, v := range lits {
		if v != "" && !strings.Contains(v, "${") && !strings.Contains(v, "#{") && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

// Extract reads every production Java file of the Repository view.
func (e Extractor) Extract(v ports.RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error) {
	if e.badSetting != nil {
		return nil, e.badSetting
	}
	if len(e.annotations) == 0 && len(e.publishers) == 0 {
		return nil, nil
	}
	now, maxBytes, budget := e.Now, e.maxBytes, e.budget
	if now == nil {
		now = time.Now
	}
	if maxBytes == 0 {
		maxBytes = defaultMaxFileBytes
	}
	if budget == 0 {
		budget = defaultTimeBudget
	}
	var warns ports.Warnings
	var parser Parser
	started := now()
	partial := false
	var files []parsedFile
	byUnit := map[domain.UnitKey]*domain.UnitFact{}
	seen := map[string]bool{}
	for _, file := range v.Files() {
		if path.Ext(file) != ".java" || isTestSource(file) {
			continue
		}
		unit, ok := ports.UnitOf(prior, v.Name(), file)
		if !ok {
			continue
		}
		if e.NewParser == nil {
			warns = append(warns, "no Java parser is built into this binary, so Java source was not read for messaging")
			partial = true
			break
		}
		if now().Sub(started) >= budget {
			warns = append(warns, fmt.Sprintf("time budget of %s exceeded, so the remaining Java files were not read", budget))
			partial = true
			break
		}
		raw, readable := v.Read(file)
		if !readable {
			warns = append(warns, file+": could not be read, skipped")
			continue
		}
		if len(raw) > maxBytes {
			warns = append(warns, fmt.Sprintf("%s: over the %d byte cap, skipped", file, maxBytes))
			continue
		}
		if parser == nil {
			parser = e.NewParser()
		}
		parsed, err := parser.Parse(raw, e.annotations, e.publishers)
		if err != nil {
			warns = append(warns, fmt.Sprintf("%s: not parsed: %v", file, err))
			continue
		}
		if parsed.SyntaxError {
			warns = append(warns, file+": syntax error, read what parsed")
		}
		files = append(files, parsedFile{file: file, unit: unit, parsed: parsed})
	}
	inherited := newChains(files)
	for _, rec := range files {
		for _, use := range e.fileUses(rec.parsed, inherited) {
			use.Source = ports.Source(v, Name, rec.file)
			use.Source.Line = use.line
			k := string(use.Kind) + " " + string(use.Direction) + " " + use.Name + " " + string(rec.unit.UnitKey) + " " + rec.file
			if seen[k] {
				continue
			}
			seen[k] = true
			f := byUnit[rec.unit.UnitKey]
			if f == nil {
				f = &domain.UnitFact{UnitKey: rec.unit.UnitKey, Path: rec.unit.Path, DisplayName: rec.unit.DisplayName, Kind: rec.unit.Kind,
					Provenance: domain.Extracted, Source: ports.Source(v, Name, rec.file)}
				byUnit[rec.unit.UnitKey] = f
			}
			f.Uses = append(f.Uses, use.InterfaceUse)
		}
	}
	keys := make([]domain.UnitKey, 0, len(byUnit))
	for k := range byUnit {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]domain.UnitFact, 0, len(keys))
	for _, k := range keys {
		sort.Slice(byUnit[k].Uses, func(i, j int) bool {
			a, b := byUnit[k].Uses[i], byUnit[k].Uses[j]
			return a.Kind+"/"+domain.UseKind(a.Direction)+"/"+domain.UseKind(a.Name)+"/"+domain.UseKind(a.Source.Location) <
				b.Kind+"/"+domain.UseKind(b.Direction)+"/"+domain.UseKind(b.Name)+"/"+domain.UseKind(b.Source.Location)
		})
		out = append(out, *byUnit[k])
	}
	switch {
	case partial:
		return out, ports.Partial{Warnings: warns}
	case len(warns) > 0:
		return out, warns
	}
	return out, nil
}

// parsedFile is one read Java file with the Unit it belongs to.
type parsedFile struct {
	file   string
	unit   domain.UnitFact
	parsed File
}

// lineUse is a use with the line it was read at, which the caller turns into a Source.
type lineUse struct {
	domain.InterfaceUse
	line int
}

// fileUses turns the listeners and publish sites of one parsed file into uses, without their Source. A payload that
// is no Message type (a primitive, a java.lang type) is untyped: it is a use of the Topic only when the site states
// a Topic literal, so that untyped messages still join on the Topic.
func (e Extractor) fileUses(parsed File, inherited chains) []lineUse {
	var out []lineUse
	add := func(dir domain.Direction, class string, typeParams []string, written string, topics []string, line int) {
		name, res := resolve(parsed, class, typeParams, written)
		switch res {
		case notMessage:
			for _, t := range topics {
				out = append(out, lineUse{domain.InterfaceUse{Kind: domain.TopicUse, Name: t, Direction: dir}, line})
			}
		case unresolved:
			out = append(out, lineUse{domain.InterfaceUse{Kind: domain.UnresolvedPayloadUse, Name: name, Direction: dir}, line})
		default:
			out = append(out, lineUse{domain.InterfaceUse{Kind: domain.MessageUse, Name: name, Direction: dir, Topics: topics}, line})
		}
	}
	for _, l := range parsed.Listeners {
		written, ok := payloadType(l.Params)
		if !ok {
			continue
		}
		add(domain.Consumes, l.Class, l.TypeParams, written, e.topics(l), l.Line)
	}
	for _, p := range parsed.Publishes {
		if p.Publisher == "" {
			switch inherited.publisherOf(parsed, p) {
			case notPublisher:
				continue
			case unknownPublisher:
				out = append(out, lineUse{domain.InterfaceUse{Kind: domain.UnresolvedPayloadUse, Direction: domain.Publishes,
					Name: "publisher " + p.Receiver + " inherited by " + p.Class + "." + p.Method}, p.Line})
				continue
			}
		}
		written := ""
		if strings.TrimSpace(p.Payload) != "" {
			written, _ = payloadType([]string{p.Payload})
		}
		if written == "" {
			// shortcut: the name says where the unknown payload is sent from, not what it is.
			out = append(out, lineUse{domain.InterfaceUse{Kind: domain.UnresolvedPayloadUse, Direction: domain.Publishes,
				Name: "payload sent in " + p.Class + "." + p.Method}, p.Line})
			continue
		}
		add(domain.Publishes, p.Class, p.TypeParams, written, literalTopics(p.Topics), p.Line)
	}
	return out
}
