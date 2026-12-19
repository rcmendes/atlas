package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/domain"
)

const oldFormYAML = "repositories:\n  - git@github.com:acme/orders.git\ninternal:\n  git_orgs: [acme]\n"

// oldFormHint is the default profile every command must show for oldFormYAML.
const oldFormHint = "profiles:\n  - name: default\n    core:\n      - url: \"git@github.com:acme/orders.git\"\n    owners: [\"github.com/acme\"]\n"

func TestEveryCommandRefusesTheOldFormWithItsEquivalentProfile(t *testing.T) {
	home, _ := healthy(t, oldFormYAML)
	ws := domain.DefaultWorkspaceDir(home, "acme")
	root := t.TempDir()
	for _, args := range [][]string{
		{"scan", "--root", root},
		{"clone", "--root", root},
		{"sync", "--root", root},
		{"repos"},
		{"view", "--no-open"},
		{"enrich"},
	} {
		var out, errb bytes.Buffer
		code := RunIO(append([]string{"-C", ws}, args...), strings.NewReader(""), &out, &errb)
		if code == 0 || !strings.Contains(errb.String(), oldFormHint) {
			t.Errorf("atlas %s on an old-form workspace.yaml: exit %d, want non-zero with the default profile:\n%s", strings.Join(args, " "), code, errb.String())
		}
	}
	out, err := runDoctor(t)
	if err == nil || !strings.Contains(out, oldFormHint) {
		t.Errorf("atlas doctor on an old-form workspace.yaml: %v, want a failure with the default profile:\n%s", err, out)
	}
	if strings.Contains(out, "run `atlas setup") {
		t.Errorf("atlas doctor sends an old-form workspace.yaml to atlas setup, which refuses it too:\n%s", out)
	}
}
