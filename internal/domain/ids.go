package domain

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// UnitKey is a Repository's remote name plus the path inside it, e.g. acme/platform/libs/billing-client.
type UnitKey string

// UnitKeyFrom validates an existing key.
func UnitKeyFrom(s string) (UnitKey, error) {
	if s == "" || strings.ContainsAny(s, " \t\n") || strings.HasPrefix(s, "/") || strings.HasSuffix(s, "/") {
		return "", fmt.Errorf("invalid unit key %q", s)
	}
	return UnitKey(s), nil
}

// UnitKeyOf builds the key of the Unit at path (empty for the Repository root).
func UnitKeyOf(repo RepositoryName, path string) (UnitKey, error) {
	if path == "" {
		return UnitKeyFrom(string(repo))
	}
	return UnitKeyFrom(string(repo) + "/" + path)
}

// RepositoryName is a remote name such as acme/orders.
type RepositoryName string

var repoNameRe = regexp.MustCompile(`^[^/\s]+(/[^/\s]+)+$`)

// RepositoryNameFrom validates an owner/name string.
func RepositoryNameFrom(s string) (RepositoryName, error) {
	if !repoNameRe.MatchString(s) {
		return "", fmt.Errorf("invalid repository name %q: expected owner/name", s)
	}
	return RepositoryName(s), nil
}

var (
	schemeRe = regexp.MustCompile(`(?i)^[a-z+]+://[^/]+/`)
	scpRe    = regexp.MustCompile(`^[^@/]+@[^:]+:`)
)

// RepositoryNameOfRemote derives the name from a remote URL: git@github.com:acme/orders.git and
// https://github.com/acme/orders both give acme/orders.
func RepositoryNameOfRemote(url string) (RepositoryName, error) {
	s := strings.TrimSuffix(strings.TrimSpace(url), ".git")
	s = schemeRe.ReplaceAllString(s, "")
	s = scpRe.ReplaceAllString(s, "")
	n, err := RepositoryNameFrom(s)
	if err != nil {
		return "", fmt.Errorf("invalid remote URL %q: %w", url, err)
	}
	return n, nil
}

// Folder is where a clone is expected under --root: the last segment of the name.
func (n RepositoryName) Folder() string {
	s := string(n)
	return s[strings.LastIndex(s, "/")+1:]
}

// ComponentKey is a Unit's key plus the Component's path inside the Unit, e.g. acme/orders/crates/billing.
type ComponentKey string

// ComponentKeyOf builds the key of the Component at path (non-empty) inside unit.
func ComponentKeyOf(unit UnitKey, path string) (ComponentKey, error) {
	if path == "" {
		return "", fmt.Errorf("invalid component key: empty path in %s", unit)
	}
	k, err := UnitKeyFrom(string(unit) + "/" + path)
	return ComponentKey(k), err
}

// Host is a lower-case host name without scheme, port, credentials or path.
type Host string

var hostRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]*[a-z0-9])?$`)

// HostFrom validates and lower-cases a host name.
func HostFrom(s string) (Host, error) {
	h := strings.ToLower(s)
	if !hostRe.MatchString(h) {
		return "", fmt.Errorf("invalid host %q", s)
	}
	return Host(h), nil
}

// EnvVarName is an environment variable name such as BILLING_SERVICE_URL.
type EnvVarName string

var envVarRe = regexp.MustCompile(`^[A-Z][A-Z0-9]*(_[A-Z0-9]+)*$`)

// EnvVarNameFrom validates an env var name.
func EnvVarNameFrom(s string) (EnvVarName, error) {
	if !envVarRe.MatchString(s) {
		return "", fmt.Errorf("invalid env var name %q", s)
	}
	return EnvVarName(s), nil
}

// RequirementID is an ID such as REQ-12 matched by the workspace's ID pattern.
type RequirementID string

// RequirementIDFrom validates a matched ID.
func RequirementIDFrom(s string) (RequirementID, error) {
	if s == "" || strings.ContainsAny(s, " \t\n") {
		return "", fmt.Errorf("invalid requirement ID %q", s)
	}
	return RequirementID(s), nil
}

// PinnedContractKind is the Convention rule kind that reads a pinned contract from a file; it is the default.
const PinnedContractKind = "pinned-contract"

// ConventionRule maps the fields of files matching File (a glob on the file name) to a pinned contract use.
type ConventionRule struct {
	// Kind selects what the rule extracts; ConventionRuleOf and ConventionRuleOfKind set it.
	Kind string
	Name string
	File string
	// Provider, Tag and Asset name the document keys holding the provider Repository, release tag and contract asset.
	// A key is a top-level key, or a dotted path into nested objects such as contract.release.tag.
	Provider, Tag, Asset string
}

// ConventionRuleOf validates a rule of the default kind, PinnedContractKind.
func ConventionRuleOf(name, file, provider, tag, asset string) (ConventionRule, error) {
	return ConventionRuleOfKind("", name, file, provider, tag, asset)
}

// ConventionRuleOfKind validates a rule; an empty kind means PinnedContractKind.
func ConventionRuleOfKind(kind, name, file, provider, tag, asset string) (ConventionRule, error) {
	if kind == "" {
		kind = PinnedContractKind
	}
	if name == "" {
		return ConventionRule{}, fmt.Errorf("name is required")
	}
	if kind != PinnedContractKind {
		return ConventionRule{}, fmt.Errorf("rule %q: kind: unknown kind %q (use %s)", name, kind, PinnedContractKind)
	}
	if _, err := path.Match(file, ""); err != nil || file == "" {
		return ConventionRule{}, fmt.Errorf("file: invalid pattern %q", file)
	}
	if strings.HasPrefix(file, "/") || slices.Contains(strings.Split(file, "/"), "..") {
		return ConventionRule{}, fmt.Errorf("rule %q: file: pattern %q escapes the Repository", name, file)
	}
	for _, f := range [][2]string{{"provider", provider}, {"tag", tag}, {"asset", asset}} { // ordered so the error is stable
		if f[1] == "" {
			return ConventionRule{}, fmt.Errorf("fields.%s: name the file key that holds it", f[0])
		}
	}
	return ConventionRule{kind, name, file, provider, tag, asset}, nil
}
