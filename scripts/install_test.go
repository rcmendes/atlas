package scripts_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeWeb builds a fixture release — a tarball per platform plus checksums —
// and a bin folder with fake curl/uname that serve it. It returns the bin dir.
func fakeWeb(t *testing.T, releaseDir string, platforms []string) string {
	t.Helper()
	bin := t.TempDir()

	// checksums.txt covers every platform tarball.
	var sums strings.Builder
	for _, p := range platforms {
		name := "atlas_" + p + ".tar.gz"
		payload := fakeTarball(t)
		if err := os.WriteFile(filepath.Join(releaseDir, name), payload, 0o644); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(payload), name)
	}
	if err := os.WriteFile(filepath.Join(releaseDir, "checksums.txt"), []byte(sums.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	// Fake curl: copies the fixture file matching the URL's final component,
	// records every URL into $CURL_LOG.
	curl := `#!/bin/sh
out=""
url=""
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out="$2"; shift 2;;
    -*) shift;;
    *) url="$1"; shift;;
  esac
done
echo "$url" >> "$CURL_LOG"
cp "` + releaseDir + `/$(basename "$url")" "$out"
`
	writeExe(t, filepath.Join(bin, "curl"), curl)

	// Fake uname: answers from FAKE_OS / FAKE_MACHINE.
	uname := `#!/bin/sh
if [ "$1" = "-s" ]; then echo "${FAKE_OS:-Darwin}"; elif [ "$1" = "-m" ]; then echo "${FAKE_MACHINE:-arm64}"; fi
`
	writeExe(t, filepath.Join(bin, "uname"), uname)
	return bin
}

func fakeTarball(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	bin := []byte("#!/bin/sh\necho \"atlas v0.1.0 ran with: $*\"\n")
	if err := tw.WriteHeader(&tar.Header{Name: "atlas", Mode: 0o755, Size: int64(len(bin))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(bin); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeExe(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

// runInstall executes install.sh against the fake web and returns its output.
func runInstall(t *testing.T, bin string, env ...string) (string, error) {
	t.Helper()
	prefix := t.TempDir()
	log := filepath.Join(t.TempDir(), "urls.log")
	cmd := exec.Command("sh", filepath.Join("..", "install.sh"))
	cmd.Env = append([]string{
		"PATH=" + bin + ":/usr/bin:/bin",
		"ATLAS_PREFIX=" + prefix,
		"CURL_LOG=" + log,
		"HOME=" + t.TempDir(),
	}, env...)
	out, err := cmd.CombinedOutput()
	raw, _ := os.ReadFile(log)
	return string(out) + "\nURLS:\n" + string(raw) + "\nPREFIX:" + prefix, err
}

func installedBinary(t *testing.T, out string) (string, string) {
	t.Helper()
	prefix := strings.TrimPrefix(out[strings.Index(out, "\nPREFIX:")+8:], "")
	prefix = strings.TrimSpace(prefix)
	return prefix, filepath.Join(prefix, "atlas")
}

func TestInstallScriptDownloadsTheRightAssetForDarwinArm64(t *testing.T) {
	release := t.TempDir()
	bin := fakeWeb(t, release, []string{"darwin_arm64", "darwin_amd64", "linux_arm64", "linux_amd64"})
	out, err := runInstall(t, bin, "FAKE_OS=Darwin", "FAKE_MACHINE=arm64")
	if err != nil {
		t.Fatalf("install failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "atlas_darwin_arm64.tar.gz") {
		t.Fatalf("want the darwin_arm64 asset, got\n%s", out)
	}
	if strings.Contains(out, "amd64") {
		t.Fatalf("must not download amd64, got\n%s", out)
	}
	prefix, binary := installedBinary(t, out)
	if _, err := os.Stat(binary); err != nil {
		t.Fatalf("binary not installed at %s: %v\n%s", binary, err, out)
	}
	info, _ := os.Stat(binary)
	if info.Mode()&0o111 == 0 {
		t.Fatalf("binary not executable in %s", prefix)
	}
}

func TestInstallScriptNormalizesX86_64ToAmd64(t *testing.T) {
	release := t.TempDir()
	bin := fakeWeb(t, release, []string{"linux_amd64"})
	out, err := runInstall(t, bin, "FAKE_OS=Linux", "FAKE_MACHINE=x86_64")
	if err != nil {
		t.Fatalf("install failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "atlas_linux_amd64.tar.gz") {
		t.Fatalf("want the linux_amd64 asset, got\n%s", out)
	}
}

func TestInstallScriptPinsVersionFromEnv(t *testing.T) {
	release := t.TempDir()
	bin := fakeWeb(t, release, []string{"darwin_arm64"})
	out, err := runInstall(t, bin, "FAKE_OS=Darwin", "FAKE_MACHINE=arm64", "ATLAS_VERSION=v0.1.0")
	if err != nil {
		t.Fatalf("install failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "https://github.com/rcmendes/atlas/releases/download/v0.1.0/atlas_darwin_arm64.tar.gz") {
		t.Fatalf("want a pinned download URL from github.com/rcmendes/atlas, got\n%s", out)
	}
}

func TestInstallScriptDefaultsToLatestRelease(t *testing.T) {
	release := t.TempDir()
	bin := fakeWeb(t, release, []string{"darwin_arm64"})
	out, err := runInstall(t, bin, "FAKE_OS=Darwin", "FAKE_MACHINE=arm64")
	if err != nil {
		t.Fatalf("install failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "https://github.com/rcmendes/atlas/releases/latest/download/atlas_darwin_arm64.tar.gz") {
		t.Fatalf("want the latest-release download URL from github.com/rcmendes/atlas, got\n%s", out)
	}
}

func TestInstallScriptVerifiesChecksums(t *testing.T) {
	release := t.TempDir()
	bin := fakeWeb(t, release, []string{"darwin_arm64"})
	// Corrupt the checksums: no tarball digest matches.
	if err := os.WriteFile(filepath.Join(release, "checksums.txt"), []byte(strings.Repeat("0", 64)+"  atlas_darwin_arm64.tar.gz\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runInstall(t, bin, "FAKE_OS=Darwin", "FAKE_MACHINE=arm64")
	if err == nil {
		t.Fatalf("want failure on checksum mismatch, got\n%s", out)
	}
	if !strings.Contains(out, "checksum") {
		t.Fatalf("want a checksum error message, got\n%s", out)
	}
}

func TestInstallScriptRejectsUnsupportedPlatforms(t *testing.T) {
	release := t.TempDir()
	bin := fakeWeb(t, release, []string{"darwin_arm64"})
	out, err := runInstall(t, bin, "FAKE_OS=MINGW64_NT", "FAKE_MACHINE=arm64")
	if err == nil {
		t.Fatalf("want failure on unsupported platform, got\n%s", out)
	}
	if !strings.Contains(out, "unsupported") {
		t.Fatalf("want an unsupported-platform message, got\n%s", out)
	}
}

func TestInstallScriptHintsWhenPrefixNotOnPath(t *testing.T) {
	release := t.TempDir()
	bin := fakeWeb(t, release, []string{"darwin_arm64"})
	out, err := runInstall(t, bin, "FAKE_OS=Darwin", "FAKE_MACHINE=arm64")
	if err != nil {
		t.Fatalf("install failed: %v\n%s", err, out)
	}
	_, binary := installedBinary(t, out)
	dir := filepath.Dir(binary)
	if !strings.Contains(out, dir) || !strings.Contains(out, "PATH") {
		t.Fatalf("want a PATH hint naming %s, got\n%s", dir, out)
	}
}

func TestInstallScriptPrintsTheExactProfileLineForTheShell(t *testing.T) {
	release := t.TempDir()
	bin := fakeWeb(t, release, []string{"darwin_arm64"})
	for shell, profile := range map[string]string{"/bin/zsh": "/.zshrc", "/usr/local/bin/bash": "/.bashrc", "/usr/bin/fish": "your shell profile"} {
		out, err := runInstall(t, bin, "FAKE_OS=Darwin", "FAKE_MACHINE=arm64", "SHELL="+shell)
		if err != nil {
			t.Fatalf("install failed: %v\n%s", err, out)
		}
		_, binary := installedBinary(t, out)
		want := `echo 'export PATH="` + filepath.Dir(binary) + `:$PATH"' >> `
		if !strings.Contains(out, want) || !strings.Contains(out, profile) {
			t.Errorf("%s: want %q into %s, got\n%s", shell, want, profile, out)
		}
	}
}

// An upgrade refreshes the skills the previous atlas installed, so they match the new binary;
// a v0.16 Workspace-specific skill is left for atlas setup, which lists the Workspace first.
func TestInstallScriptRefreshesInstalledSkills(t *testing.T) {
	release := t.TempDir()
	bin := fakeWeb(t, release, []string{"darwin_arm64"})
	for name, tc := range map[string]struct{ skill, want, not string }{
		"none":      {"", "", "ran with: install"},
		"installed": {"---\nname: atlas\n---\n", "ran with: install", "migrate"},
		"v0.16":     {"## Config\n\n- Workspace: `shop`\n- Workspace folder: `/x`\n", "atlas setup <folder of clones>", "ran with: install"},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			if tc.skill != "" {
				dir := filepath.Join(home, ".claude", "skills", "atlas")
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(tc.skill), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			out, err := runInstall(t, bin, "FAKE_OS=Darwin", "FAKE_MACHINE=arm64", "HOME="+home)
			if err != nil {
				t.Fatalf("install failed: %v\n%s", err, out)
			}
			if tc.want != "" && !strings.Contains(out, tc.want) {
				t.Errorf("want %q in\n%s", tc.want, out)
			}
			if strings.Contains(out, tc.not) {
				t.Errorf("unexpected %q in\n%s", tc.not, out)
			}
		})
	}
}
