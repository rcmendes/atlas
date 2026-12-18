package cli_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

func TestHelpPrintsTheCommandsUsageAndFlagsAndExitsZero(t *testing.T) {
	list := []string{"atlas <command> -h", "atlas setup", "atlas doctor", "atlas version"}
	for _, c := range []struct {
		args []string
		want []string
	}{
		{nil, list},
		{[]string{"-h"}, list},
		{[]string{"--help"}, list},
		{[]string{"help"}, list},
		{[]string{"setup", "--help"}, []string{"atlas setup [<root>]", "-name", "Workspace name", "-yes"}},
		{[]string{"scan", "-h"}, []string{"atlas scan", "-root", "folder holding a clone"}},
		{[]string{"join", "-h"}, []string{"atlas join <url|dir>", "-name", "-harness"}},
		{[]string{"publish", "-h"}, []string{"atlas publish [<workspace>]", "-github", "-yes"}},
		{[]string{"install", "--help"}, []string{"atlas install", "-harness"}},
		{[]string{"repos", "-h"}, []string{"atlas repos [<workspace>]"}},
		{[]string{"sync", "-h"}, []string{"atlas sync [<workspace>]", "-root", "-profile"}},
		{[]string{"enrich", "-h"}, []string{"atlas enrich [<workspace>]", "-all", "-unit"}},
		{[]string{"enrich", "run", "-h"}, []string{"atlas enrich [<workspace>]", "-all", "-unit"}},
		{[]string{"enrich", "apply", "--help"}, []string{"atlas enrich apply <unit> [<workspace>]"}},
		{[]string{"benchmark", "sample", "-h"}, []string{"atlas benchmark sample", "-n"}},
		{[]string{"doctor", "-h"}, []string{"atlas doctor [<workspace>]"}},
	} {
		code, out, errOut := runCLI(c.args, "")
		if code != 0 || errOut != "" {
			t.Errorf("atlas %v: exit %d, stderr %q", c.args, code, errOut)
		}
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("atlas %v: help lacks %q:\n%s", c.args, w, out)
			}
		}
		if len(c.args) > 1 && strings.Contains(out, "atlas version") {
			t.Errorf("atlas %v: printed every command instead of its own:\n%s", c.args, out)
		}
	}
}

func TestSetupConfirmationsAcceptYesSpelledOut(t *testing.T) {
	home := setupHome(t)
	root := setupRoot(t)
	// The one question: Proceed? [Y/n]
	if code, out, errOut := runCLI([]string{"setup", root}, "YES\n"); code != 0 {
		t.Fatalf("a typed YES should confirm, exit %d: %s %s", code, out, errOut)
	}
	read(t, filepath.Join(home, ".atlas", "acme", "workspace.yaml"))
	mono := monoRoot(t)
	if code, out, errOut := runCLI([]string{"setup", mono, "--name", "mono"}, "yes\n"); code != 0 {
		t.Fatalf("a typed yes should confirm the In-Repository Map, exit %d: %s %s", code, out, errOut)
	}
}

func TestSetupInRepositoryWritesTheDetectedRequirementPattern(t *testing.T) {
	setupHome(t)
	root := monoRoot(t)
	commitSubjects(t, root, "acme-1a2b add x", "Acme-3c4d fix y", "acme-5e6f z", "chore (#7)")
	defer cli.WithPullRequests(map[domain.RepositoryName][]ports.PullRequest{"acme/acme": {{Number: 7, Title: "acme-9z9z title"}}})()

	code, out, errOut := runCLI([]string{"setup", root, "--yes"}, "")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if yaml := read(t, filepath.Join(root, ".atlas", "workspace.yaml")); !strings.Contains(yaml, "\nrequirements:\n    pattern: (?i)") {
		t.Errorf("pattern not written:\n%s", yaml)
	}
	if !strings.Contains(out, "Detected requirements.pattern") {
		t.Errorf("proposal not shown:\n%s", out)
	}
}

func TestRemovedCommandsPointAtTheirReplacement(t *testing.T) {
	for _, args := range [][]string{{"init"}, {"init", "--root", "x"}, {"map", "init", "--local"}} {
		code, out, errOut := runCLI(args, "")
		if code == 0 || !strings.Contains(errOut, "atlas setup") || !strings.Contains(errOut, "atlas publish") || strings.Contains(out+errOut, "atlas version") {
			t.Errorf("atlas %v: exit %d, want a one-line pointer:\n%s%s", args, code, out, errOut)
		}
	}
}
