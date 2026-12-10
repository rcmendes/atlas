package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/buildinfo"
	"github.com/rcmendes/atlas/internal/cli"
)

func TestVersionPrintsVersionAndCommit(t *testing.T) {
	defer func() { buildinfo.Version, buildinfo.Commit = "dev", "" }()
	buildinfo.Version = "v0.1.0"
	buildinfo.Commit = "abc1234"

	var out, errb bytes.Buffer
	code := cli.RunIO([]string{"version"}, strings.NewReader(""), &out, &errb)
	if code != 0 {
		t.Fatalf("exit code %d, stderr %s", code, errb.String())
	}
	line := strings.TrimSpace(out.String())
	if !strings.Contains(line, "v0.1.0") || !strings.Contains(line, "abc1234") {
		t.Fatalf("want version and commit in output, got %q", line)
	}
	if !strings.HasPrefix(line, "atlas ") {
		t.Fatalf("want output starting with 'atlas ', got %q", line)
	}
}

func TestVersionDevBuildStillPrintsSomething(t *testing.T) {
	defer func() { buildinfo.Version, buildinfo.Commit = "dev", "" }()
	buildinfo.Version = "dev"
	buildinfo.Commit = ""

	var out bytes.Buffer
	code := cli.RunIO([]string{"version"}, strings.NewReader(""), &out, &out)
	if code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if !strings.Contains(out.String(), "dev") {
		t.Fatalf("want dev version in output, got %q", out.String())
	}
}

func TestVersionIsInUsage(t *testing.T) {
	var out bytes.Buffer
	cli.RunIO([]string{}, strings.NewReader(""), &out, &out)
	if !strings.Contains(out.String(), "atlas version") {
		t.Fatalf("want version in usage, got %q", out.String())
	}
}
