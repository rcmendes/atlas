package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/apoema/atlas/internal/adapters/cargo"
	"github.com/apoema/atlas/internal/adapters/codeowners"
	"github.com/apoema/atlas/internal/adapters/conventions"
	"github.com/apoema/atlas/internal/adapters/descriptor"
	"github.com/apoema/atlas/internal/adapters/docker"
	"github.com/apoema/atlas/internal/adapters/ghpr"
	"github.com/apoema/atlas/internal/adapters/gitrepo"
	"github.com/apoema/atlas/internal/adapters/glossary"
	"github.com/apoema/atlas/internal/adapters/gomod"
	"github.com/apoema/atlas/internal/adapters/httpuse"
	"github.com/apoema/atlas/internal/adapters/npm"
	"github.com/apoema/atlas/internal/adapters/openapi"
	"github.com/apoema/atlas/internal/adapters/pub"
	"github.com/apoema/atlas/internal/adapters/tauri"
	"github.com/apoema/atlas/internal/config"
	"github.com/apoema/atlas/internal/core"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/mapwriter"
	"github.com/apoema/atlas/internal/ports"
)

// extractors is a variable so tests can add a second Extractor.
var extractors = func() []ports.Extractor {
	xs := []ports.Extractor{cargo.Extractor{}, codeowners.Extractor{}, gomod.Extractor{}, pub.Extractor{}, npm.Extractor{}, openapi.Extractor{}, httpuse.Extractor{}, docker.Extractor{}, tauri.Extractor{}}
	sort.SliceStable(xs, func(i, j int) bool { return xs[i].Stage() < xs[j].Stage() })
	return xs
}

// pullRequests is a variable so tests can replace GitHub access with a fake; it errors when access is unavailable.
var pullRequests = func(name domain.RepositoryName) ([]ports.PullRequest, error) {
	return ghpr.Reader{}.MergedPullRequests(name)
}

// Run executes the CLI on the process's stdin and stdout and returns the exit code.
func Run(args []string, stderr io.Writer) int { return RunIO(args, os.Stdin, os.Stdout, stderr) }

