package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The shipped artefact is one static binary built with go build; it must run the CLI.
func TestStaticBinaryRunsCLI(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "atlas")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	if out, err := exec.Command(bin).CombinedOutput(); err != nil || !strings.Contains(string(out), "atlas <command> -h") {
		t.Fatalf("bare atlas: want the command list and exit 0, got %v\n%s", err, out)
	}
	out, err := exec.Command(bin, "bogus").CombinedOutput()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 1 || !strings.Contains(string(out), "atlas scan [<workspace>]") {
		t.Fatalf("unknown command: want usage and exit 1, got %v\n%s", err, out)
	}
}
