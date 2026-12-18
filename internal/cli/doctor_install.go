package cli

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rcmendes/atlas/internal/adapters/harness"
	"github.com/rcmendes/atlas/internal/buildinfo"
	"github.com/rcmendes/atlas/internal/config"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/maprepo"
	"github.com/rcmendes/atlas/internal/mapwriter"
)

// installChecks runs every check: the machine (binary, git, gh), each harness's installed
// files, and each Workspace and its Map.
func installChecks(env pathEnv, wsDirs []string) []checkResult {
	v, _ := buildinfo.Resolve()
	out := []checkResult{
		{name: "version", ok: true, detail: "atlas " + v},
		pathCheck(env),
		toolCheck("git", []string{"--version"}, "install git (https://git-scm.com) and open a new shell", false),
		toolCheck("gh", []string{"auth", "status"}, "run `gh auth login`; pull request history needs it", true),
	}
	out = append(out, harnessChecks(env.home)...)
	out = append(out, legacyFolderChecks(env.home)...)
	out = append(out, registryChecks(env.home)...)
	if len(wsDirs) == 0 {
		return append(out, checkResult{name: "Workspace", fix: "no Workspace in ~/.atlas/workspaces.yaml has its Map folder on this machine; run `atlas setup <root>`, or `atlas join <url|dir>` for a Map kept elsewhere"})
	}
	for _, dir := range wsDirs {
		out = append(out, workspaceChecks(dir)...)
	}
	return out
}

func toolCheck(name string, args []string, fix string, warn bool) checkResult {
	res := checkResult{name: name, fix: fix, warn: warn}
	if runCmd(name, args...) == nil {
		res.ok, res.detail = true, "available"
	}
	return res
}

// registryChecks verifies every Workspace registered in ~/.atlas/workspaces.yaml. A URL home
// is checked on the remote itself, not only in the local cache: the remote must resolve and
// contain the configured Workspace folder (the repository root for a dedicated Map, or the
// --path folder for a multi-Workspace or in-Repository Map).
func registryChecks(home string) []checkResult {
	file := filepath.Join(home, ".atlas", "workspaces.yaml")
	raw, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return []checkResult{{name: "registered Workspaces", fix: "cannot read " + file + ": " + err.Error()}}
	}
	var reg registry
	if err := yaml.Unmarshal(raw, &reg); err != nil {
		return []checkResult{{name: "registered Workspaces", fix: "invalid " + file + ": " + err.Error()}}
	}
	out := make([]checkResult, 0, len(reg.Workspaces))
	for _, e := range reg.Workspaces {
		name := "registered Workspace " + e.Name
		res := checkResult{name: name}
		if e.Name == "" || e.Home == "" || e.Path == "" || filepath.IsAbs(e.Path) || strings.HasPrefix(path.Clean(e.Path), "..") {
			res.fix = fmt.Sprintf("%s has an invalid entry in %s; remove it and join the Map again with `atlas join <url|dir>`", e.Name, file)
			out = append(out, res)
			continue
		}
		if filepath.IsAbs(e.Home) {
			wsFile := filepath.Join(e.Home, filepath.FromSlash(e.Path), "workspace.yaml")
			if _, err := os.Stat(wsFile); err != nil {
				res.fix = fmt.Sprintf("local Map home %s does not contain the Workspace folder at path %s (missing workspace.yaml); restore it, or join the right Map with `atlas join <url|dir>`", e.Home, e.Path)
			} else {
				res.ok = true
				res.detail = "local Map home contains path " + e.Path
			}
			out = append(out, res)
			continue
		}
		// The clone the skill pulls must come from the listed home, or agents read another Map.
		if clone := e.mapFolder(home); maprepo.IsRepo(clone) && maprepo.RemoteURL(clone) != "" && !sameHome(maprepo.RemoteURL(clone), e.Home) {
			res.fix = fmt.Sprintf("%s is listed with Map home %s, but its Map folder %s pulls from %s; fix the folder's origin, or remove the entry and run `atlas join %s`", e.Name, e.Home, clone, maprepo.RemoteURL(clone), maprepo.RemoteURL(clone))
			out = append(out, res)
			continue
		}
		if runCmd("git", "ls-remote", e.Home) != nil {
			res.fix = fmt.Sprintf("Map URL %s does not resolve; correct it in %s, or remove the entry and run `atlas join <url>`", e.Home, file)
			out = append(out, res)
			continue
		}
		if missing := remoteWorkspaceFolderProblem(e.Home, e.Path); missing != "" {
			res.fix = fmt.Sprintf("remote Map home %s does not contain the Workspace folder at path %s (%s); restore it, or join the right Map with `atlas join <url|dir>`", e.Home, e.Path, missing)
		} else {
			res.ok = true
			res.detail = "remote Map home resolves and contains path " + e.Path
		}
		out = append(out, res)
	}
	return out
}

