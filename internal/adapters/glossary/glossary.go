// Package glossary reads the terms of a Knowledge repository's GLOSSARY.md: lines like "**Term**:" followed by the definition.
package glossary

import (
	"regexp"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

var termRe = regexp.MustCompile(`^\*\*([^*]+)\*\*:\s*(.*)$`)

// Read returns the glossary terms of v, in file order; a Repository without GLOSSARY.md has none.
func Read(v ports.RepositoryView) []domain.GlossaryTerm {
	raw, ok := v.Read("GLOSSARY.md")
	if !ok {
		return nil
	}
	var terms []domain.GlossaryTerm
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if m := termRe.FindStringSubmatch(line); m != nil {
			terms = append(terms, domain.GlossaryTerm{Term: m[1], Definition: m[2], Repository: v.Name()})
		} else if n := len(terms); n > 0 && line != "" && terms[n-1].Definition == "" && !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "_Avoid_") {
			terms[n-1].Definition = line
		}
	}
	return terms
}
