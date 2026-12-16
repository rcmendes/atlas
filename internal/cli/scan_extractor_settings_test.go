package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
)

// listenerExtractor is a test Extractor that accepts one setting, "annotation", and emits a Unit named after it.
type listenerExtractor struct{ annotation string }

func (listenerExtractor) Name() string       { return "listeners" }
func (listenerExtractor) Stage() ports.Stage { return ports.Structure }
func (listenerExtractor) SettingKeys() []string {
	return []string{"annotation"}
}
func (l listenerExtractor) WithSettings(s ports.Settings) ports.Extractor {
	l.annotation, _ = s["annotation"].(string)
	return l
}
func (l listenerExtractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	if l.annotation == "" {
		return nil, nil
	}
	key, err := domain.UnitKeyOf(v.Name(), "listeners")
	if err != nil {
		return nil, err
	}
	return []domain.UnitFact{{UnitKey: key, Path: "listeners", DisplayName: "listens:" + l.annotation,
		Kind: domain.Library, Provenance: domain.Extracted, Source: ports.Source(v, "listeners", "listeners")}}, nil
}

func scanWithSettings(t *testing.T, section string) (code int, mapJSON, errOut string) {
	t.Helper()
	root, ws, _ := fixture(t)
	yaml := "repositories:\n  - git@github.com:acme/orders.git\n" + section
	write(t, filepath.Join(ws, "workspace.yaml"), yaml)
	defer cli.WithExtractors(listenerExtractor{})()
	code, _, errOut = scanCLI(root, ws)
	raw, _ := os.ReadFile(filepath.Join(ws, "map.json"))
	return code, string(raw), errOut
}

func TestScanStopsOnSettingsForAnUnknownExtractor(t *testing.T) {
	code, _, errOut := scanWithSettings(t, "extractors:\n  nosuch:\n    annotation: X\n")
	if code == 0 || !strings.Contains(errOut, "nosuch") {
		t.Fatalf("scan exit %d, want an error naming nosuch:\n%s", code, errOut)
	}
}

func TestScanStopsOnAnUnknownKeyOfAKnownExtractor(t *testing.T) {
	code, _, errOut := scanWithSettings(t, "extractors:\n  listeners:\n    anotation: X\n")
	if code == 0 || !strings.Contains(errOut, "listeners") || !strings.Contains(errOut, "anotation") {
		t.Fatalf("scan exit %d, want an error naming listeners and anotation:\n%s", code, errOut)
	}
}

func TestAnExtractorReadsItsSettingsAndItsFactReachesTheMap(t *testing.T) {
	code, m, errOut := scanWithSettings(t, "extractors:\n  listeners:\n    annotation: KafkaListener\n")
	if code != 0 || !strings.Contains(m, "listens:KafkaListener") {
		t.Fatalf("scan exit %d, map lacks the fact:\n%s\n%s", code, errOut, m)
	}
}

func TestScanWithoutTheExtractorsSectionBehavesAsBefore(t *testing.T) {
	code, m, errOut := scanWithSettings(t, "")
	if code != 0 || strings.Contains(m, "listens:") {
		t.Fatalf("scan exit %d, want a clean scan with no listener fact:\n%s\n%s", code, errOut, m)
	}
}
