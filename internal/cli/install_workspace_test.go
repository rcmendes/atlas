package cli

import "testing"

func TestInstallWorkspaceResolvesNameAndFolder(t *testing.T) {
	const home = "/h"
	for _, c := range []struct{ arg, name, wantName, wantDir string }{
		{"work", "", "work", "/h/.atlas/work/work"},
		{"~/maps/work", "", "work", "/h/maps/work"},
		{"/maps/work", "team", "team", "/maps/work"},
		{"/h/.atlas/tera/tera-hub/atlas", "", "tera-hub", "/h/.atlas/tera/tera-hub/atlas"},
		{"/h/repo/.atlas", "", "repo", "/h/repo/.atlas"},
		{"/h/.atlas/tera/tera-hub/atlas", "tera", "tera", "/h/.atlas/tera/tera-hub/atlas"},
	} {
		ws, dir, err := installWorkspace(c.arg, c.name, home)
		if err != nil || string(ws) != c.wantName || dir != c.wantDir {
			t.Errorf("installWorkspace(%q, %q) = %q, %q, %v; want %q, %q", c.arg, c.name, ws, dir, err, c.wantName, c.wantDir)
		}
	}
	if _, _, err := installWorkspace("work", "x", home); err == nil {
		t.Error("--name with a plain Workspace name should be rejected")
	}
}
