package ports

import (
	"path"
	"strings"
)

// SkippedDirs are folder names that never hold Map facts: experiments and samples are not Units.
var SkippedDirs = []string{"spikes", "examples", "fixtures"}

// Filtered returns a view of v without the files Atlas must not map: anything under a dependency,
// spikes, examples or fixtures folder, plus every path matched by exclude (a Repository-relative path
// prefix, or a path.Match glob). It is what Extractors see; the Descriptor still reads v whole.
func Filtered(v RepositoryView, exclude []string) RepositoryView {
	return filteredView{RepositoryView: v, exclude: exclude}
}

type filteredView struct {
	RepositoryView
	exclude []string
}

func (f filteredView) skip(file string) bool {
	return Skipped(file, f.exclude)
}

// DependencyDirs are dependency and build-output folder names; the view hides them from every Extractor.
var DependencyDirs = []string{"node_modules", "vendor", "target"}

// Skip rule names reported by SkipMatch; a spikes, examples or fixtures group is named by its folder.
const (
	RuleDependencyFolder = "dependency folder"
	RuleExclude          = "exclude"
)

// Skip says which folder or exclude entry hid a file, and the rule that matched.
type Skip struct {
	Group string // the matched folder (Repository-relative) or the exclude entry
	Rule  string
}

// Skipped says whether file is one Atlas must not map: anything under a dependency, spikes,
// examples or fixtures folder, plus every path matched by exclude (a Repository-relative path
// prefix, or a path.Match glob). It is what Extractors see; the Descriptor still reads the whole view.
func Skipped(file string, exclude []string) bool {
	_, ok := SkipMatch(file, exclude)
	return ok
}

// SkipMatch is Skipped that also reports the group and rule that hid file. Folder rules win over
// exclude; the outermost matching folder names the group, so the result is stable.
func SkipMatch(file string, exclude []string) (Skip, bool) {
	segs := strings.Split(file, "/")
	for i, seg := range segs {
		group := strings.Join(segs[:i+1], "/")
		if i < len(segs)-1 {
			for _, d := range DependencyDirs {
				if seg == d {
					return Skip{Group: group, Rule: RuleDependencyFolder}, true
				}
			}
		}
		for _, d := range SkippedDirs {
			if seg == d {
				return Skip{Group: group, Rule: d}, true
			}
		}
	}
	for _, p := range exclude {
		e := strings.TrimPrefix(strings.TrimSuffix(p, "/"), "./")
		if file == e || strings.HasPrefix(file, e+"/") {
			return Skip{Group: e, Rule: RuleExclude}, true
		}
		// A glob matches the file itself or any folder holding it, so "glob/*" also hides glob/a/deep/f.go.
		for i := 0; i <= len(file); i++ {
			if i < len(file) && file[i] != '/' {
				continue
			}
			if ok, _ := path.Match(e, file[:i]); ok {
				return Skip{Group: e, Rule: RuleExclude}, true
			}
		}
	}
	return Skip{}, false
}

func (f filteredView) Files() []string {
	var out []string
	for _, file := range f.RepositoryView.Files() {
		if !f.skip(file) {
			out = append(out, file)
		}
	}
	return out
}

func (f filteredView) Read(p string) ([]byte, bool) {
	if f.skip(p) {
		return nil, false
	}
	return f.RepositoryView.Read(p)
}
