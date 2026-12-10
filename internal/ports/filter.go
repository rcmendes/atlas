package ports

import (
	"path"
	"strings"
)

// SkippedDirs are folder names that never hold Map facts: experiments and samples are not Units.
var SkippedDirs = []string{"spikes", "examples", "fixtures"}

// Filtered returns a view of v without the files Atlas must not map: anything under a spikes,
// examples or fixtures folder, plus every path matched by exclude (a Repository-relative path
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

// Skipped says whether file is one Atlas must not map: anything under a spikes, examples or
// fixtures folder, plus every path matched by exclude (a Repository-relative path prefix, or a
// path.Match glob). It is what Extractors see; the Descriptor still reads the whole view.
func Skipped(file string, exclude []string) bool {
	for _, seg := range strings.Split(file, "/") {
		for _, d := range SkippedDirs {
			if seg == d {
				return true
			}
		}
	}
	for _, p := range exclude {
		p = strings.TrimPrefix(strings.TrimSuffix(p, "/"), "./")
		if file == p || strings.HasPrefix(file, p+"/") {
			return true
		}
		// A glob matches the file itself or any folder holding it, so "glob/*" also hides glob/a/deep/f.go.
		for i := 0; i <= len(file); i++ {
			if i < len(file) && file[i] != '/' {
				continue
			}
			if ok, _ := path.Match(p, file[:i]); ok {
				return true
			}
		}
	}
	return false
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
