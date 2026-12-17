package scripts_test

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestBuildReleaseBinaryIsBuiltWithGrammarSubsetTags checks that the release
// binary embeds only the Java grammar of gotreesitter; without the subset tags
// it embeds every bundled grammar and grows from about 16 MB to about 37 MB
// (docs/spikes/jvm-parser-build.md).
func TestBuildReleaseBinaryIsBuiltWithGrammarSubsetTags(t *testing.T) {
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
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
	}
	info, err := exec.Command("go", "version", "-m", bin).CombinedOutput()
	if err != nil {
		t.Fatalf("go version -m: %v\n%s", err, info)
	}
	var tags string
	for _, line := range strings.Split(string(info), "\n") {
		if strings.Contains(line, "build\t-tags=") {
			tags = strings.TrimSpace(strings.SplitN(line, "-tags=", 2)[1])
		}
	}
	for _, want := range []string{"grammar_subset", "grammar_subset_java"} {
		found := false
		for _, tag := range strings.Split(tags, ",") {
			if tag == want {
				found = true
			}
		}
		if !found {
			t.Errorf("release binary must be built with tag %q, build tags were %q", want, tags)
		}
	}

	// About 16 MB stripped with the subset tags; 22 MB unstripped, 37 MB with no tags.
	const ceiling = 20_000_000
	fi, err := os.Stat(bin)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Size() > ceiling {
		t.Errorf("release binary is %d bytes, want at most %d (strip with -s -w and keep the subset tags)", fi.Size(), ceiling)
	}
}