// RunIO executes the CLI with explicit streams and returns the process exit code.
func RunIO(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if err := run(args, stdin, stdout, stderr); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

var (
	errUsage = errors.New("usage: atlas scan --root <dir> [--workspace <dir>]\n       atlas enrich pending [--workspace <dir>]\n       atlas enrich apply <unit> [--workspace <dir>] < profile.json\n       atlas install --map <url> --workspace <name>")
	errNoMap = errors.New("no Map found: run atlas scan first")
)

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	switch {
	case len(args) > 0 && args[0] == "install":
		return install(args[1:], stdout)
	case len(args) > 0 && args[0] == "scan":
		fs := flag.NewFlagSet("scan", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		root := fs.String("root", "", "folder holding a clone of each Repository")
		ws := fs.String("workspace", ".", "Workspace folder holding workspace.yaml")
		if err := fs.Parse(args[1:]); err != nil || *root == "" {
			return errUsage
		}
		rootAbs, _ := filepath.Abs(*root)
		wsAbs, _ := filepath.Abs(*ws)
		return scan(rootAbs, wsAbs, stderr)
	case len(args) > 1 && args[0] == "enrich" && (args[1] == "pending" || args[1] == "apply"):
		rest := args[2:]
		unit := ""
		if args[1] == "apply" {
			if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
				return errUsage
			}
			unit, rest = rest[0], rest[1:]
		}
		fs := flag.NewFlagSet("enrich", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		ws := fs.String("workspace", ".", "Workspace folder holding the Map")
		if err := fs.Parse(rest); err != nil || fs.NArg() > 0 {
			return errUsage
		}
		wsAbs, _ := filepath.Abs(*ws)
		if args[1] == "pending" {
			return enrichPending(wsAbs, stdout)
		}
		return enrichApply(wsAbs, domain.UnitKey(unit), stdin)
	}
	return errUsage
}

type pendingUnit struct {
	Key               domain.UnitKey         `json:"key"`
	DisplayName       string                 `json:"displayName"`
	Kind              domain.UnitKind        `json:"kind"`
	Repository        domain.RepositoryName  `json:"repository"`
	Path              string                 `json:"path"`
	Reason            string                 `json:"reason"`
	Owner             string                 `json:"owner,omitempty"`
	Domains           []string               `json:"domains"`
	Components        []domain.Component     `json:"components"`
	Interfaces        []domain.Interface     `json:"interfaces"`
	DependsOn         []core.DependsOn       `json:"dependsOn"`
	ExternalLibraries []core.ExternalLibrary `json:"externalLibraries"`
	Calls             []core.Call            `json:"calls"`
	PreviousProfile   *domain.UnitProfile    `json:"previousProfile,omitempty"`
}

// enrichPending lists Units whose Unit profile is missing or stale, with the context an agent needs.
func enrichPending(ws string, stdout io.Writer) error {
	m, ok := mapwriter.Read(ws)
	if !ok {
		return errNoMap
	}
	out := struct {
		Units    []pendingUnit         `json:"units"`
		Glossary []domain.GlossaryTerm `json:"glossary"`
	}{Units: []pendingUnit{}, Glossary: []domain.GlossaryTerm{}}
	for _, r := range m.Repositories {
		out.Glossary = append(out.Glossary, r.Glossary...)
	}
	for _, u := range m.Units {
		reason := core.ProfileProblem(u)
		if reason == "" {
			continue
		}
		pu := pendingUnit{Key: u.Key, DisplayName: u.DisplayName, Kind: u.Kind, Repository: u.Repository, Path: u.Path, Reason: reason,
			Owner: u.Owner, Domains: u.Domains, Components: u.Components, Interfaces: u.Interfaces, DependsOn: u.DependsOn,
			ExternalLibraries: u.ExternalLibraries, Calls: u.Calls}
		if pu.Domains == nil {
			pu.Domains = []string{}
		}
		if u.Profile != nil {
			pu.PreviousProfile = &u.Profile.UnitProfile
		}
		out.Units = append(out.Units, pu)
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// enrichApply validates a Unit profile read as JSON and stores it on the Unit.
func enrichApply(ws string, key domain.UnitKey, stdin io.Reader) error {
	m, ok := mapwriter.Read(ws)
	if !ok {
		return errNoMap
	}
	i := -1
	for j, u := range m.Units {
		if u.Key == key {
			i = j
		}
	}
	if i < 0 {
		return fmt.Errorf("unknown unit %q: not in the Map", key)
	}
	var p domain.UnitProfile
	dec := json.NewDecoder(stdin)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return fmt.Errorf("invalid unit profile JSON: %w", err)
	}
	if err := core.ApplyProfile(&m.Units[i], p); err != nil {
		return fmt.Errorf("invalid unit profile for %s: %w", key, err)
	}
	return mapwriter.Write(ws, m.Repositories, m.Units, m.History)
}

func scan(root, wsDir string, stderr io.Writer) error {
	cfg, err := config.Load(wsDir)
	if err != nil {
		return err
	}
	var facts []domain.UnitFact
	var repos []mapwriter.Repository
	var missing []string
	commits := map[domain.RepositoryName][]domain.Commit{}
	views := map[domain.RepositoryName]ports.RepositoryView{}
	viaPR, viaCommit := 0, 0
	for _, name := range cfg.Repositories {
		dir := filepath.Join(root, name.Folder())
		if _, err := os.Stat(dir); err != nil {
			missing = append(missing, string(name))
			continue
		}
		view, err := gitrepo.Open(dir, name)
		if err != nil {
			missing = append(missing, string(name))
			continue
		}
		desc, err := descriptor.Read(view)
		if err != nil {
			return err
		}
		views[name] = view
		repo := mapwriter.Repository{Name: name, DefaultBranch: view.DefaultBranch, SHA: view.SHA(), Knowledge: desc.Knowledge, Docs: rootDocs(view)}
		if desc.Knowledge {
			repo.Glossary = glossary.Read(view)
		}
		repos = append(repos, repo)
		facts = append(facts, desc.Facts...)
		if cfg.RequirementPattern != nil {
			if prs, err := pullRequests(name); err == nil {
				for _, pr := range prs {
					commits[name] = append(commits[name], domain.Commit{SHA: pr.MergeSHA, Message: pr.Body, Files: pr.Files, PR: pr.Number})
				}
				viaPR++
			} else {
				fmt.Fprintf(stderr, "%s: pull request history unavailable (%v); using commit messages, so its Requirement history is partial\n", name, err)
				cs, err := view.Commits()
				if err != nil {
					return err
				}
				commits[name] = cs
				viaCommit++
			}
		}
		xs := append(extractors(), conventions.Extractor{Rules: cfg.Conventions})
		sort.SliceStable(xs, func(i, j int) bool { return xs[i].Stage() < xs[j].Stage() })
		for _, x := range xs {
			fx, err := x.Extract(view, facts)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", name, x.Name(), err)
			}
			facts = append(facts, fx...)
		}
	}
	sort.Slice(repos, func(i, j int) bool { return repos[i].Name < repos[j].Name })
	units := core.MergeFacts(facts, core.Classifier{Prefixes: cfg.InternalPrefixes, Orgs: cfg.InternalOrgs})
	prev := mapwriter.ReadPrevious(wsDir)
	core.ApplyAliases(prev, units)
	for i := range units {
		if th, ok := views[units[i].Repository].(ports.TreeHasher); ok {
			units[i].TreeHash = th.TreeHash(units[i].Path)
		}
	}
	core.CarryProfiles(prev, units)
	var hist *mapwriter.History
	if cfg.RequirementPattern != nil {
		core.AttachRequirements(units, commits, cfg.RequirementPattern)
		hist = &mapwriter.History{Source: domain.CommitSource, Partial: viaCommit > 0}
		switch {
		case viaCommit == 0 && viaPR > 0:
			hist.Source = domain.PullRequestSource
		case viaPR > 0:
			hist.Source = domain.MixedSource
		}
	}
	if err := mapwriter.Write(wsDir, repos, units, hist); err != nil {
		return err
	}
	if len(missing) > 0 {
		return fmt.Errorf("repositories not found under %s: %s", root, strings.Join(missing, ", "))
	}
	return nil
}

func rootDocs(v ports.RepositoryView) []string {
	var docs []string
	for _, f := range []string{"AGENTS.md", "README.md"} {
		if _, ok := v.Read(f); ok {
			docs = append(docs, f)
		}
	}
	return docs
}
