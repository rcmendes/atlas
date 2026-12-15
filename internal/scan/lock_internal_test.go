package scan

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/enrich"
	"github.com/rcmendes/atlas/internal/mapwriter"
	"github.com/rcmendes/atlas/internal/runjournal"
)

// A claim that lands between the scan's lease check and its journal save must not leave both running: the
// check and the save are one step under the enrich-journal lock.
func TestScanStartRacingAClaimNeverLetsBothProceed(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "workspace.yaml"), []byte("repositories:\n  - git@github.com:acme/orders.git\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	unit := core.MapUnit{Key: "acme/a", DisplayName: "a", Kind: "service", Repository: "acme/orders"}
	if err := mapwriter.Write(ws, nil, []core.MapUnit{unit}, nil); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	var claimErr error
	var claimedUnit bool
	afterLeaseCheck = func() {
		go func() {
			defer close(done)
			var out, errb bytes.Buffer
			claimErr = enrich.Claim(ws, enrich.AgentOptions{Lease: time.Hour}, &out, &errb, slog.New(slog.NewTextHandler(io.Discard, nil)))
			claimedUnit = strings.Contains(out.String(), `"lease"`)
		}()
		select {
		case <-done:
		case <-time.After(150 * time.Millisecond):
		}
	}
	t.Cleanup(func() { afterLeaseCheck = func() {} })

	deps := Deps{
		JournalPath:     func(dir string) (string, error) { return runjournal.Path(dir, "scan") },
		LeaseHeld:       func(dir string) (bool, error) { return enrich.LeaseHeld(dir, time.Now) },
		WithJournalLock: enrich.WithJournalLock,
	}
	_, scanErr := startJournal(ws, core.Workspace{Repositories: []domain.RepositoryName{"acme/orders"}}, deps, Options{})
	<-done
	if scanErr == nil && claimErr == nil && claimedUnit {
		t.Fatal("the scan and an agent claim both proceeded")
	}
}
