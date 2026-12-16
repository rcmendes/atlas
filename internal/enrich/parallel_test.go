package enrich_test

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/enrich"
	"github.com/rcmendes/atlas/internal/mapwriter"
)

// concurrencyProvider is a fake provider that records how many calls overlap. Each call waits until `width`
// calls are in flight (or a timeout), so a pool that could run `width` at once does, and a pool that runs more
// shows up in max.
type concurrencyProvider struct {
	width int

	mu       sync.Mutex
	inflight int
	max      int
	calls    map[string]int
	reached  chan struct{}
	once     sync.Once
}

func newConcurrencyProvider(width int) *concurrencyProvider {
	return &concurrencyProvider{width: width, calls: map[string]int{}, reached: make(chan struct{})}
}

func (p *concurrencyProvider) Profile(_ context.Context, in []byte) ([]byte, error) {
	key := unitOf(in)
	p.mu.Lock()
	p.inflight++
	p.max = max(p.max, p.inflight)
	p.calls[key]++
	if p.inflight >= p.width {
		p.once.Do(func() { close(p.reached) })
	}
	p.mu.Unlock()

	select {
	case <-p.reached:
	case <-time.After(2 * time.Second):
	}
	time.Sleep(10 * time.Millisecond)

	p.mu.Lock()
	p.inflight--
	p.mu.Unlock()
	return []byte(fmt.Sprintf(`{"purpose":%q,"capabilities":["Work"],"owningTeam":"team-a","stack":["Go"],"components":{}}`, key)), nil
}

func unitKeys(n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = fmt.Sprintf("acme/u%02d", i)
	}
	return keys
}

func TestEnrichmentCallsTheProviderForFourUnitsAtOnceByDefaultAndNoMore(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, unitKeys(12)...)
	p := newConcurrencyProvider(4)
	if err := enrich.Run(context.Background(), ws, enrich.Selection{}, provide(p), enrich.Options{}, &bytes.Buffer{}, &bytes.Buffer{}, quiet); err != nil {
		t.Fatalf("enrich.Run: %v", err)
	}
	if p.max != 4 {
		t.Errorf("most provider calls in flight at once = %d, want 4", p.max)
	}
}

func TestEnrichmentCallsTheProviderForNUnitsAtOnceWithJobsN(t *testing.T) {
	for _, n := range []int{1, 2, 6} {
		t.Run(fmt.Sprint("jobs=", n), func(t *testing.T) {
			ownHome(t)
			ws := workspaceWith(t, unitKeys(12)...)
			p := newConcurrencyProvider(n)
			if err := enrich.Run(context.Background(), ws, enrich.Selection{}, provide(p), enrich.Options{Jobs: n}, &bytes.Buffer{}, &bytes.Buffer{}, quiet); err != nil {
				t.Fatalf("enrich.Run with Jobs %d: %v", n, err)
			}
			if p.max != n {
				t.Errorf("most provider calls in flight at once with Jobs %d = %d, want %d", n, p.max, n)
			}
		})
	}
}

func TestEveryProfileReachesTheMapExactlyOnceWhateverOrderTheRepliesArriveIn(t *testing.T) {
	ownHome(t)
	keys := unitKeys(8)
	ws := workspaceWith(t, keys...)
	// The first Unit asked is the slowest to reply, so replies arrive in reverse order of the calls.
	var mu sync.Mutex
	asked := 0
	calls := map[string]int{}
	p := providerFunc(func(_ context.Context, in []byte) ([]byte, error) {
		key := unitOf(in)
		mu.Lock()
		n := asked
		asked++
		calls[key]++
		mu.Unlock()
		time.Sleep(time.Duration(len(keys)-n) * 15 * time.Millisecond)
		return []byte(fmt.Sprintf(`{"purpose":%q,"capabilities":["Work"],"owningTeam":"team-a","stack":["Go"],"components":{}}`, key)), nil
	})
	if err := enrich.Run(context.Background(), ws, enrich.Selection{}, provide(p), enrich.Options{Jobs: len(keys)}, &bytes.Buffer{}, &bytes.Buffer{}, quiet); err != nil {
		t.Fatalf("enrich.Run: %v", err)
	}
	m, ok := mapwriter.Read(ws)
	if !ok {
		t.Fatal("mapwriter.Read: no Map")
	}
	if len(m.Units) != len(keys) {
		t.Fatalf("Units in the Map = %d, want %d", len(m.Units), len(keys))
	}
	for _, u := range m.Units {
		if calls[string(u.Key)] != 1 {
			t.Errorf("provider calls for %s = %d, want 1", u.Key, calls[string(u.Key)])
		}
		if u.Profile == nil || u.Profile.Purpose != string(u.Key) {
			t.Errorf("profile of %s = %+v, want the one the provider wrote for it", u.Key, u.Profile)
		}
	}
}
