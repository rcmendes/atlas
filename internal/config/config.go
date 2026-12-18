package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
)

// Workspace and Enrichment live in core so use cases can depend on them without importing this adapter.
type (
	Workspace  = core.Workspace
	Enrichment = core.Enrichment
)

// Load reads and validates <dir>/workspace.yaml; errors are user-readable.
func Load(dir string) (Workspace, error) {
	file := filepath.Join(dir, "workspace.yaml")
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		if st, statErr := os.Stat(dir); statErr != nil || !st.IsDir() {
			return Workspace{}, fmt.Errorf("workspace folder %s does not exist: check the Workspace name or the -C folder", dir)
		}
		return Workspace{}, fmt.Errorf("workspace.yaml not found in %s: create the Workspace with `atlas setup <folder of clones>`, or `atlas setup <repository>` for an In-Repository Map", dir)
	} else if err != nil {
		return Workspace{}, err
	}
	var doc struct {
		Profiles []struct {
			Name string `yaml:"name"`
			Core []struct {
				URL       string `yaml:"url"`
				Knowledge bool   `yaml:"knowledge"`
			} `yaml:"core"`
			Owners   []string `yaml:"owners"`
			Prefixes []string `yaml:"prefixes"`
			Excluded struct {
				Owners       []string `yaml:"owners"`
				Repositories []string `yaml:"repositories"`
			} `yaml:"excluded"`
		} `yaml:"profiles"`
		Repositories []string `yaml:"repositories"`
		Knowledge    []string `yaml:"knowledge"`
		Internal     struct {
			Prefixes []string `yaml:"prefixes"`
			GitOrgs  []string `yaml:"git_orgs"`
		} `yaml:"internal"`
		Requirements struct {
			Pattern string `yaml:"pattern"`
			URL     string `yaml:"url"`
		} `yaml:"requirements"`
		Enrichment struct {
			Provider  string `yaml:"provider"`
			Model     string `yaml:"model"`
			APIKeyEnv string `yaml:"api_key_env"`
		} `yaml:"enrichment"`
		Exclude []string `yaml:"exclude"`
		// Extractors holds each Extractor's settings by its name; the scan validates the names and keys.
		Extractors  map[string]map[string]any `yaml:"extractors"`
		Conventions []struct {
			Name   string `yaml:"name"`
			Kind   string `yaml:"kind"`
			File   string `yaml:"file"`
			Fields struct {
				Provider string `yaml:"provider"`
				Tag      string `yaml:"tag"`
				Asset    string `yaml:"asset"`
				Read     string `yaml:"read"`
				Write    string `yaml:"write"`
				Element  string `yaml:"element"`
			} `yaml:"fields"`
		} `yaml:"conventions"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return Workspace{}, fmt.Errorf("invalid workspace.yaml: %w", err)
	}
	w := Workspace{InternalPrefixes: doc.Internal.Prefixes, InternalOrgs: doc.Internal.GitOrgs}
	if p := doc.Requirements.Pattern; p != "" {
		re, err := regexp.Compile(p)
		if err != nil {
			return Workspace{}, fmt.Errorf("invalid workspace.yaml: requirements.pattern: %w", err)
		}
		w.RequirementPattern = re
	}
	if u := strings.TrimSpace(doc.Requirements.URL); u != "" {
		p, err := url.Parse(u)
		if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" || strings.Count(u, "{id}") != 1 {
			return Workspace{}, fmt.Errorf("invalid workspace.yaml: requirements.url: %q must be an http(s) URL with exactly one {id}", u)
		}
		w.RequirementURL = u
	}
	// Every key is optional: Enrichment.Effective fills in the provider, model and key variable.
	if e := doc.Enrichment; e.Provider != "" && e.Provider != "anthropic" {
		return Workspace{}, fmt.Errorf("invalid workspace.yaml: enrichment.provider: %q is not supported (use anthropic)", e.Provider)
	}
	e := doc.Enrichment
	w.Enrichment = Enrichment{Provider: e.Provider, Model: strings.TrimSpace(e.Model), APIKeyEnv: e.APIKeyEnv}
	w.ExtractorSettings = doc.Extractors
	for i, p := range doc.Exclude {
		p = strings.TrimPrefix(strings.TrimSuffix(strings.TrimSpace(p), "/"), "./")
		if p == "" || strings.HasPrefix(p, "/") || slices.Contains(strings.Split(p, "/"), "..") {
			return Workspace{}, fmt.Errorf("invalid workspace.yaml: exclude[%d]: %q is not a Repository-relative path", i, doc.Exclude[i])
		}
		if _, err := path.Match(p, ""); err != nil {
			return Workspace{}, fmt.Errorf("invalid workspace.yaml: exclude[%d]: %w", i, err)
		}
		w.Exclude = append(w.Exclude, p)
	}
	for i, c := range doc.Conventions {
		var r domain.ConventionRule
		var err error
		switch c.Kind {
		case domain.TopicACLKind:
			r, err = domain.TopicACLRuleOf(c.Name, c.File, c.Fields.Read, c.Fields.Write)
		case domain.GraphQLPluginKind:
			r, err = domain.GraphQLPluginRuleOf(c.Name, c.File, c.Fields.Element)
		default:
			r, err = domain.ConventionRuleOfKind(c.Kind, c.Name, c.File, c.Fields.Provider, c.Fields.Tag, c.Fields.Asset)
		}
		if err != nil {
			return Workspace{}, fmt.Errorf("invalid workspace.yaml: conventions[%d]: %w", i, err)
		}
		w.Conventions = append(w.Conventions, r)
	}
	for i, u := range doc.Repositories {
		if _, err := addRepository(&w, fmt.Sprintf("repositories[%d]", i), u, false); err != nil {
			return Workspace{}, err
		}
	}
	for i, dp := range doc.Profiles {
		if _, dup := w.WorkspaceProfile(dp.Name); dup {
			return Workspace{}, fmt.Errorf("invalid workspace.yaml: profiles[%d]: the Workspace profile name %q is used twice; give each profile its own name", i, dp.Name)
		}
		p := core.WorkspaceProfile{Name: dp.Name, Prefixes: dp.Prefixes}
		for j, c := range dp.Core {
			n, err := addRepository(&w, fmt.Sprintf("profiles[%d].core[%d]", i, j), c.URL, true)
			if err != nil {
				return Workspace{}, err
			}
			if !slices.Contains(p.Repositories, n) {
				p.Repositories = append(p.Repositories, n)
				p.RemoteURLs = append(p.RemoteURLs, strings.TrimSpace(c.URL))
			}
			if c.Knowledge && !slices.Contains(w.Knowledge, n) {
				w.Knowledge = append(w.Knowledge, n)
			}
		}
		for j, o := range dp.Owners {
			owner, err := domain.GitOwnerFrom(o)
			if err != nil {
				return Workspace{}, fmt.Errorf("invalid workspace.yaml: profiles[%d].owners[%d]: %w", i, j, err)
			}
			p.Owners = append(p.Owners, owner)
		}
		for j, o := range dp.Excluded.Owners {
			owner, err := domain.GitOwnerFrom(o)
			if err != nil {
				return Workspace{}, fmt.Errorf("invalid workspace.yaml: profiles[%d].excluded.owners[%d]: %w", i, j, err)
			}
			p.ExcludedOwners = append(p.ExcludedOwners, owner)
		}
		for j, g := range dp.Excluded.Repositories {
			g = strings.TrimSpace(g)
			if _, err := path.Match(g, ""); err != nil || g == "" {
				return Workspace{}, fmt.Errorf("invalid workspace.yaml: profiles[%d].excluded.repositories[%d]: %q is not a valid name glob, such as github.com/acme/*-sandbox", i, j, dp.Excluded.Repositories[j])
			}
			p.ExcludedRepositories = append(p.ExcludedRepositories, g)
		}
		w.Profiles = append(w.Profiles, p)
	}
	// A Core Repository under any profile's exclusion is a contradiction; refuse it rather than pick a side.
	for i, p := range w.Profiles {
		for j, u := range p.RemoteURLs {
			if e, ok := w.Exclusion(u); ok {
				return Workspace{}, fmt.Errorf("invalid workspace.yaml: profiles[%d].core: Core Repository %s of Workspace profile %q is under the %s; remove one of them", i, p.Repositories[j], p.Name, e)
			}
		}
	}
	if len(w.Repositories) == 0 && len(doc.Profiles) == 0 {
		return Workspace{}, errors.New("invalid workspace.yaml: profiles: list at least one Workspace profile with its Core Repositories under core")
	}
	if len(w.Repositories) == 0 {
		return Workspace{}, errors.New("invalid workspace.yaml: profiles: list at least one Core Repository under core")
	}
	for i, u := range doc.Knowledge {
		if err := checkRemote(fmt.Sprintf("knowledge[%d]", i), u); err != nil {
			return Workspace{}, err
		}
		n, err := domain.RepositoryNameOfRemote(u)
		if err != nil {
			return Workspace{}, fmt.Errorf("invalid workspace.yaml: knowledge[%d]: %s", i, strings.TrimPrefix(err.Error(), "invalid remote URL "))
		}
		if !slices.Contains(w.Repositories, n) {
			return Workspace{}, fmt.Errorf("invalid workspace.yaml: knowledge[%d]: %s is not listed under repositories", i, u)
		}
		w.Knowledge = append(w.Knowledge, n)
	}
	return w, nil
}

// remoteOwner is the Git owner of a remote URL, or empty for a form with no host such as file://, so the SSH
// and HTTPS forms of one remote compare equal.
func remoteOwner(url string) domain.GitOwner {
	o, err := domain.GitOwnerOfRemote(url)
	if err != nil {
		return ""
	}
	return o
}

// addRepository adds the remote at the key named by label to the Workspace's Repositories. A Repository already
// listed is skipped when listedTwice is allowed, as a profile may list one another profile lists; two different
// Repositories that share a folder under --root are refused.
func addRepository(w *Workspace, label, url string, listedTwice bool) (domain.RepositoryName, error) {
	if err := checkRemote(label, url); err != nil {
		return "", err
	}
	n, err := domain.RepositoryNameOfRemote(url)
	if err != nil {
		return "", fmt.Errorf("invalid workspace.yaml: %s: %s", label, strings.TrimPrefix(err.Error(), "invalid remote URL "))
	}
	for i, o := range w.Repositories {
		if listedTwice && o == n && remoteOwner(w.RemoteURLs[i]) == remoteOwner(url) {
			return n, nil
		}
		if o.Folder() == n.Folder() {
			return "", fmt.Errorf("invalid workspace.yaml: %s: %s and %s map to the same folder %q under --root", label, o, n, n.Folder())
		}
	}
	w.Repositories = append(w.Repositories, n)
	w.RemoteURLs = append(w.RemoteURLs, strings.TrimSpace(url))
	return n, nil
}

// checkRemote refuses a remote URL that git could read as an option, or that carries a password or token in its
// user part. Any user part on an http(s) URL is refused, as a token alone is a credential there; SSH keeps its
// plain user such as git@. The error never repeats the URL, so a credential is not printed.
func checkRemote(label, url string) error {
	u := strings.TrimSpace(url)
	if strings.HasPrefix(u, "-") {
		return fmt.Errorf("invalid workspace.yaml: %s: the remote URL starts with -, which git would read as an option", label)
	}
	scheme, rest, ok := strings.Cut(u, "://")
	if ok {
		u = rest
	}
	web := ok && (strings.EqualFold(scheme, "https") || strings.EqualFold(scheme, "http"))
	authority, _, _ := strings.Cut(u, "/")
	i := strings.LastIndex(authority, "@")
	if i < 0 {
		return nil
	}
	if user := authority[:i]; web || strings.Contains(user, ":") || domain.LooksLikeSecret(user) {
		return fmt.Errorf("invalid workspace.yaml: %s: the remote URL carries credentials; remove them and leave authentication to git", label)
	}
	return nil
}
