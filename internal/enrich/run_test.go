package enrich_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/enrich"
	"github.com/rcmendes/atlas/internal/mapwriter"
	"github.com/rcmendes/atlas/internal/ports"
	"github.com/rcmendes/atlas/internal/runjournal"
)

const profileReply = `{"purpose":"Does work","capabilities":["Work"],"owningTeam":"team-a","stack":["Go"],"components":{}}`

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// ownHome points HOME at a temp folder, so Run journals never touch the real ~/.atlas.
func ownHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
}

// workspaceWith writes a Map holding one Unit per key: a Unit whose key starts "descriptor/" has a profile
// stated in a Descriptor, one that starts "current/" has a current Extracted profile, the rest have none.
func workspaceWith(t *testing.T, keys ...string) string {
	t.Helper()
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "workspace.yaml"), []byte("repositories:\n  - git@github.com:acme/orders.git\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var units []core.MapUnit
	for _, k := range keys {
		u := core.MapUnit{Key: domain.UnitKey(k), DisplayName: k, Kind: "service", Repository: "acme/orders"}
		switch {
		case len(k) > 11 && k[:11] == "descriptor/":
			u.Profile = &core.StoredProfile{UnitProfile: domain.UnitProfile{Purpose: "stated"}, Provenance: domain.Descriptor}
		case len(k) > 8 && k[:8] == "current/":
			u.Profile = &core.StoredProfile{UnitProfile: domain.UnitProfile{Purpose: "kept"}, Provenance: domain.Extracted}
		}
		units = append(units, u)
	}
	if err := mapwriter.Write(ws, nil, units, nil); err != nil {
		t.Fatal(err)
	}
	return ws
}

// providerFunc adapts a function to the provider the use case calls.
type providerFunc func(ctx context.Context, in []byte) ([]byte, error)

func (f providerFunc) Profile(ctx context.Context, in []byte) ([]byte, error) { return f(ctx, in) }

func provide(p ports.ProfileProvider) func(core.Enrichment) (ports.ProfileProvider, error) {
	return func(core.Enrichment) (ports.ProfileProvider, error) { return p, nil }
}

func journalItems(t *testing.T, ws string) []runjournal.Item {
	t.Helper()
	path, err := runjournal.Path(ws, "enrich")
	if err != nil {
		t.Fatal(err)
	}
	j, err := runjournal.Read(path)
	if err != nil {
		t.Fatalf("runjournal.Read(%s): %v", path, err)
	}
	return j.Items
}

func TestEnrichmentQueuesOneWorkItemPerPendingUnitAndNoneForCurrentOrDescriptorProfiles(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a", "acme/b", "acme/c", "current/d", "descriptor/e")
	var queued []string
	p := providerFunc(func(context.Context, []byte) ([]byte, error) {
		if queued == nil {
			for _, it := range journalItems(t, ws) {
				queued = append(queued, it.Name)
			}
		}
		return []byte(profileReply), nil
	})
	err := enrich.Run(context.Background(), ws, enrich.Selection{}, provide(p), enrich.Options{}, &bytes.Buffer{}, &bytes.Buffer{}, quiet)
	if err != nil {
		t.Fatalf("enrich.Run: %v", err)
	}
	slices.Sort(queued)
	if want := []string{"acme/a", "acme/b", "acme/c"}; !slices.Equal(queued, want) {
		t.Errorf("Work items queued in the Run journal = %v, want %v", queued, want)
	}
}

// crashOn returns a provider that replies to every call but the nth, where the process "crashes": the
// panic stands for the process dying, so nothing after the call runs.
func crashOn(n int, calls *[]string) providerFunc {
	return func(_ context.Context, in []byte) ([]byte, error) {
		*calls = append(*calls, unitOf(in))
		if len(*calls) == n {
			panic("simulated crash")
		}
		return []byte(profileReply), nil
	}
}

// unitOf reads the key of the Unit a provider was asked to profile.
func unitOf(in []byte) string {
	var u struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(in, &u); err != nil {
		panic(err)
	}
	return u.Key
}

// runCrashing runs Enrichment and returns after the simulated crash, as if the process had died.
func runCrashing(t *testing.T, ws string, sel enrich.Selection, p ports.ProfileProvider, opts enrich.Options) {
	t.Helper()
	defer func() {
		if r := recover(); r != "simulated crash" {
			t.Fatalf("enrich.Run: recovered %v, want the simulated crash", r)
		}
	}()
	err := enrich.Run(context.Background(), ws, sel, provide(p), opts, &bytes.Buffer{}, &bytes.Buffer{}, quiet)
	t.Fatalf("enrich.Run returned %v, want it to crash", err)
}

// profiled lists the keys of the Units that hold a Unit profile in the Map.
func profiled(t *testing.T, ws string) []string {
	t.Helper()
	m, ok := mapwriter.Read(ws)
	if !ok {
		t.Fatal("mapwriter.Read: no Map")
	}
	var keys []string
	for _, u := range m.Units {
		if u.Profile != nil {
			keys = append(keys, string(u.Key))
		}
	}
	return keys
}

