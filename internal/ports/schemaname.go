package ports

import (
	"path"
	"strings"
)

// SchemaName turns what a codegen config states into the name a GraphQL schema use records: a path without a leading
// placeholder or leading relative parts, so `${project.basedir}/src/schema.graphqls` becomes `src/schema.graphqls`.
// An endpoint (anything with a URL scheme) and an empty value are dropped whole (ok is false), so no host, credential
// or token is kept. A value that nothing is left of once the placeholder is stripped is kept as written, so the use is
// listed as an Unresolved use rather than dropped or guessed.
func SchemaName(s string) (name string, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.Contains(s, "://") {
		return "", false
	}
	cleaned := s
	if strings.HasPrefix(cleaned, "${") { // ${project.basedir}/...: the module folder, not part of the schema's own path
		if _, rest, found := strings.Cut(cleaned, "}"); found {
			cleaned = rest
		}
	}
	cleaned = path.Clean(strings.ReplaceAll(cleaned, "\\", "/"))
	for {
		switch {
		case strings.HasPrefix(cleaned, "../"):
			cleaned = cleaned[3:]
		case strings.HasPrefix(cleaned, "./"):
			cleaned = cleaned[2:]
		case strings.HasPrefix(cleaned, "/"):
			cleaned = cleaned[1:]
		default:
			if cleaned == "." || cleaned == ".." || cleaned == "" {
				return s, true
			}
			return cleaned, true
		}
	}
}
