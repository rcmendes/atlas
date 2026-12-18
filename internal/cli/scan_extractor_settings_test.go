package cli_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/cli"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// settingsExtractor is a test Extractor that accepts one setting, "annotation", and emits a Unit named after
// the Extractor, with a display name made of its prefix and the setting.
type settingsExtractor struct{ name, prefix, annotation string }

func (e settingsExtractor) Name() string        { return e.name }
func (settingsExtractor) Stage() ports.Stage    { return ports.Structure }
func (settingsExtractor) SettingKeys() []string { return []string{"annotation"} }
func (e settingsExtractor) WithSettings(s ports.Settings) ports.Extractor {
	e.annotation, _ = s["annotation"].(string)
	return e
}
func (e settingsExtractor) Extract(v ports.RepositoryView, _ []domain.UnitFact) ([]domain.UnitFact, error) {
	if e.annotation == "" {
		return nil, nil
	}
	key, err := domain.UnitKeyOf(v.Name(), e.name)
	if err != nil {
		return nil, err
	}
	return []domain.UnitFact{{UnitKey: key, Path: e.name, DisplayName: e.prefix + e.annotation,
		Kind: domain.Library, Provenance: domain.Extracted, Source: ports.Source(v, e.name, e.name)}}, nil
}

func listeners() settingsExtractor { return settingsExtractor{name: "listeners", prefix: "listens:"} }
func topics() settingsExtractor    { return settingsExtractor{name: "topics", prefix: "topic:"} }

// plainExtractor is an Extractor that does not implement the optional configuration interface.
type plainExtractor struct{}

func (plainExtractor) Name() string       { return "plain" }
func (plainExtractor) Stage() ports.Stage { return ports.Structure }
func (plainExtractor) Extract(ports.RepositoryView, []domain.UnitFact) ([]domain.UnitFact, error) {
	return nil, nil
}

// settingsFixture is a Workspace with one Repository and the given extractors section; HOME is a temp folder, so
// the Run journal of a scan lands there.
func settingsFixture(t *testing.T, section string) (root, ws string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	root, ws, _ = fixture(t)
	write(t, filepath.Join(ws, "workspace.yaml"), "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\n"+section)
	return root, ws
}

// settingsMapText returns the text of the Map in ws, and whether it exists; any read error but "does not exist" fails.
func settingsMapText(t *testing.T, ws string) (string, bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(ws, "map.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false
	}
	if err != nil {
		t.Fatalf("read map.json: %v", err)
	}
	return string(raw), true
}

func scanWithSettings(t *testing.T, section string, extra ...ports.Extractor) (code int, mapJSON, errOut string) {
	t.Helper()
	root, ws := settingsFixture(t, section)
	if len(extra) == 0 {
		extra = []ports.Extractor{listeners()}
	}
	defer cli.WithExtractors(extra...)()
	code, _, errOut = scanCLI(root, ws)
	m, exists := settingsMapText(t, ws)
	if code == 0 && !exists {
		t.Fatalf("scan exit 0 but wrote no map.json:\n%s", errOut)
	}
	return code, m, errOut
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

func TestScanStopsOnAKeyForAnExtractorThatAcceptsNone(t *testing.T) {
	code, _, errOut := scanWithSettings(t, "extractors:\n  plain:\n    annotation: X\n", plainExtractor{})
	if code == 0 || !strings.Contains(errOut, "plain") || !strings.Contains(errOut, "annotation") ||
		!strings.Contains(errOut, "accepts: none") {
		t.Fatalf("scan exit %d, want an error naming plain, annotation and that it accepts none:\n%s", code, errOut)
	}
}

func TestAnExtractorReadsItsSettingsAndItsFactReachesTheMap(t *testing.T) {
	code, m, errOut := scanWithSettings(t, "extractors:\n  listeners:\n    annotation: KafkaListener\n")
	if code != 0 || !strings.Contains(m, "listens:KafkaListener") {
		t.Fatalf("scan exit %d, map lacks the fact:\n%s\n%s", code, errOut, m)
	}
}

func TestEachExtractorReadsOnlyItsOwnSettings(t *testing.T) {
	both := "extractors:\n  listeners:\n    annotation: KafkaListener\n  topics:\n    annotation: orders.created\n"
	code, m, errOut := scanWithSettings(t, both, listeners(), topics())
	if code != 0 || !strings.Contains(m, "listens:KafkaListener") || !strings.Contains(m, "topic:orders.created") ||
		strings.Contains(m, "listens:orders.created") || strings.Contains(m, "topic:KafkaListener") {
		t.Fatalf("scan exit %d, want each Extractor to emit only its own setting:\n%s\n%s", code, errOut, m)
	}

	code, m, errOut = scanWithSettings(t, "extractors:\n  listeners:\n    annotation: KafkaListener\n", listeners(), topics())
	if code != 0 || !strings.Contains(m, "listens:KafkaListener") || strings.Contains(m, "topic:") {
		t.Fatalf("scan exit %d, want an Extractor with no section left unconfigured:\n%s\n%s", code, errOut, m)
	}
}

func TestScanWithoutTheExtractorsSectionBehavesAsBefore(t *testing.T) {
	code, m, errOut := scanWithSettings(t, "")
	if code != 0 || !strings.Contains(m, `"units"`) || strings.Contains(m, "listens:") {
		t.Fatalf("scan exit %d, want a clean scan with a Map and no listener fact:\n%s\n%s", code, errOut, m)
	}
}

func TestARejectedConfigurationLeavesNoJournalAndNoMapAndDoesNotBlockTheNextScan(t *testing.T) {
	root, ws := settingsFixture(t, "extractors:\n  listeners:\n    anotation: X\n")
	defer cli.WithExtractors(listeners())()
	code, _, errOut := scanCLI(root, ws)
	if code == 0 || !strings.Contains(errOut, "anotation") {
		t.Fatalf("scan exit %d, want the unknown key rejected:\n%s", code, errOut)
	}
	if _, exists := settingsMapText(t, ws); exists {
		t.Error("a rejected configuration must write no map.json")
	}
	journal, err := runjournal.Path(ws, "scan")
	if err != nil {
		t.Fatalf("runjournal.Path: %v", err)
	}
	if _, err := os.Stat(journal); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a rejected configuration must leave no Run journal at %s (stat error: %v)", journal, err)
	}

	write(t, filepath.Join(ws, "workspace.yaml"),
		"profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\nextractors:\n  listeners:\n    annotation: X\n")
	code, _, errOut = scanCLI(root, ws)
	if code != 0 {
		t.Fatalf("the scan after the fix exit %d, want it not blocked:\n%s", code, errOut)
	}
	if m, exists := settingsMapText(t, ws); !exists || !strings.Contains(m, "listens:X") {
		t.Errorf("the scan after the fix should write the Map with the fact:\n%s", m)
	}
}
