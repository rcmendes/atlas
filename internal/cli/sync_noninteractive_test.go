package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/maprepo"
)

func TestSyncFetchRunsGitWithoutPrompts(t *testing.T) {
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
	for _, k := range []string{"GIT_SSH_COMMAND", "GIT_SSH"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CI", "")
	oldTerminal := maprepo.StdinIsTerminal
	t.Cleanup(func() { maprepo.StdinIsTerminal = oldTerminal })
	maprepo.StdinIsTerminal = func() bool { return false }
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "init"},
		{"remote", "add", "origin", "ssh://git@example.invalid/acme/orders.git"},
		{"update-ref", "refs/remotes/origin/main", "HEAD"},
		{"branch", "--set-upstream-to=origin/main"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(args, err, string(out))
		}
	}

	if _, _, err := fastForward(dir); err == nil {
		t.Fatal("fastForward through a failing ssh succeeded")
	}
	b, err := os.ReadFile(record)
	if err != nil {
		t.Fatalf("fastForward never ran ssh: %v", err)
	}
	if line := strings.TrimSpace(string(b)); !strings.Contains(line, "prompt=0 ") || !strings.Contains(line, "BatchMode=yes") {
		t.Errorf("fastForward ran ssh as %q, want GIT_TERMINAL_PROMPT=0 and -o BatchMode=yes", line)
	}
}