// remoteWorkspaceFolderProblem clones a remote Map home shallowly into a temporary folder and
// reports why the configured Workspace folder is absent. The clone goes through runCmd, so it
// is time-boxed like every other external check and is a local fixture in tests.
func remoteWorkspaceFolderProblem(home, wsPath string) string {
	tmp, err := os.MkdirTemp("", "atlas-doctor-map-*")
	if err != nil {
		return "cannot create a temporary clone folder: " + err.Error()
	}
	defer os.RemoveAll(tmp)
	clone := filepath.Join(tmp, "home")
	if err := runCmd("git", "clone", "-q", "--depth", "1", home, clone); err != nil {
		return "remote resolves but cannot be cloned: " + err.Error()
	}
	dir := filepath.Join(clone, filepath.FromSlash(path.Clean(wsPath)))
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return "folder is absent"
	}
	if _, err := os.Stat(filepath.Join(dir, "workspace.yaml")); err != nil {
		return "workspace.yaml is absent"
	}
	return ""
}

// harnessChecks verifies that the skill and /atlas-enrich command exist in every harness found,
// carry no unrendered placeholder (what a hand-copied or half-written install leaves), were
// written by this Atlas version, and are not the v0.16 Workspace-specific skill. The files name
// no Map: where each Workspace lives is checked through the Workspace list.
func harnessChecks(home string) []checkResult {
	targets := harness.Targets(home)
	if len(targets) == 0 {
		return []checkResult{{name: "agent harness", fix: "no Claude Code, Codex or Devin folder found under " + home + "; install one, then run `atlas install`"}}
	}
	version, _ := buildinfo.Resolve()
	var out []checkResult
	for _, t := range targets {
		res := checkResult{name: t.Name + " skill and /atlas-enrich", ok: true, detail: "installed, atlas " + version}
		for _, f := range t.Files {
			raw, err := os.ReadFile(f)
			body := string(raw)
			switch {
			case err != nil:
				res.ok, res.fix = false, f+" is missing; run `atlas install`"
			case workspaceSpecificSkill(body) != "":
				res.ok, res.fix = false, fmt.Sprintf("%s is the Workspace-specific skill of atlas v0.16 for Workspace %s; migrate with `atlas setup <folder of clones> --name %[2]s`, which lists the Workspace and installs the skill that finds every Workspace", f, workspaceSpecificSkill(body))
			case strings.Contains(body, "CHANGE-ME") || strings.Contains(body, "{{"):
				res.ok, res.fix = false, f+" still has a placeholder value; run `atlas install` again"
			case harness.InstalledVersion(body) != version:
				res.ok, res.fix = false, fmt.Sprintf("%s was written by %s, not this atlas %s; run `atlas install` to refresh the skills", f, writtenBy(harness.InstalledVersion(body)), version)
			}
			if !res.ok {
				break
			}
		}
		out = append(out, res)
	}
	return out
}

// workspaceSpecificSkill returns the Workspace a v0.16 skill file was rendered for, or "": that
// skill baked a Config section naming the Workspace and its folder.
func workspaceSpecificSkill(body string) string {
	if !strings.Contains(body, "\n- Workspace folder: `") {
		return ""
	}
	_, rest, ok := strings.Cut(body, "\n- Workspace: `")
	if !ok {
		return "(unnamed)"
	}
	name, _, _ := strings.Cut(rest, "`")
	return name
}

