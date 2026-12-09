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
	"strings"

	"github.com/apoema/atlas/internal/config"
	"github.com/apoema/atlas/internal/core"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/mapwriter"
	"github.com/apoema/atlas/internal/scan"
)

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
		return scan.Run(rootAbs, wsAbs, log, scanDeps())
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
	}{Units: pendingUnits(m), Glossary: m.Glossary()}
	log.Info("enrich pending", "workspace", ws, "units", len(out.Units))
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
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
	glossary := m.Glossary()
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
