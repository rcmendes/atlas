package cli

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallRegistrationRejectsAMapURLThatDoesNotResolveBeforeWritingRegistry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := runCmd
	t.Cleanup(func() { runCmd = old })
	runCmd = func(name string, args ...string) error {
		if name == "git" && len(args) > 0 && args[0] == "ls-remote" {
			return errors.New("repository not found")
		}
		return nil
	}

	var out strings.Builder
	err := install([]string{"--map", "git@github.com:acme/missing-map.git"}, &out, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil || !strings.Contains(err.Error(), "does not resolve") {
		t.Fatalf("want registration to reject the non-resolving URL, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(home, ".atlas", "workspaces.yaml")); statErr == nil {
		t.Fatal("install wrote registry config despite the URL failing validation")
	}
}

func TestInstallRejectsAMapURLThatDoesNotResolveBeforeWritingConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := runCmd
	t.Cleanup(func() { runCmd = old })
	var checked []string
	runCmd = func(name string, args ...string) error {
		if name == "git" && len(args) > 0 && args[0] == "ls-remote" {
			checked = append(checked, strings.Join(args, " "))
			return errors.New("repository not found")
		}
		return nil
	}

	var out strings.Builder
	err := install([]string{"--map", "git@github.com:acme/teamigo-hub.git"}, &out, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil {
		t.Fatal("want install to reject a Map URL that git ls-remote cannot resolve")
	}
	if !strings.Contains(err.Error(), "teamigo-hub") || !strings.Contains(err.Error(), "ls-remote") {
		t.Fatalf("error must name the URL and the validation that failed, got %q", err)
	}
	if len(checked) != 1 || !strings.Contains(checked[0], "git@github.com:acme/teamigo-hub.git") {
		t.Fatalf("want exactly one ls-remote validation of the Map URL, got %v", checked)
	}
	if _, statErr := os.Stat(filepath.Join(home, ".claude/skills/atlas/SKILL.md")); statErr == nil {
		t.Fatal("install wrote skill config despite the URL failing validation")
	}
}
