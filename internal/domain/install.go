package domain

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// MapURL is the git remote of the Map repository the skill pulls from.
type MapURL string

// MapURLFrom validates a clone URL: https://, ssh:// or scp-style, with no whitespace.
func MapURLFrom(s string) (MapURL, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, " \t\n\"'`$\\") || !(schemeRe.MatchString(s) || scpRe.MatchString(s)) {
		return "", fmt.Errorf("invalid Map repository URL %q", s)
	}
	return MapURL(s), nil
}

// WorkspaceName names a Workspace folder in the Map and under ~/.atlas.
type WorkspaceName string

var workspaceNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// WorkspaceNameFrom validates a single folder name.
func WorkspaceNameFrom(s string) (WorkspaceName, error) {
	if !workspaceNameRe.MatchString(s) || s == ".." {
		return "", fmt.Errorf("invalid workspace name %q: use letters, digits, '.', '_' or '-'", s)
	}
	return WorkspaceName(s), nil
}

// DefaultWorkspaceDir is the one Map folder location per Workspace, shared by the CLI and the
// skill: ~/.atlas/<name>, whether setup created the Map there or the skill cloned it (ADR-0010).
func DefaultWorkspaceDir(home string, name WorkspaceName) string {
	return filepath.Join(home, ".atlas", string(name))
}

// LegacyWorkspaceDir is the v0.16 location ~/.atlas/<name>/<name>, which setup moves up.
func LegacyWorkspaceDir(home string, name WorkspaceName) string {
	return filepath.Join(DefaultWorkspaceDir(home, name), string(name))
}
