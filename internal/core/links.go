package core

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
)

var scpRemote = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):(.+)$`)

// WebBase turns a git remote (HTTPS, ssh:// or scp-style) into the https URL of the Repository on
// github.com, gitlab.com or bitbucket.org, with user info removed. Any other host or remote gives "".
func WebBase(remote string) string {
	remote = strings.TrimSpace(remote)
	var host, p string
	if u, err := url.Parse(remote); err == nil && u.Host != "" {
		host, p = u.Hostname(), u.Path
	} else if m := scpRemote.FindStringSubmatch(remote); m != nil {
		host, p = m[1], m[2]
	}
	host = strings.ToLower(host)
	if host != "github.com" && host != "gitlab.com" && host != "bitbucket.org" {
		return ""
	}
	p = strings.TrimSuffix(strings.Trim(p, "/"), ".git")
	if p == "" {
		return ""
	}
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return "https://" + host + "/" + strings.Join(segs, "/")
}

// FileURL is the link to a file (and line, when line > 0) at sha in the host's own syntax; "" when base is empty.
func FileURL(base, sha, file string, line int) string {
	if base == "" {
		return ""
	}
	segs := strings.Split(file, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	esc := strings.Join(segs, "/")
	switch {
	case strings.HasPrefix(base, "https://bitbucket.org/"):
		return base + "/src/" + sha + "/" + esc + lineAnchor("#lines-", line)
	case strings.HasPrefix(base, "https://gitlab.com/"):
		return base + "/-/blob/" + sha + "/" + esc + lineAnchor("#L", line)
	}
	return base + "/blob/" + sha + "/" + esc + lineAnchor("#L", line)
}

func lineAnchor(prefix string, line int) string {
	if line <= 0 {
		return ""
	}
	return prefix + strconv.Itoa(line)
}

// LinkEntryPoints sets each Entry point's URL from its Repository's web base at the scanned SHA.
func LinkEntryPoints(units []MapUnit, repos []Repository) {
	base := map[domain.RepositoryName]string{}
	for _, r := range repos {
		base[r.Name] = r.WebBase
	}
	for i := range units {
		for j := range units[i].EntryPoints {
			e := &units[i].EntryPoints[j]
			e.URL = FileURL(base[e.Source.Repository], e.Source.SHA, e.Source.Location, e.Source.Line)
		}
	}
}
