package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/mapwriter"
)

// overlapProvider is a fake provider that records the most calls in flight at once.
type overlapProvider struct {
	mu       sync.Mutex
	inflight int
	max      int
}

func (p *overlapProvider) Profile(_ context.Context, in []byte) ([]byte, error) {
	p.mu.Lock()
	p.inflight++
	p.max = max(p.max, p.inflight)
	p.mu.Unlock()
	time.Sleep(60 * time.Millisecond)
	p.mu.Lock()
	p.inflight--
	p.mu.Unlock()
	return []byte(`{"purpose":"Does work","capabilities":["Work"],"owningTeam":"team-a","stack":["Go"],"components":{}}`), nil
}

// workspaceWithUnits writes a Map of n Units that have no profile yet.
func workspaceWithUnits(t *testing.T, n int) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	ws := t.TempDir()
	yaml := "profiles:\n  - name: default\n    core:\n      - url: git@github.com:acme/orders.git\nenrichment:\n  provider: anthropic\n  model: some-model\n"
	if err := os.WriteFile(filepath.Join(ws, "workspace.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	var units []core.MapUnit
	for i := range n {
		k := fmt.Sprintf("acme/u%02d", i)
		units = append(units, core.MapUnit{Key: domain.UnitKey(k), DisplayName: k, Kind: "service", Repository: "acme/orders"})
	}
	if err := mapwriter.Write(ws, nil, units, nil); err != nil {
		t.Fatal(err)
	}
	return ws
}

func TestEnrichJobsSetsHowManyUnitsAreEnrichedAtOnce(t *testing.T) {
	for _, c := range []struct {
		args []string
		want int
	}{{nil, 4}, {[]string{"--jobs", "2"}, 2}} {
		ws := workspaceWithUnits(t, 8)
		p := &overlapProvider{}
		withProvider(t, p)
		var out, errb bytes.Buffer
		args := append([]string{"-C", ws, "enrich"}, c.args...)
		if code := RunIO(args, strings.NewReader(""), &out, &errb); code != 0 {
			t.Fatalf("atlas %v: exit %d: %s%s", args, code, out.String(), errb.String())
		}
		if p.max != c.want {
			t.Errorf("atlas %v: most calls in flight = %d, want %d", args, p.max, c.want)
		}
	}
}

func TestEnrichJobsBelowOneIsRefused(t *testing.T) {
	for _, n := range []string{"0", "-2"} {
		ws := workspaceWithUnits(t, 1)
		withProvider(t, &overlapProvider{})
		var out, errb bytes.Buffer
		code := RunIO([]string{"-C", ws, "enrich", "--jobs", n}, strings.NewReader(""), &out, &errb)
		if code == 0 || !strings.Contains(errb.String(), "--jobs") {
			t.Errorf("atlas enrich --jobs %s: exit %d, want a refusal naming --jobs:\n%s", n, code, errb.String())
		}
	}
}
