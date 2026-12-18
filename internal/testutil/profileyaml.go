package testutil

import "strings"

// ProfileYAML renders a workspace.yaml profiles block with one Workspace profile, `default`, listing these core
// Repository URLs; append other settings after it. The CLI tests keep a richer copy in internal/cli.
func ProfileYAML(core ...string) string {
	if len(core) == 0 {
		return "profiles:\n  - name: default\n    core: []\n"
	}
	return "profiles:\n  - name: default\n    core:\n      - url: " + strings.Join(core, "\n      - url: ") + "\n"
}
