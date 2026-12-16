package mapwriter_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/mapwriter"
)

func TestWriteReplacesMapJSONWholeSoAnInterruptedWriteNeverLeavesItTruncated(t *testing.T) {
	dir := t.TempDir()
	one := []core.MapUnit{{Key: "acme/a", DisplayName: "a", Kind: "service", Repository: "acme/orders"}}
	if err := mapwriter.Write(dir, nil, one, nil); err != nil {
		t.Fatal(err)
	}
	// A reader holding the old map.json open stands for the file as a crash would find it: a write in place
	// would truncate it under this handle, a write-then-rename leaves it whole.
	old, err := os.Open(filepath.Join(dir, "map.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	before, err := os.ReadFile(filepath.Join(dir, "map.json"))
	if err != nil {
		t.Fatal(err)
	}

	two := append(one, core.MapUnit{Key: "acme/b", DisplayName: "b", Kind: "service", Repository: "acme/orders"})
	if err := mapwriter.Write(dir, nil, two, nil); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(old)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(before) {
		t.Errorf("the old map.json changed in place: %d bytes now, want the %d it held", len(got), len(before))
	}
	m, ok := mapwriter.Read(dir)
	if !ok || len(m.Units) != 2 {
		t.Errorf("Read after Write = %d units, ok=%v, want 2", len(m.Units), ok)
	}
}

func TestWriteLeavesNoTemporaryFilesBehind(t *testing.T) {
	dir := t.TempDir()
	one := []core.MapUnit{{Key: "acme/a", DisplayName: "a", Kind: "service", Repository: "acme/orders"}}
	if err := mapwriter.Write(dir, nil, one, nil); err != nil {
		t.Fatal(err)
	}
	for _, pat := range []string{"*.tmp*", "units/*.tmp*"} {
		m, err := filepath.Glob(filepath.Join(dir, pat))
		if err != nil {
			t.Fatal(err)
		}
		if len(m) > 0 {
			t.Errorf("temporary files left: %v", m)
		}
	}
}

func TestNoMapFileIsWrittenWithAPlainWriteFile(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "os.WriteFile(") {
			t.Errorf("%s writes a Map file with os.WriteFile: use writeFileAtomic, so a scan writes the Map all or nothing", f)
		}
	}
}

// A failure while the domain pages are written must leave every repository page whole, the old one or the new:
// the layout is replaced page by page, never emptied first.
func TestAFailedWriteLeavesEveryPageWholeAndNeverEmptiesTheLayout(t *testing.T) {
	dir := t.TempDir()
	repos := []core.Repository{{Name: "acme/orders", DefaultBranch: "main", SHA: "aaa"}}
	units := []core.MapUnit{{Key: "acme/a", DisplayName: "a", Kind: "service", Repository: "acme/orders", Domains: []string{"billing"}}}
	if err := mapwriter.Write(dir, repos, units, nil); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(dir, "repositories", mapwriter.UnitFile("acme/orders"))
	before, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	// A folder where the domain page belongs makes replacing that page fail.
	domainPage := filepath.Join(dir, "domains", mapwriter.UnitFile("billing"))
	if err := os.Remove(domainPage); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(domainPage, "blocker"), 0o755); err != nil {
		t.Fatal(err)
	}
	repos[0].SHA = "bbb"
	if err := mapwriter.Write(dir, repos, units, nil); err == nil {
		t.Fatal("mapwriter.Write succeeded although the domain page could not be replaced, want an error")
	}
	after, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("the repository page is gone after a failed write: %v", err)
	}
	if string(after) != string(before) && !strings.Contains(string(after), "Last scanned SHA: bbb") {
		t.Errorf("the repository page is neither the old nor the new one:\n%s", after)
	}
}
