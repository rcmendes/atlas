package maprepo_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/maprepo"
)

// fakeSSH puts an ssh first on PATH that records GIT_TERMINAL_PROMPT and its arguments, then fails, and returns
// the record's path. Unsetting GIT_SSH_COMMAND and GIT_SSH makes git run that ssh.
func fakeSSH(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake ssh is a shell script")
	}
	bin := t.TempDir()
	record := filepath.Join(bin, "record")
	script := "#!/bin/sh\necho \"prompt=$GIT_TERMINAL_PROMPT args=$*\" >> " + record + "\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GIT_SSH_COMMAND", "")
	os.Unsetenv("GIT_SSH_COMMAND")
	t.Setenv("GIT_SSH", "")
	os.Unsetenv("GIT_SSH")
	t.Setenv("GIT_TERMINAL_PROMPT", "")
	t.Setenv("HOME", t.TempDir()) // no user core.sshCommand
	t.Setenv("CI", "")
	nonInteractive(t, false)
	return record
}

// nonInteractive makes GitEnv see stdin as a terminal or not, whatever runs the tests.
func nonInteractive(t *testing.T, terminal bool) {
	t.Helper()
	old := maprepo.StdinIsTerminal
	t.Cleanup(func() { maprepo.StdinIsTerminal = old })
	maprepo.StdinIsTerminal = func() bool { return terminal }
}

func wantNonInteractive(t *testing.T, what, record string) {
	t.Helper()
	b, err := os.ReadFile(record)
	if err != nil {
		t.Fatalf("%s never ran ssh: %v", what, err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if !strings.Contains(line, "prompt=0 ") || !strings.Contains(line, "BatchMode=yes") {
			t.Errorf("%s ran ssh as %q, want GIT_TERMINAL_PROMPT=0 and -o BatchMode=yes", what, line)
		}
	}
}

func TestCloneAndSyncRunGitWithoutPrompts(t *testing.T) {
	const remote = "ssh://git@example.invalid/acme/orders.git"
	t.Run("Clone", func(t *testing.T) {
		record := fakeSSH(t)
		if err := maprepo.Clone(remote, filepath.Join(t.TempDir(), "orders")); err == nil {
			t.Fatal("Clone through a failing ssh succeeded")
		}
		wantNonInteractive(t, "Clone", record)
	})
	t.Run("Sync clones", func(t *testing.T) {
		record := fakeSSH(t)
		if err := maprepo.Sync(remote, filepath.Join(t.TempDir(), "orders")); err == nil {
			t.Fatal("Sync through a failing ssh succeeded")
		}
		wantNonInteractive(t, "Sync", record)
	})
	t.Run("Sync pulls", func(t *testing.T) {
		record := fakeSSH(t)
		dir := t.TempDir()
		for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"remote", "add", "origin", remote}, {"config", "branch.main.remote", "origin"}, {"config", "branch.main.merge", "refs/heads/main"}} {
			if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
		}
		if err := maprepo.Sync(remote, dir); err == nil {
			t.Fatal("Sync through a failing ssh succeeded")
		}
		wantNonInteractive(t, "Sync", record)
	})
	t.Run("a configured core.sshCommand is kept", func(t *testing.T) {
		record := fakeSSH(t)
		home := os.Getenv("HOME")
		if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[core]\n\tsshCommand = ssh -o User=mine\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := maprepo.Clone(remote, filepath.Join(t.TempDir(), "orders")); err == nil {
			t.Fatal("Clone through a failing ssh succeeded")
		}
		b, err := os.ReadFile(record)
		if err != nil || !strings.Contains(string(b), "User=mine") {
			t.Fatalf("Clone with core.sshCommand set ran ssh as %q (%v), want the user's command", b, err)
		}
	})
}

func TestAFailingCloneNeverPrintsTheCredentialsOfItsURL(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, remote := range []string{
		"https://alice:s3cretpw@127.0.0.1:1/acme/orders.git",
		"https://127.0.0.1:1/acme/orders.git?private_token=glpat-t0ken",
		"/nonexistent/orders.git?private_token=glpat-t0ken",
	} {
		err := maprepo.Clone(remote, filepath.Join(t.TempDir(), "orders"))
		if err == nil {
			t.Fatalf("Clone(%q) succeeded", remote)
		}
		for _, secret := range []string{"s3cretpw", "glpat-t0ken"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("Clone(%q) = %q, which prints %s", remote, err, secret)
			}
		}
	}
}

func TestGitKeepsItsPromptsOnlyAtATerminalOutsideCI(t *testing.T) {
	const remote = "ssh://git@example.invalid/acme/orders.git"
	for _, tc := range []struct {
		name     string
		terminal bool
		ci       string
		prompts  bool
	}{
		{"at a terminal", true, "", true},
		{"at a terminal in CI", true, "true", false},
		{"without a terminal", false, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := fakeSSH(t)
			nonInteractive(t, tc.terminal)
			t.Setenv("CI", tc.ci)
			if err := maprepo.Clone(remote, filepath.Join(t.TempDir(), "orders")); err == nil {
				t.Fatal("Clone through a failing ssh succeeded")
			}
			b, err := os.ReadFile(record)
			if err != nil {
				t.Fatalf("Clone never ran ssh: %v", err)
			}
			line := strings.TrimSpace(string(b))
			silenced := strings.Contains(line, "prompt=0 ") && strings.Contains(line, "BatchMode=yes")
			kept := strings.Contains(line, "prompt= ") && !strings.Contains(line, "BatchMode")
			if tc.prompts && !kept || !tc.prompts && !silenced {
				t.Errorf("Clone (terminal %v, CI %q) ran ssh as %q, want prompts kept: %v", tc.terminal, tc.ci, line, tc.prompts)
			}
		})
	}
}