func writtenBy(version string) string {
	if version == "" {
		return "an older atlas (no version stamp)"
	}
	return "atlas " + version
}

// legacyFolderChecks flags v0.16 Map folders, ~/.atlas/<name>/<name>, which atlas setup moves
// up to ~/.atlas/<name> with their git history.
func legacyFolderChecks(home string) []checkResult {
	entries, err := os.ReadDir(filepath.Join(home, ".atlas"))
	if err != nil {
		return nil
	}
	var out []checkResult
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name, err := domain.WorkspaceNameFrom(e.Name())
		if err != nil {
			continue
		}
		legacy := domain.LegacyWorkspaceDir(home, name)
		if _, err := os.Stat(filepath.Join(legacy, "workspace.yaml")); err != nil {
			continue
		}
		out = append(out, checkResult{name: "Map folder " + legacy, fix: fmt.Sprintf("%s is the v0.16 Map folder layout; migrate with `atlas setup <folder of clones> --name %s`, which moves it to %s with its git history", legacy, name, domain.DefaultWorkspaceDir(home, name))})
	}
	return out
}

// workspaceChecks covers one Workspace folder: workspace.yaml, the Enrichment key, the scan,
// and the Map repository with its remote.
func workspaceChecks(dir string) []checkResult {
	name := "Workspace " + dir
	ws, err := loadWorkspace(dir)
	if errors.Is(err, config.ErrOldForm) {
		return []checkResult{{name: name, fix: err.Error()}}
	}
	if err != nil {
		return []checkResult{{name: name, fix: err.Error() + "; run `atlas setup <folder of clones>`"}}
	}
	out := []checkResult{{name: name, ok: true, detail: fmt.Sprintf("workspace.yaml valid, %d repositories", len(ws.Repositories))}}
	out = append(out, repositoryClonesCheck(dir, ws))
	out = append(out, requirementPatternCheck(dir, ws)...)
	// Without an enrichment block a missing key only means Agent mode, which needs none.
	if e := ws.Enrichment.Effective(); ws.Enrichment.Configured() && os.Getenv(e.APIKeyEnv) == "" {
		out = append(out, checkResult{name: "Enrichment API key", fix: "export " + e.APIKeyEnv + " (workspace.yaml selects API-mode Enrichment)"})
	}
	if st, err := os.Stat(filepath.Join(dir, "map.json")); err != nil {
		out = append(out, checkResult{name: "scan", fix: "no map.json in " + dir + "; run `atlas -C " + dir + " scan`"})
	} else {
		out = append(out, checkResult{name: "scan", ok: true, detail: "last scan " + st.ModTime().Format("2006-01-02 15:04")})
	}
	out = append(out, componentlessUnitsCheck(dir)...)
	switch url := maprepo.RemoteURL(dir); {
	case !maprepo.IsRepo(dir):
		out = append(out, checkResult{name: "Map repository", fix: dir + " is not a git repository; run `atlas setup` again to make it one"})
	case url == "":
		out = append(out, checkResult{name: "Map repository", ok: true, detail: "local-only (no remote)"})
	case runCmd("git", "ls-remote", url) != nil:
		out = append(out, checkResult{name: "Map repository", fix: "origin " + url + " does not resolve; fix it with `git remote set-url origin <url>` and correct the home in ~/.atlas/workspaces.yaml"})
	default:
		out = append(out, checkResult{name: "Map repository", ok: true, detail: "origin " + url + " resolves"})
	}
	return out
}

