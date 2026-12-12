package cli_test

import (
	"strings"
	"testing"
)

// The server itself is covered in internal/adapters/mapview; here only what view refuses
// before it binds a port.
func TestViewRefusesAWorkspaceWithoutAMapOrABadPort(t *testing.T) {
	ws := mapFolder(t, t.TempDir())
	if code, _, errs := runCLI([]string{"-C", ws, "view", "--no-open"}, ""); code != 1 || !strings.Contains(errs, "atlas scan") {
		t.Errorf("no map.json: exit %d, want the scan hint:\n%s", code, errs)
	}
	for _, port := range []string{"-1", "70000"} {
		if code, _, errs := runCLI([]string{"-C", ws, "view", "--no-open", "--port", port}, ""); code == 0 || !strings.Contains(errs, "usage") {
			t.Errorf("--port %s: exit %d, want usage:\n%s", port, code, errs)
		}
	}
}
