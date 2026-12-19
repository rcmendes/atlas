package gitrepo

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// countGit puts a git on PATH that logs each call's arguments to the returned file, then runs the real git.
func countGit(t *testing.T) string {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "calls")
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func calls(t *testing.T, log string) []string {
	t.Helper()
	raw, err := os.ReadFile(log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

// readRepo commits files with awkward content and names, then a later change to a.txt that the view must not see.
func readRepo(t *testing.T) (*Repository, string) {
	t.Helper()
	dir := t.TempDir()
	run(t, dir, "init", "-q", "-b", "main")
	files := map[string]string{
		"a.txt":             "first\n",
		"bin.dat":           "line\n\x00\r\nno newline at end",
		"empty.txt":         "",
		"dir/with space.md": "spaced\n",
		".env":              "SECRET=1\n",
	}
	for f, s := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-q", "-m", "init")
	r, err := Open(dir, "acme/orders", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	run(t, dir, "checkout", "-q", "-b", "later")
	commit(t, dir, "a.txt", "second\n")
	return r, dir
}

func TestReadReturnsExactContentAtTheScannedSHA(t *testing.T) {
	r, _ := readRepo(t)
	for p, want := range map[string]string{
		"a.txt":             "first\n",
		"bin.dat":           "line\n\x00\r\nno newline at end",
		"empty.txt":         "",
		"dir/with space.md": "spaced\n",
	} {
		got, ok := r.Read(p)
		if !ok || string(got) != want {
			t.Errorf("Read(%q) = %q, %v, want %q, true", p, got, ok, want)
		}
	}
	for _, p := range []string{".env", "missing.txt", "a.txt\nb.txt", ""} {
		if got, ok := r.Read(p); ok {
			t.Errorf("Read(%q) = %q, true, want false", p, got)
		}
	}
}

func TestReadStartsOneGitProcessForManyReads(t *testing.T) {
	r, _ := readRepo(t)
	log := countGit(t)
	for range 3 {
		for _, p := range []string{"a.txt", "bin.dat", "empty.txt", "dir/with space.md", "missing.txt"} {
			r.Read(p)
		}
	}
	if got := calls(t, log); len(got) != 1 || !strings.Contains(got[0], "cat-file --batch") {
		t.Errorf("git calls for 15 Reads = %q, want one cat-file --batch", got)
	}
}

func TestReadIsSafeForConcurrentCallers(t *testing.T) {
	r, _ := readRepo(t)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, want := "a.txt", "first\n"
			if i%2 == 1 {
				p, want = "dir/with space.md", "spaced\n"
			}
			for range 20 {
				if got, ok := r.Read(p); !ok || string(got) != want {
					t.Errorf("Read(%q) = %q, %v, want %q, true", p, got, ok, want)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestCloseIsIdempotentAndReadStillWorksAfterIt(t *testing.T) {
	r, _ := readRepo(t)
	if err := r.Close(); err != nil {
		t.Fatalf("Close() before any Read = %v, want nil", err)
	}
	if _, ok := r.Read("a.txt"); !ok {
		t.Fatal("Read(a.txt) = false, want true")
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close() = %v, want nil", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("second Close() = %v, want nil", err)
	}
	if got, ok := r.Read("a.txt"); !ok || string(got) != "first\n" {
		t.Errorf("Read(a.txt) after Close = %q, %v, want %q, true", got, ok, "first\n")
	}
}

func TestReadServesARepeatedReadFromMemory(t *testing.T) {
	r, dir := readRepo(t)
	if _, ok := r.Read("a.txt"); !ok {
		t.Fatal("Read(a.txt) = false, want true")
	}
	// With the blob gone from the object store, only a remembered copy can answer.
	oid := run(t, dir, "rev-parse", r.SHA()+":a.txt")
	if err := os.Remove(filepath.Join(dir, ".git", "objects", oid[:2], oid[2:])); err != nil {
		t.Fatal(err)
	}
	if got, ok := r.Read("a.txt"); !ok || string(got) != "first\n" {
		t.Errorf("second Read(a.txt) = %q, %v, want %q, true", got, ok, "first\n")
	}
}
