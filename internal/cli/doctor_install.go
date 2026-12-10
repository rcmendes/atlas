package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/apoema/atlas/internal/adapters/harness"
	"github.com/apoema/atlas/internal/buildinfo"
	"github.com/apoema/atlas/internal/config"
	"github.com/apoema/atlas/internal/maprepo"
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
	var origins []string
	for _, dir := range wsDirs {
		if u := maprepo.RemoteURL(dir); u != "" {
			origins = append(origins, u)
		}
	}
	out = append(out, harnessChecks(env.home, origins)...)
	if len(wsDirs) == 0 {
		return append(out, checkResult{name: "Workspace", fix: "no Workspace found under ~/.atlas; run `atlas setup <root>`"})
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

// harnessChecks verifies that the skill and /atlas-enrich command exist in every harness found,
// carry no unrendered placeholder (what a hand-copied or half-written install leaves), and point
// at a Map repository that is one of the Workspaces' origins (what a mistyped --map leaves).
func harnessChecks(home string, origins []string) []checkResult {
	targets := harness.Targets(home)
	if len(targets) == 0 {
		return []checkResult{{name: "agent harness", fix: "no Claude Code, Codex or Devin folder found under " + home + "; install one, then run `atlas install`"}}
	}
	var out []checkResult
	for _, t := range targets {
		res := checkResult{name: t.Name + " skill and /atlas-enrich", ok: true, detail: "installed"}
		for _, f := range t.Files {
			body, err := os.ReadFile(f)
			switch {
			case err != nil:
				res.ok, res.fix = false, f+" is missing; run `atlas install`"
			case strings.Contains(string(body), "CHANGE-ME") || strings.Contains(string(body), "{{"):
				res.ok, res.fix = false, f+" still has a placeholder value; run `atlas install` again"
			default:
				if url, ok := pointsAtOrigin(string(body), origins); !ok {
					res.ok, res.fix = false, f+" points at "+url+", not the Map's origin "+origins[0]+"; run `atlas install --map "+origins[0]+" --workspace <name>`"
				}
			}
			if !res.ok {
				break
			}
		}
		out = append(out, res)
	}
	return out
}

// workspaceChecks covers one Workspace folder: workspace.yaml, the Enrichment key, the scan,
// and the Map repository with its remote.
func workspaceChecks(dir string) []checkResult {
	name := "Workspace " + dir
	ws, err := config.Load(dir)
	if err != nil {
		return []checkResult{{name: name, fix: err.Error() + "; run `atlas setup <root>` or `atlas init --root <dir> --workspace " + dir + "`"}}
	}
	out := []checkResult{{name: name, ok: true, detail: fmt.Sprintf("workspace.yaml valid, %d repositories", len(ws.Repositories))}}
	if e := ws.Enrichment; e.Provider != "" && os.Getenv(e.APIKeyEnv) == "" {
		out = append(out, checkResult{name: "Enrichment API key", fix: "export " + e.APIKeyEnv + " (workspace.yaml selects API-mode Enrichment)"})
	}
	if st, err := os.Stat(filepath.Join(dir, "map.json")); err != nil {
		out = append(out, checkResult{name: "scan", fix: "no map.json in " + dir + "; run `atlas scan --root <dir> --workspace " + dir + "`"})
	} else {
		out = append(out, checkResult{name: "scan", ok: true, detail: "last scan " + st.ModTime().Format("2006-01-02 15:04")})
	}
	switch url := maprepo.RemoteURL(dir); {
	case !maprepo.IsRepo(dir):
		out = append(out, checkResult{name: "Map repository", fix: dir + " is not a git repository; run `atlas map init --workspace " + dir + " --local`"})
	case url == "":
		out = append(out, checkResult{name: "Map repository", ok: true, detail: "local-only (no remote)"})
	case runCmd("git", "ls-remote", url) != nil:
		out = append(out, checkResult{name: "Map repository", fix: "origin " + url + " does not resolve; fix the URL with `git remote set-url origin <url>` and run `atlas install --map <url> --workspace " + dir + "`"})
	default:
		out = append(out, checkResult{name: "Map repository", ok: true, detail: "origin " + url + " resolves"})
	}
	return out
}

// pointsAtOrigin reports whether the Map repository named in an installed file is one of the
// origins, and returns the URL it names; a file that names none, or no known origin to compare
// with, passes.
func pointsAtOrigin(body string, origins []string) (string, bool) {
	const prefix = "- Map repository: `"
	if len(origins) == 0 {
		return "", true
	}
	for _, l := range strings.Split(body, "\n") {
		if !strings.HasPrefix(l, prefix) {
			continue
		}
		url := strings.TrimSuffix(strings.TrimPrefix(l, prefix), "`")
		for _, o := range origins {
			if url == o {
				return url, true
			}
		}
		return url, false
	}
	return "", true
}