func TestACrashOnTheThirdUnitKeepsTheFirstTwoProfilesInTheMap(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a", "acme/b", "acme/c")
	var calls []string
	runCrashing(t, ws, enrich.Selection{}, crashOn(3, &calls), enrich.Options{})
	if got, want := profiled(t, ws), []string{"acme/a", "acme/b"}; !slices.Equal(got, want) {
		t.Errorf("Units with a profile after the crash = %v, want %v", got, want)
	}
}

// ownerGone marks the Run journal as left by a process that has died, as a real crash does.
func ownerGone(t *testing.T, ws string) {
	t.Helper()
	path, err := runjournal.Path(ws, "enrich")
	if err != nil {
		t.Fatal(err)
	}
	j, err := runjournal.Read(path)
	if err != nil {
		t.Fatalf("runjournal.Read(%s): %v", path, err)
	}
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	j.Owner = &runjournal.Owner{PID: dead.Process.Pid}
	if err := j.Save(); err != nil {
		t.Fatal(err)
	}
}

func TestResumeAfterACrashCallsTheProviderOnlyForTheUnfinishedUnit(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a", "acme/b", "acme/c")
	var calls []string
	// --all queues every Unit, so only the journal can tell which ones are still to do.
	all := enrich.Selection{All: true}
	runCrashing(t, ws, all, crashOn(3, &calls), enrich.Options{})
	ownerGone(t, ws)

	var resumed []string
	p := providerFunc(func(_ context.Context, in []byte) ([]byte, error) {
		resumed = append(resumed, unitOf(in))
		return []byte(profileReply), nil
	})
	if err := enrich.Run(context.Background(), ws, all, provide(p), enrich.Options{Resume: true}, &bytes.Buffer{}, &bytes.Buffer{}, quiet); err != nil {
		t.Fatalf("enrich.Run with Resume: %v", err)
	}
	if want := []string{"acme/c"}; !slices.Equal(resumed, want) {
		t.Errorf("Units the provider was called for after --resume = %v, want %v", resumed, want)
	}
	if got, want := profiled(t, ws), []string{"acme/a", "acme/b", "acme/c"}; !slices.Equal(got, want) {
		t.Errorf("Units with a profile after --resume = %v, want %v", got, want)
	}
}

func TestTwoWritersApplyingAtOnceNeverLoseEitherProfile(t *testing.T) {
	ownHome(t)
	for round := 0; round < 25; round++ {
		ws := workspaceWith(t, "acme/a", "acme/b")
		start := make(chan struct{})
		errs := make(chan error, 2)
		for _, key := range []domain.UnitKey{"acme/a", "acme/b"} {
			go func() {
				<-start
				errs <- enrich.Apply(ws, key, strings.NewReader(profileReply), quiet)
			}()
		}
		close(start)
		for range 2 {
			if err := <-errs; err != nil {
				t.Fatalf("enrich.Apply: %v", err)
			}
		}
		if got, want := profiled(t, ws), []string{"acme/a", "acme/b"}; !slices.Equal(got, want) {
			t.Fatalf("round %d: Units with a profile after two concurrent applies = %v, want %v", round, got, want)
		}
	}
}

func TestResumeDropsAPendingUnitThatGainedADescriptorProfileSinceTheCrash(t *testing.T) {
	ownHome(t)
	ws := workspaceWith(t, "acme/a", "acme/b", "acme/c")
	var calls []string
	all := enrich.Selection{All: true}
	runCrashing(t, ws, all, crashOn(3, &calls), enrich.Options{})
	ownerGone(t, ws)

	// Between the crash and the resume, a Descriptor starts stating the profile of acme/c.
	m, ok := mapwriter.Read(ws)
	if !ok {
		t.Fatal("mapwriter.Read: no Map")
	}
	for i := range m.Units {
		if m.Units[i].Key == "acme/c" {
			m.Units[i].Profile = &core.StoredProfile{UnitProfile: domain.UnitProfile{Purpose: "stated"}, Provenance: domain.Descriptor}
		}
	}
	if err := mapwriter.Write(ws, m.Repositories, m.Units, m.History); err != nil {
		t.Fatal(err)
	}

	var resumed []string
	p := providerFunc(func(_ context.Context, in []byte) ([]byte, error) {
		resumed = append(resumed, unitOf(in))
		return []byte(profileReply), nil
	})
	if err := enrich.Run(context.Background(), ws, all, provide(p), enrich.Options{Resume: true}, &bytes.Buffer{}, &bytes.Buffer{}, quiet); err != nil {
		t.Fatalf("enrich.Run with Resume: %v", err)
	}
	if len(resumed) != 0 {
		t.Errorf("Units the provider was called for after --resume = %v, want none", resumed)
	}
	m, _ = mapwriter.Read(ws)
	for _, u := range m.Units {
		if u.Key == "acme/c" && (u.Profile == nil || u.Profile.Purpose != "stated") {
			t.Errorf("acme/c profile = %+v, want the Descriptor's kept", u.Profile)
		}
	}
}
