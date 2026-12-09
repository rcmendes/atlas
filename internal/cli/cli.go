package cli

import (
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

// Run executes the CLI and returns the process exit code.
func Run(args []string, stderr io.Writer) int {
	if err := run(args, stderr); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

var errUsage = errors.New("usage: atlas scan --root <dir> [--workspace <dir>]")

func run(args []string, stderr io.Writer) error {
	if len(args) == 0 || args[0] != "scan" {
		return errUsage
	}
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
		repos = append(repos, mapwriter.Repository{Name: name, DefaultBranch: view.DefaultBranch, SHA: view.SHA(), Knowledge: desc.Knowledge, Docs: rootDocs(view)})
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
	core.ApplyAliases(mapwriter.ReadPrevious(wsDir), units)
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
