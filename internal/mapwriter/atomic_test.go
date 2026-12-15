package mapwriter_test

import (
	"io"
	"os"
	"path/filepath"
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
