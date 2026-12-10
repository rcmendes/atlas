package scripts_test

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// buildRelease runs scripts/build-release.sh in a scratch dir and returns the dist dir.
func buildRelease(t *testing.T, version, commit, platforms string) (string, string) {
	t.Helper()
	work := t.TempDir()
	cmd := exec.Command("sh", mustAbs(t, "build-release.sh"))
	cmd.Dir = work
	cmd.Env = append(os.Environ(),
		"VERSION="+version,
		"COMMIT="+commit,
		"PLATFORMS="+platforms,
		"ATLAS_SRC="+mustAbs(t, ".."),
	)
	out, err := cmd.CombinedOutput()
	return work, fmt.Sprintf("err=%v\n%s", err, out)
}

func mustAbs(t *testing.T, p string) string {
	t.Helper()
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestBuildReleaseProducesTarballsAndChecksums(t *testing.T) {
	work, out := buildRelease(t, "v9.9.9", "deadbeefcafe", "darwin/arm64 linux/amd64")
	dist := filepath.Join(work, "dist")
	for _, asset := range []string{"atlas_darwin_arm64.tar.gz", "atlas_linux_amd64.tar.gz", "checksums.txt"} {
		if _, err := os.Stat(filepath.Join(dist, asset)); err != nil {
			t.Fatalf("missing %s: %v\n%s", asset, err, out)
		}
	}
	// checksums.txt must hold the real digest of each tarball.
	raw, _ := os.ReadFile(filepath.Join(dist, "checksums.txt"))
	for _, asset := range []string{"atlas_darwin_arm64.tar.gz", "atlas_linux_amd64.tar.gz"} {
		payload, _ := os.ReadFile(filepath.Join(dist, asset))
		want := fmt.Sprintf("%x  %s", sha256.Sum256(payload), asset)
		if !strings.Contains(string(raw), want) {
			t.Fatalf("checksums.txt missing %q, got\n%s\n%s", want, raw, out)
		}
	}
}

func TestBuildReleaseAssetNamesCarryNoVersion(t *testing.T) {
	work, out := buildRelease(t, "v9.9.9", "deadbeefcafe", "linux/amd64")
	entries, err := os.ReadDir(filepath.Join(work, "dist"))
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), "9.9.9") {
			t.Fatalf("asset names must not embed the version (latest/download shortcut), got %s", e.Name())
		}
	}
}

func TestBuildReleaseStampsVersionAndCommit(t *testing.T) {
	platform := runtime.GOOS + "/" + runtime.GOARCH
	work, out := buildRelease(t, "v9.9.9", "deadbeefcafe", platform)
	f, err := os.Open(filepath.Join(work, "dist", "atlas_"+runtime.GOOS+"_"+runtime.GOARCH+".tar.gz"))
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	bin := filepath.Join(t.TempDir(), "atlas")
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Base(hdr.Name) != "atlas" {
			continue
		}
		w, err := os.OpenFile(bin, os.O_CREATE|os.O_WRONLY, 0o755)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(w, tr); err != nil {
			t.Fatal(err)
		}
		w.Close()
	}
	ver, err := exec.Command(bin, "version").CombinedOutput()
	if err != nil {
		t.Fatalf("binary version failed: %v\n%s\n%s", err, ver, out)
	}
	if !strings.Contains(string(ver), "v9.9.9") || !strings.Contains(string(ver), "deadbeefca") {
		t.Fatalf("want stamped version and commit, got %q", ver)
	}
}
