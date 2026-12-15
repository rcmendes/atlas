package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestScanJobsGivesTheSameMapWhateverThePoolSize(t *testing.T) {
	ownJournals(t)
	root, ws, _ := fixture(t)
	write(t, filepath.Join(ws, "workspace.yaml"), twoRepositories)
	cloneGhost(t, root)
	if code, out, errOut := scanCLI(root, ws, "--jobs", "1"); code != 0 {
		t.Fatalf("scan --jobs 1: exit %d: %s%s", code, out, errOut)
	}
	serial := mapText(t, ws)

	other := t.TempDir()
	write(t, filepath.Join(other, "workspace.yaml"), twoRepositories)
	if code, out, errOut := scanCLI(root, other, "--jobs", "2"); code != 0 {
		t.Fatalf("scan --jobs 2: exit %d: %s%s", code, out, errOut)
	}
	if got := mapText(t, other); got != serial {
		t.Errorf("map.json of --jobs 2 differs from --jobs 1:\n%s\nvs\n%s", got, serial)
	}
}

func TestScanJobsBelowOneIsRefused(t *testing.T) {
	ownJournals(t)
	root, ws, _ := fixture(t)
	for _, n := range []string{"0", "-2"} {
		code, _, errOut := scanCLI(root, ws, "--jobs", n)
		if code == 0 || !strings.Contains(errOut, "--jobs") {
			t.Errorf("scan --jobs %s: exit %d, want a refusal naming --jobs:\n%s", n, code, errOut)
		}
	}
}
