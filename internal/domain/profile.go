package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// UnitProfile describes what a Unit does: purpose, Capabilities, Concepts, owning team, stack and one section per Component.
type UnitProfile struct {
	Purpose      string                  `json:"purpose"`
	Capabilities []string                `json:"capabilities"`
	Concepts     []string                `json:"concepts"`
	OwningTeam   string                  `json:"owningTeam"`
	Stack        []string                `json:"stack"`
	Components   map[ComponentKey]string `json:"components"`
}

// secretPatterns are shapes of credentials; Unit profiles hold names only, never values.
var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),
	regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`),
	regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}`),
	regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`),
	regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}`),
	regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]+`),
	regexp.MustCompile(`[a-z][a-z0-9+.-]*://[^/\s:@]+:[^/\s@]+@`),
	regexp.MustCompile(`(?i)\b(password|passwd|secret|token|api[_-]?key|access[_-]?key)\b["']?\s*[:=]\s*["']?[^\s"',;]{8,}`),
}

// LooksLikeSecret says whether s resembles a credential, token or connection string with embedded credentials.
func LooksLikeSecret(s string) bool {
	for _, re := range secretPatterns {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// UnitProfileFrom validates a Unit profile's shape and rejects anything that looks like a secret.
// It does not check the Component sections against a Unit; that needs the Unit.
func UnitProfileFrom(p UnitProfile) (UnitProfile, error) {
	one := func(field, v string) error {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("%s: required", field)
		}
		return nil
	}
	list := func(field string, vs []string, required bool) error {
		if required && len(vs) == 0 {
			return fmt.Errorf("%s: list at least one", field)
		}
		for i, v := range vs {
			if err := one(fmt.Sprintf("%s[%d]", field, i), v); err != nil {
				return err
			}
		}
		return nil
	}
	// owningTeam is optional: an unknown owning team stays blank, never guessed.
	err := errors.Join(
		one("purpose", p.Purpose), list("capabilities", p.Capabilities, true), list("concepts", p.Concepts, false),
		list("stack", p.Stack, true))
	if err != nil {
		return UnitProfile{}, err
	}
	texts := append(append(append([]string{p.Purpose, p.OwningTeam}, p.Capabilities...), p.Concepts...), p.Stack...)
	for k, s := range p.Components {
		if strings.TrimSpace(s) == "" {
			return UnitProfile{}, fmt.Errorf("components[%s]: section is empty", k)
		}
		texts = append(texts, s)
	}
	for _, s := range texts {
		if LooksLikeSecret(s) {
			return UnitProfile{}, errors.New("rejected: the Unit profile looks like it contains a secret; write names only, never values")
		}
	}
	if p.Concepts == nil {
		p.Concepts = []string{}
	}
	if p.Components == nil {
		p.Components = map[ComponentKey]string{}
	}
	return p, nil
}

// GlossaryTerm is a term and definition read from a Knowledge repository.
type GlossaryTerm struct {
	Term       string         `json:"term"`
	Definition string         `json:"definition"`
	Repository RepositoryName `json:"repository"`
}