// componentlessUnitsCheck warns about Units whose profile will have no per-Component sections.
// The hint comes from the extractors that saw the Unit; no extractor emits Components for Tauri,
// Flutter or Rust crates (docs/adr/0008): Flutter and Rust-crate Units are expected to be whole, so only
// Tauri apps and Units of other kinds are warned about.
func componentlessUnitsCheck(dir string) []checkResult {
	m, ok := mapwriter.Read(dir)
	if !ok {
		return nil
	}
	hints := map[string]string{
		"tauri": "Tauri app: Components are not extracted, so describe its commands and windows in the profile or a Descriptor",
		"pub":   "",
		"cargo": "",
	}
	var lines []string
	for _, u := range m.Units {
		if len(u.Components) != 0 {
			continue
		}
		hint := "no Components; declare them in a Descriptor if Component-level changes matter"
		for _, e := range []string{"tauri", "pub", "cargo"} { // most specific first: a Tauri app also has a Cargo manifest
			if slices.ContainsFunc(u.Facts, func(f domain.UnitFact) bool { return f.Source.Extractor == e }) {
				hint = hints[e]
				break
			}
		}
		if hint == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s (%s)", u.Key, hint))
	}
	if len(lines) == 0 {
		return nil
	}
	return []checkResult{{name: "Units without Components", warn: true, fix: strings.Join(lines, "; ") + "; their profiles get no per-Component sections"}}
}

// repositoryClonesCheck verifies that every Repository in workspace.yaml has its own git clone
// at the scan root. The root comes from inferScanRoot (in-Repository Map) or from the root a
// local-only scan recorded; any other layout gets a non-blocking warning, not a misleading pass.
func repositoryClonesCheck(wsDir string, ws config.Workspace) checkResult {
	res := checkResult{name: "Repository clones"}
	root, err := scanRootFor(wsDir)
	if err != nil {
		res.warn = true
		res.fix = fmt.Sprintf("scan root cannot be determined for %s (%s); doctor cannot verify Repository clones without it; re-run `atlas setup <folder of clones>` to record it, or scan with `atlas -C %s scan --root <dir>`", wsDir, err, wsDir)
		return res
	}
	var missing []string
	for i, repo := range ws.Repositories {
		dir := filepath.Join(root, repo.Folder())
		cloned := maprepo.IsRepo(dir) && sameFolder(maprepo.TopLevel(dir), dir)
		if cloned && i < len(ws.RemoteURLs) {
			if origin := maprepo.RemoteURL(dir); origin == "" || domain.RemoteIdentity(origin) != domain.RemoteIdentity(ws.RemoteURLs[i]) {
				cloned = false
			}
		}
		if !cloned {
			expected := "a clone (no remote URL recorded for this repository entry)"
			if i < len(ws.RemoteURLs) {
				expected = "a clone of " + ws.RemoteURLs[i]
			}
			missing = append(missing, fmt.Sprintf("%s (expected %s at %s)", repo, expected, dir))
		}
	}
	if len(missing) != 0 {
		res.fix = fmt.Sprintf("Repositories not cloned under scan root %s: %s; clone each one there, then run `atlas -C %s scan`", root, strings.Join(missing, ", "), wsDir)
		return res
	}
	res.ok = true
	res.detail = fmt.Sprintf("all %d repositories are cloned under scan root %s", len(ws.Repositories), root)
	return res
}

// requirementPatternCheck warns when workspace.yaml has no requirements.pattern although the
// clones' history cites IDs, which leaves Requirement history, and so `atlas benchmark`, empty.
func requirementPatternCheck(wsDir string, ws config.Workspace) []checkResult {
	if ws.RequirementPattern != nil {
		return nil
	}
	root, err := scanRootFor(wsDir)
	if err != nil {
		return nil // repositoryClonesCheck already explains the unknown root
	}
	p, ok := detectRequirementPattern(root, ws.Repositories)
	if !ok {
		return nil
	}
	return []checkResult{{name: "Requirement pattern", warn: true, fix: "workspace.yaml sets no requirements.pattern but history shows IDs: " + describeProposal(p) + "; add it under `requirements: pattern:` in " + filepath.Join(wsDir, "workspace.yaml") + " and run `atlas scan`"}}
}

// scanRootFor is the folder holding the Workspace's clones: the root the Workspace list records
// for this machine, else inferred for an in-Repository Map, else the root a local-only scan recorded.
func scanRootFor(wsDir string) (string, error) {
	if home, err := os.UserHomeDir(); err == nil {
		if root := listedRoot(home, wsDir); root != "" {
			return root, nil
		}
	}
	root, err := inferScanRoot(wsDir)
	if recorded := maprepo.ReadScanRoot(wsDir); err != nil && recorded != "" {
		return recorded, nil
	}
	return root, err
}
