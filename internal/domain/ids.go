package domain

import (
	"fmt"
	"net/url"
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

// GitOwner is a git host plus a namespace path, such as github.com/acme or gitlab.com/acme/platform. It covers
// every Repository under that path, subgroups included; the same namespace on two hosts is two owners.
type GitOwner string

var (
	urlRe     = regexp.MustCompile(`(?i)^[a-z+]+://([^/]+)/(.*)$`)
	scpHostRe = regexp.MustCompile(`^[^@/]+@([^:/]+):(.*)$`)
)

// GitOwnerOfRemote derives the owner of a remote URL: git@github.com:acme/x.git, https://github.com/acme/x and
// the bare github.com/acme/x all give github.com/acme. A bare form needs a dotted host as its first segment.
func GitOwnerOfRemote(url string) (GitOwner, error) {
	s := strings.TrimSuffix(strings.TrimSpace(url), ".git")
	var host, p string
	if m := urlRe.FindStringSubmatch(s); m != nil {
		host, p = m[1][strings.LastIndex(m[1], "@")+1:], m[2]
		if i := strings.LastIndex(host, ":"); i >= 0 {
			host = host[:i]
		}
	} else if m := scpHostRe.FindStringSubmatch(s); m != nil {
		host, p = m[1], m[2]
	} else if h, rest, ok := strings.Cut(s, "/"); ok && strings.Contains(h, ".") {
		host, p = h, rest
	}
	h, err := HostFrom(host)
	segs := strings.Split(p, "/")
	if err != nil || len(segs) < 2 || slices.Contains(segs, "") || strings.ContainsAny(p, " \t\n") {
		return "", fmt.Errorf("invalid remote URL %q: expected a host and owner/name", url)
	}
	return GitOwner(string(h) + "/" + strings.Join(segs[:len(segs)-1], "/")), nil
}

// GitOwnerFrom validates an owner written as a host plus a namespace path, such as github.com/acme; a
// trailing slash is dropped.
func GitOwnerFrom(s string) (GitOwner, error) {
	host, p, _ := strings.Cut(strings.TrimSuffix(strings.TrimSpace(s), "/"), "/")
	h, err := HostFrom(host)
	if err != nil || p == "" || slices.Contains(strings.Split(p, "/"), "") || strings.ContainsAny(p, " \t\n") {
		return "", fmt.Errorf("invalid Git owner %q: expected a host and a namespace path, such as github.com/acme", s)
	}
	return GitOwner(string(h) + "/" + p), nil
}

// Covers reports whether other is o itself or one of its subgroups, matching whole path segments only:
// github.com/acme covers github.com/acme/platform but not github.com/acme-labs.
func (o GitOwner) Covers(other GitOwner) bool {
	return other == o || strings.HasPrefix(string(other), string(o)+"/")
}

// Host is the owner's git host, such as github.com.
func (o GitOwner) Host() string {
	h, _, _ := strings.Cut(string(o), "/")
	return h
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
	// Read and Write name the document keys holding the list of Topics a Unit reads and the list it writes;
	// they are set on TopicACLKind rules only. Either may be empty when the files have only one list.
	Read, Write string
	// Element is the XML element path holding the provider name; it is set on GraphQLPluginKind rules only.
	Element string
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
		return ConventionRule{}, fmt.Errorf("rule %q: kind: unknown kind %q (use %s, %s or %s)", name, kind, PinnedContractKind, TopicACLKind, GraphQLPluginKind)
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
	return ConventionRule{Kind: kind, Name: name, File: file, Provider: provider, Tag: tag, Asset: asset}, nil
}

// TopicACLKind is the Convention rule kind for per-service Topic ACL files: the file path names the Unit and
// two lists in the file name the Topics it reads and writes.
const TopicACLKind = "topic-acl"

// UnitPlaceholder stands for the Unit name in the file pattern of a TopicACLKind rule.
const UnitPlaceholder = "{unit}"

// TopicACLRuleOf validates a TopicACLKind rule. file is a Repository-relative path pattern holding exactly one
// UnitPlaceholder; `*` matches inside one path segment. read and write are the file keys of the two Topic lists.
func TopicACLRuleOf(name, file, read, write string) (ConventionRule, error) {
	if name == "" {
		return ConventionRule{}, fmt.Errorf("name is required")
	}
	if file == "" || strings.Count(file, UnitPlaceholder) != 1 {
		return ConventionRule{}, fmt.Errorf("rule %q: file: pattern %q must hold exactly one %s", name, file, UnitPlaceholder)
	}
	if strings.ContainsAny(file, `[?\`) {
		return ConventionRule{}, fmt.Errorf("rule %q: file: pattern %q may use only * besides %s", name, file, UnitPlaceholder)
	}
	if strings.HasPrefix(file, "/") || slices.Contains(strings.Split(file, "/"), "..") {
		return ConventionRule{}, fmt.Errorf("rule %q: file: pattern %q escapes the Repository", name, file)
	}
	if read == "" && write == "" {
		return ConventionRule{}, fmt.Errorf("rule %q: fields: name the file key of the read list, the write list, or both", name)
	}
	return ConventionRule{Kind: TopicACLKind, Name: name, File: file, Read: read, Write: write}, nil
}

// UnitPathMatcher returns a function that matches a Repository-relative file path against a TopicACLKind rule's
// pattern and returns what the UnitPlaceholder matched. It matches nothing on any other rule.
func (r ConventionRule) UnitPathMatcher() func(file string) (string, bool) {
	before, after, ok := strings.Cut(r.File, UnitPlaceholder)
	if r.Kind != TopicACLKind || !ok {
		return func(string) (string, bool) { return "", false }
	}
	glob := func(s string) string { return strings.ReplaceAll(regexp.QuoteMeta(s), `\*`, `[^/]*`) }
	re := regexp.MustCompile("^" + glob(before) + "([^/]+?)" + glob(after) + "$") // the pattern was validated, so this compiles
	return func(file string) (string, bool) {
		m := re.FindStringSubmatch(file)
		if m == nil {
			return "", false
		}
		return m[1], true
	}
}

// GraphQLPluginKind is the Convention rule kind for a build-plugin manifest element that names a GraphQL provider:
// each matching element becomes a use of that GraphQL Interface.
const GraphQLPluginKind = "graphql-plugin"

// GraphQLPluginRuleOf validates a GraphQLPluginKind rule. file is a glob on the manifest's file name, such as
// pom.xml; element is a slash-separated path of element names, matched against the end of each element's path
// from the root, such as plugin/configuration/schemaProvider. Neither may reach outside the Repository.
func GraphQLPluginRuleOf(name, file, element string) (ConventionRule, error) {
	if name == "" {
		return ConventionRule{}, fmt.Errorf("name is required")
	}
	if _, err := path.Match(file, ""); err != nil || file == "" {
		return ConventionRule{}, fmt.Errorf("rule %q: file: invalid pattern %q", name, file)
	}
	if strings.HasPrefix(file, "/") || slices.Contains(strings.Split(file, "/"), "..") {
		return ConventionRule{}, fmt.Errorf("rule %q: file: pattern %q escapes the Repository", name, file)
	}
	if strings.HasPrefix(element, "/") || slices.Contains(strings.Split(element, "/"), "..") {
		return ConventionRule{}, fmt.Errorf("rule %q: fields.element: path %q escapes the Repository", name, element)
	}
	if slices.Contains(strings.Split(element, "/"), "") {
		return ConventionRule{}, fmt.Errorf("rule %q: fields.element: name the element path that holds the provider, such as plugin/configuration/provider", name)
	}
	return ConventionRule{Kind: GraphQLPluginKind, Name: name, File: file, Element: element}, nil
}

// RemoteIdentity canonicalises a git remote enough to compare the same repository across
// SSH and HTTPS spellings while still distinguishing the same owner/name on different hosts.
// It never keeps user-info, so the result is safe to log even when the remote carries credentials.
func RemoteIdentity(raw string) string {
	s := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(raw), ".git"), "/")
	// User-info may hold credentials that do not parse as a URL, so it is cut off as text first: everything
	// after the scheme up to the last "@".
	// shortcut: an "@" in the path (no git host allows one in owner or name) also cuts the host; parse the
	// authority by hand if such remotes appear.
	scheme, rest, ok := strings.Cut(s, "://")
	if !ok {
		scheme, rest = "", s
	} else {
		scheme += "://"
	}
	if at := strings.LastIndex(rest, "@"); at >= 0 {
		s = scheme + rest[at+1:]
	}
	if u, err := url.Parse(s); err == nil && u.Scheme != "" && u.Host != "" {
		return strings.ToLower(u.Host) + "/" + strings.Trim(u.Path, "/")
	}
	if colon := strings.Index(s, ":"); colon > 0 && !strings.Contains(s[:colon], "/") {
		return strings.ToLower(s[:colon]) + "/" + strings.Trim(s[colon+1:], "/")
	}
	return s
}
