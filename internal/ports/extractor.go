package ports

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"path"
	"strings"

	"github.com/rcmendes/atlas/internal/domain"
)

// RepositoryView is a read-only view of a Repository's default branch at one commit.
type RepositoryView interface {
	Name() domain.RepositoryName
	SHA() string
	// DefaultBranch is the branch the view was read from (origin/HEAD, else local main or master).
	DefaultBranch() string
	// Files lists every file path, sorted, slash-separated.
	Files() []string
	// Read returns a file's content, or false when it does not exist.
	Read(path string) ([]byte, bool)
}

// Source stamps a fact, use or dependency with the Repository view, commit and file it was read from.
func Source(v RepositoryView, extractor, file string) domain.Source {
	return domain.Source{Repository: v.Name(), SHA: v.SHA(), Extractor: extractor, Location: file}
}

// RootDocs lists the Repository's own docs at its root, in a fixed order.
func RootDocs(v RepositoryView) []string {
	var docs []string
	for _, f := range []string{"AGENTS.md", "README.md"} {
		if _, ok := v.Read(f); ok {
			docs = append(docs, f)
		}
	}
	return docs
}

// RootDocHashes maps each Root doc to its git blob hash, so a later change is detectable without
// storing content; nil when the Repository has none.
func RootDocHashes(v RepositoryView) map[string]string {
	var out map[string]string
	for _, f := range RootDocs(v) {
		raw, _ := v.Read(f)
		h := sha1.New() // git blob id, not a security boundary
		fmt.Fprintf(h, "blob %d\x00", len(raw))
		h.Write(raw)
		if out == nil {
			out = map[string]string{}
		}
		out[f] = hex.EncodeToString(h.Sum(nil))
	}
	return out
}

// Descriptor is what a Repository's people state: its Unit facts and whether it is a Knowledge repository.
type Descriptor struct {
	Knowledge bool
	Facts     []domain.UnitFact
}

type Stage int

// Stages run in this order; each reads the facts of the earlier ones.
const (
	Structure Stage = iota
	Surface
	Deployment
)

// Extractor turns one ecosystem's files into facts. prior holds the facts of earlier stages.
type Extractor interface {
	Name() string
	Stage() Stage
	Extract(view RepositoryView, prior []domain.UnitFact) ([]domain.UnitFact, error)
}

// Settings are one Extractor's keyed values from the Workspace configuration's extractors section.
type Settings map[string]any

// ConfigurableExtractor is implemented by an Extractor that reads Settings. It declares every key it accepts,
// so the scan can refuse a setting that names a key it does not know; an Extractor without it accepts none.
type ConfigurableExtractor interface {
	SettingKeys() []string
	// WithSettings returns the Extractor configured with s; it does not change the receiver.
	WithSettings(s Settings) Extractor
}

// GrantExtractor is implemented by an Extractor whose files name Topics for Units it cannot see: per-service
// Topic ACL files can sit in a Repository with none of those Units, so it returns grants for the core to
// match to Units across the Workspace. It may return Warnings next to its grants, like Extract does.
type GrantExtractor interface {
	ExtractGrants(view RepositoryView) ([]domain.TopicGrant, error)
}

// Warnings is returned by an Extractor next to its facts when it skipped some input (a malformed file):
// the scan keeps the facts, logs each message and shows it in the summary.
type Warnings []string

func (w Warnings) Error() string { return strings.Join(w, "; ") }

// Partial is returned by an Extractor next to its facts when it stopped before reading everything its input held (a
// time budget ran out, or it has no reader for the input): the scan keeps the facts, shows each warning, and records
// the Repository as partial in the Map. Partial carries every warning of the run, including those of skipped files.
type Partial struct{ Warnings Warnings }

func (p Partial) Error() string { return p.Warnings.Error() }

// UnitOf finds the Unit of repo in prior whose folder holds file: the one with the longest path.
func UnitOf(prior []domain.UnitFact, repo domain.RepositoryName, file string) (domain.UnitFact, bool) {
	var best domain.UnitFact
	found := false
	for _, u := range prior {
		in := u.Source.Repository == repo && (u.Path == "" || strings.HasPrefix(file, u.Path+"/"))
		if in && (!found || len(u.Path) > len(best.Path)) {
			best, found = u, true
		}
	}
	return best, found
}

// Remoter is implemented by views that know their origin remote URL.
type Remoter interface {
	Remote() string
}

// CommitHistory is implemented by views that can list default-branch commits (newest first).
type CommitHistory interface {
	Commits() ([]domain.Commit, error)
}

// PullRequest is a merged pull request: its title, description, merge commit and the paths it changed.
type PullRequest struct {
	Number   int
	Title    string
	Body     string
	MergeSHA string
	Files    []string
	// FilesTruncated says the host listed only some of the changed paths, so path attribution is incomplete.
	FilesTruncated bool
}

// PullRequestSource is the port to GitHub access; it lists pull requests merged into base (the default branch) that
// were updated at or after since ("" for all), with the watermark to pass as since next time; it errors when access
// is unavailable.
type PullRequestSource interface {
	MergedPullRequests(repo domain.RepositoryName, base, since string) (prs []PullRequest, watermark string, err error)
}

// TreeHasher is implemented by views that can fingerprint the files under a path (empty for the whole Repository);
// it returns "" when unknown.
type TreeHasher interface {
	TreeHash(path string) string
}

// IsOpenAPIDoc says whether a path is named like an OpenAPI document.
func IsOpenAPIDoc(file string) bool {
	b := strings.ToLower(path.Base(file))
	for _, stem := range []string{"openapi", "swagger"} {
		for _, ext := range []string{".yaml", ".yml", ".json"} {
			if b == stem+ext {
				return true
			}
		}
	}
	return false
}

// IsDockerfile says whether a path is named like a Dockerfile.
func IsDockerfile(file string) bool {
	b := path.Base(file)
	return b == "Dockerfile" || strings.HasPrefix(b, "Dockerfile.") || strings.HasSuffix(b, ".Dockerfile")
}

// ComponentOf is the key of the Component of unit whose folder holds file (the longest match), or "" when the Unit itself holds it.
// Component paths in prior are relative to the Unit folder.
func ComponentOf(prior []domain.UnitFact, unit domain.UnitKey, unitPath, file string) domain.ComponentKey {
	rel := strings.TrimPrefix(strings.TrimPrefix(file, unitPath), "/")
	var best domain.Component
	for _, f := range prior {
		if f.UnitKey != unit {
			continue
		}
		for _, c := range f.Components {
			if c.Path != "" && strings.HasPrefix(rel, c.Path+"/") && len(c.Path) > len(best.Path) {
				best = c
			}
		}
	}
	return best.Key
}

// UsedContract says whether a Descriptor lists file under `uses` for unit: the Unit then uses that contract's
// Interface instead of providing it, and gets no Entry points from it.
func UsedContract(prior []domain.UnitFact, unit domain.UnitKey, file string) bool {
	for _, f := range prior {
		if f.UnitKey != unit || f.Provenance != domain.Descriptor {
			continue
		}
		for _, u := range f.Uses {
			if u.Kind == domain.ContractUse && u.Name == file {
				return true
			}
		}
	}
	return false
}
