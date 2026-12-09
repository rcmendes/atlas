package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/apoema/atlas/internal/adapters/anthropic"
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
var pullRequests = func(name domain.RepositoryName, base string) ([]ports.PullRequest, error) {
	return ghpr.Reader{}.MergedPullRequests(name, base)
}

// Run executes the CLI on the process's stdin and stdout and returns the exit code.
func Run(args []string, stderr io.Writer) int { return RunIO(args, os.Stdin, os.Stdout, stderr) }

// RunIO executes the CLI with explicit streams and returns the process exit code.
func RunIO(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	log := slog.New(slog.NewTextHandler(stderr, nil))
	if err := run(args, stdin, stdout, log); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

var (
	errUsage = errors.New("usage: atlas scan --root <dir> [--workspace <dir>]\n       atlas repos [--workspace <dir>]\n       atlas enrich pending [--workspace <dir>]\n       atlas enrich apply <unit> [--workspace <dir>] < profile.json\n       atlas enrich run [--workspace <dir>]\n       atlas install --map <url> --workspace <name>")
	errNoMap = errors.New("no Map found: run atlas scan first")
)

func run(args []string, stdin io.Reader, stdout io.Writer, log *slog.Logger) error {
	switch {
	case len(args) > 0 && args[0] == "install":
		return install(args[1:], stdout, log)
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
		return scan(rootAbs, wsAbs, log)
	case len(args) > 0 && args[0] == "repos":
		fs := flag.NewFlagSet("repos", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		ws := fs.String("workspace", ".", "Workspace folder holding workspace.yaml")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 {
			return errUsage
		}
		wsAbs, _ := filepath.Abs(*ws)
		return listRepos(wsAbs, stdout)
	case len(args) > 0 && args[0] == "benchmark":
		return benchmark(args[1:], stdout)
	case len(args) > 1 && args[0] == "enrich" && (args[1] == "pending" || args[1] == "apply" || args[1] == "run"):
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
		switch args[1] {
		case "pending":
			return enrichPending(wsAbs, stdout, log)
		case "run":
			return enrichRun(context.Background(), wsAbs, stdout, log)
		}
		return enrichApply(wsAbs, domain.UnitKey(unit), stdin, log)
	}
	return errUsage
}

// listRepos prints the remote URL of each Repository in the Workspace, one per line, for scripts that clone them.
func listRepos(ws string, stdout io.Writer) error {
	cfg, err := config.Load(ws)
	if err != nil {
		return err
	}
	for _, u := range cfg.RemoteURLs {
		fmt.Fprintln(stdout, u)
	}
	return nil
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
func enrichPending(ws string, stdout io.Writer, log *slog.Logger) error {
	m, ok := mapwriter.Read(ws)
	if !ok {
		return errNoMap
	}
	out := struct {
		Units    []pendingUnit         `json:"units"`
		Glossary []domain.GlossaryTerm `json:"glossary"`
	}{Units: pendingUnits(m), Glossary: glossaryOf(m)}
	log.Info("enrich pending", "workspace", ws, "units", len(out.Units))
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func glossaryOf(m mapwriter.Map) []domain.GlossaryTerm {
	terms := []domain.GlossaryTerm{}
	for _, r := range m.Repositories {
		terms = append(terms, r.Glossary...)
	}
	return terms
}

// pendingUnits lists the Units whose Unit profile is missing or stale.
func pendingUnits(m mapwriter.Map) []pendingUnit {
	units := []pendingUnit{}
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
		units = append(units, pu)
	}
	return units
}

// enrichApply validates a Unit profile read as JSON and stores it on the Unit.
func enrichApply(ws string, key domain.UnitKey, stdin io.Reader, log *slog.Logger) error {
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
	if err := applyProfileJSON(&m.Units[i], stdin); err != nil {
		return err
	}
	if err := mapwriter.Write(ws, m.Repositories, m.Units, m.History); err != nil {
		return err
	}
	log.Info("unit profile applied", "unit", key, "workspace", ws)
	return nil
}

// applyProfileJSON is the one validated path into a Unit profile: strict schema, Component sections, secret checks.
func applyProfileJSON(u *core.MapUnit, in io.Reader) error {
	var p domain.UnitProfile
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return fmt.Errorf("invalid unit profile JSON: %w", err)
	}
	if err := core.ApplyProfile(u, p); err != nil {
		return fmt.Errorf("invalid unit profile for %s: %w", u.Key, err)
	}
	return nil
}

// newProvider is a variable so tests can supply a fake provider; the API key comes from the environment.
var newProvider = func(e config.Enrichment) (ports.ProfileProvider, error) {
	if e.Provider == "" {
		return nil, errors.New("no enrichment provider: set enrichment.provider and enrichment.model in workspace.yaml")
	}
	key := os.Getenv(e.APIKeyEnv)
	if key == "" {
		return nil, fmt.Errorf("environment variable %s is not set", e.APIKeyEnv)
	}
	return anthropic.Of(e.Model, key, "")
}

// enrichRun writes missing and stale Unit profiles through the configured provider, one Unit at a time.
func enrichRun(ctx context.Context, ws string, stdout io.Writer, log *slog.Logger) error {
	cfg, err := config.Load(ws)
	if err != nil {
		return err
	}
	provider, err := newProvider(cfg.Enrichment)
	if err != nil {
		return err
	}
	m, ok := mapwriter.Read(ws)
	if !ok {
		return errNoMap
	}
	glossary := glossaryOf(m)
	pending := pendingUnits(m)
	log.Info("enrich run started", "workspace", ws, "pending", len(pending))
	var failed []string
	wrote := 0
	for _, pu := range pending {
		in, _ := json.Marshal(struct {
			pendingUnit
			Glossary []domain.GlossaryTerm `json:"glossary"`
		}{pu, glossary})
		raw, err := provider.Profile(ctx, in)
		if err == nil {
			for i := range m.Units {
				if m.Units[i].Key == pu.Key {
					err = applyProfileJSON(&m.Units[i], bytes.NewReader(raw))
				}
			}
		}
		if err != nil {
			log.Warn("unit enrichment failed", "unit", pu.Key, "error", err)
			failed = append(failed, fmt.Sprintf("%s: %v", pu.Key, err))
			continue
		}
		wrote++
		fmt.Fprintln(stdout, "enriched", pu.Key)
		log.Info("unit enriched", "unit", pu.Key)
	}
	if wrote > 0 {
		if err := mapwriter.Write(ws, m.Repositories, m.Units, m.History); err != nil {
			return err
		}
	}
	log.Info("enrich run finished", "enriched", wrote, "failed", len(failed))
	if len(failed) > 0 {
		return fmt.Errorf("%d unit(s) not enriched:\n%s", len(failed), strings.Join(failed, "\n"))
	}
	return nil
}

func scan(root, wsDir string, log *slog.Logger) error {
	cfg, err := config.Load(wsDir)
	if err != nil {
		return err
	}
	log.Info("scan started", "root", root, "workspace", wsDir)
	var facts []domain.UnitFact
	var repos []mapwriter.Repository
	var problems []string
	commits := map[domain.RepositoryName][]domain.Commit{}
	views := map[domain.RepositoryName]ports.RepositoryView{}
	viaPR, viaCommit := 0, 0
	for _, name := range cfg.Repositories {
		dir := filepath.Join(root, name.Folder())
		if _, err := os.Stat(dir); err != nil {
			problems = append(problems, fmt.Sprintf("%s: no clone found under %s", name, root))
			continue
		}
		view, err := gitrepo.Open(dir, name)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		desc, err := descriptor.Read(view)
		if err != nil {
			return err
		}
		views[name] = view
		knowledge := desc.Knowledge || slices.Contains(cfg.Knowledge, name)
		repo := mapwriter.Repository{Name: name, DefaultBranch: view.DefaultBranch, SHA: view.SHA(), Knowledge: knowledge, Docs: rootDocs(view)}
		if knowledge {
			repo.Glossary = glossary.Read(view)
		}
		repos = append(repos, repo)
		facts = append(facts, desc.Facts...)
		if cfg.RequirementPattern != nil {
			// Pull request titles and bodies are read when GitHub access works; default-branch commit
			// messages are always read too, so IDs cited only by direct pushes are not lost.
			if prs, err := pullRequests(name, view.DefaultBranch); err == nil {
				for _, pr := range prs {
					commits[name] = append(commits[name], domain.Commit{SHA: pr.MergeSHA, Message: pr.Title + "\n" + pr.Body, Files: pr.Files, PR: pr.Number})
				}
				viaPR++
			} else {
				log.Warn("pull request history unavailable; using commit messages, so its Requirement history is partial", "repository", name, "error", err)
				viaCommit++
			}
			cs, err := view.Commits()
			if err != nil {
				return err
			}
			commits[name] = append(commits[name], cs...)
		}
		xs := append(extractors(), conventions.Extractor{Rules: cfg.Conventions})
		sort.SliceStable(xs, func(i, j int) bool { return xs[i].Stage() < xs[j].Stage() })
		filtered := ports.Filtered(view, cfg.Exclude)
		for _, x := range xs {
			fx, err := x.Extract(filtered, facts)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", name, x.Name(), err)
			}
			facts = append(facts, fx...)
		}
	}
	// A partial Map would overwrite the last good one and drop profiles, so write nothing.
	if len(problems) > 0 {
		for _, p := range problems {
			log.Warn("repository could not be opened", "problem", p)
		}
		return fmt.Errorf("%d repositories could not be opened; Map left unchanged", len(problems))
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
		hist = &mapwriter.History{Source: requirementSource(units, viaPR, viaCommit), Partial: viaCommit > 0}
	}
	if err := mapwriter.Write(wsDir, repos, units, hist); err != nil {
		return err
	}
	log.Info("scan completed", "repositories", len(repos), "units", len(units))
	return nil
}

// requirementSource reports where the attached Requirement entries came from. Pull request and commit
// citations now mix inside one Repository, so mixed means both kinds appear; with no citations it falls
// back to which readers ran (pull request access adds commit messages on top of pull requests).
func requirementSource(units []core.MapUnit, viaPR, viaCommit int) domain.RequirementSource {
	sawCommit, sawPR := false, false
	for _, u := range units {
		for _, r := range u.Requirements {
			sawCommit = sawCommit || r.Source == domain.CommitSource
			sawPR = sawPR || r.Source == domain.PullRequestSource
		}
		for _, c := range u.Components {
			for _, r := range c.Requirements {
				sawCommit = sawCommit || r.Source == domain.CommitSource
				sawPR = sawPR || r.Source == domain.PullRequestSource
			}
		}
	}
	switch {
	case sawCommit && sawPR:
		return domain.MixedSource
	case sawPR:
		return domain.PullRequestSource
	case sawCommit:
		return domain.CommitSource
	case viaCommit > 0:
		return domain.CommitSource
	default:
		return domain.MixedSource
	}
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
