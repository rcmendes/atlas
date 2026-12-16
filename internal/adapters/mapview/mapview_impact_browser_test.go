package mapview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// impactEntry is one row of the drawer's impact lists, as the page marks it.
type impactEntry struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Direct string `json:"direct"`
	Group  string `json:"group"`
}

// impactPage serves raw as the Map and returns a browser context opened on the page.
func impactPage(t *testing.T, raw []byte) context.Context {
	t.Helper()
	chrome := chromeAvailable()
	if chrome == "" {
		t.Skip("Chrome or Chromium not found: skipping the Map view browser test")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "map.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: Handler(dir, "tok", ln.Addr().(*net.TCPAddr).Port), ReadHeaderTimeout: time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("serve: %v", err)
		}
	}()
	t.Cleanup(func() {
		if err := srv.Close(); err != nil {
			t.Errorf("close server: %v", err)
		}
	})

	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(),
		append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(chrome))...)
	t.Cleanup(cancelAlloc)
	ctx, cancel := chromedp.NewContext(alloc)
	t.Cleanup(cancel)
	if err := chromedp.Do(ctx, chromedp.Navigate("about:blank")); err != nil { // starts the browser, which a timeout must not wrap
		t.Fatal(err)
	}
	ctx, cancelT := context.WithTimeout(ctx, 60*time.Second)
	t.Cleanup(cancelT)
	if err := chromedp.Do(ctx,
		chromedp.Navigate("http://"+ln.Addr().String()+"/#token=tok"),
		chromedp.WaitVisible(`#tab-index`),
		chromedp.Click(`#tab-index`),
		chromedp.WaitVisible(`#units tbody tr`),
	); err != nil {
		t.Fatal(err)
	}
	return ctx
}

// showImpact selects the Unit named name in the index and presses Show impact.
func showImpact(ctx context.Context, t *testing.T, name string) {
	t.Helper()
	if err := chromedp.Do(ctx,
		chromedp.Click(fmt.Sprintf(`//td[normalize-space(.)=%q]`, name)),
		chromedp.WaitVisible(`#drawer`),
		chromedp.Click(`//*[@id="drawer"]//button[normalize-space(.)="Show impact"]`),
		chromedp.WaitVisible(`#impact-chip`),
	); err != nil {
		t.Fatal(err)
	}
}

// impactEntries reads the drawer's impact rows.
func impactEntries(ctx context.Context, t *testing.T) []impactEntry {
	t.Helper()
	const probe = `[...document.querySelectorAll('#drawer li[data-impact]')].map(li => ({
	  name: li.querySelector('button, span').textContent, kind: li.dataset.impact, direct: li.dataset.direct,
	  group: li.closest('section').querySelector('h3').textContent}))`
	got, err := chromedp.Run(ctx, chromedp.Evaluate[[]impactEntry](probe))
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(got, func(i, j int) bool { return got[i].Name < got[j].Name })
	return got
}

// impactMap is a Map with a build-time chain four deep, a runtime cycle that reaches into it, and a Client library.
//
//	Lib 0 <- Lib 1 <- Lib 2 <- Lib 3 <- Lib 4 (each Depends on the one before)
//	Cycle X calls Cycle Y, Y calls Z, Z calls X; X also calls Lib 2
//	Wrapper (a Client library) wraps Ledger Svc; Shell depends on Wrapper
func impactMap(t *testing.T) []byte {
	t.Helper()
	key := func(n string) string { return "acme-co/impact::" + n }
	unit := func(name, kind string, rel map[string]any) map[string]any {
		u := map[string]any{"key": key(name), "displayName": name, "kind": kind, "repository": "acme-co/impact", "path": name}
		for k, v := range rel {
			u[k] = v
		}
		return u
	}
	dep := func(to string) []map[string]any { return []map[string]any{{"to": key(to)}} }
	call := func(tos ...string) []map[string]any {
		var out []map[string]any
		for _, to := range tos {
			out = append(out, map[string]any{"to": key(to), "via": "HTTP", "provenance": "Extracted"})
		}
		return out
	}
	units := []map[string]any{
		unit("Lib 0", "Library", nil),
		unit("Lib 1", "Library", map[string]any{"dependsOn": dep("Lib 0")}),
		unit("Lib 2", "Library", map[string]any{"dependsOn": dep("Lib 1")}),
		unit("Lib 3", "Library", map[string]any{"dependsOn": dep("Lib 2")}),
		unit("Lib 4", "Library", map[string]any{"dependsOn": dep("Lib 3")}),
		unit("Cycle X", "Service", map[string]any{"calls": call("Cycle Y", "Lib 2")}),
		unit("Cycle Y", "Service", map[string]any{"calls": call("Cycle Z")}),
		unit("Cycle Z", "Service", map[string]any{"calls": call("Cycle X")}),
		unit("Ledger Svc", "Service", nil),
		unit("Wrapper", "Library", map[string]any{"wraps": []map[string]any{{"to": key("Ledger Svc"), "provenance": "Extracted"}}}),
		unit("Shell", "App", map[string]any{"dependsOn": dep("Wrapper")}),
	}
	raw, err := json.Marshal(map[string]any{"repositories": []map[string]any{{"name": "acme-co/impact"}}, "units": units})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestShowImpactSeparatesBuildTimeFromRuntimeInBrowser(t *testing.T) {
	ctx := impactPage(t, impactMap(t))
	showImpact(ctx, t, "Lib 0")

	const build, runtime = "Impact: rebuild risk (Depends on, Bundles)", "Impact: runtime risk (Calls, Publishes / Consumes, one hop)"
	want := []impactEntry{
		{"Cycle X", "runtime", "true", runtime}, // calls Lib 2, which is reached; Cycle Y and Z are two hops away
		{"Lib 1", "build", "true", build},
		{"Lib 2", "build", "false", build},
		{"Lib 3", "build", "false", build},
		{"Lib 4", "build", "false", build},
	}
	if got := impactEntries(ctx, t); !reflect.DeepEqual(got, want) {
		t.Errorf("impact of Lib 0 = %+v, want %+v", got, want)
	}
}

func TestShowImpactTreatsClientLibraryUsersAsUsersOfTheServiceInBrowser(t *testing.T) {
	ctx := impactPage(t, impactMap(t))
	showImpact(ctx, t, "Ledger Svc")

	// Wrapper wraps Ledger Svc and Shell depends on Wrapper, so both are direct users of the Service unit.
	const runtime = "Impact: runtime risk (Calls, Publishes / Consumes, one hop)"
	want := []impactEntry{
		{"Shell", "runtime", "true", runtime},
		{"Wrapper", "runtime", "true", runtime},
	}
	if got := impactEntries(ctx, t); !reflect.DeepEqual(got, want) {
		t.Errorf("impact of Ledger Svc = %+v, want %+v", got, want)
	}
}

// unitSpec is a Unit of a small fixture Map, with the names of the Units each Relationship points at.
type unitSpec struct {
	name, kind                       string
	dependsOn, bundles, calls, wraps []string
	topics                           []topicSpec
}

// topicSpec is a Publishes / Consumes entry; an empty direction is a Topic named by deployment config only.
type topicSpec struct{ name, direction string }

func publishes(topics ...string) []topicSpec { return topicSpecs("publishes", topics) }
func consumes(topics ...string) []topicSpec  { return topicSpecs("consumes", topics) }
func topicSpecs(direction string, topics []string) []topicSpec {
	out := make([]topicSpec, 0, len(topics))
	for _, n := range topics {
		out = append(out, topicSpec{n, direction})
	}
	return out
}

// specMap returns a Map holding specs, every Unit in one Repository.
func specMap(t *testing.T, specs ...unitSpec) []byte {
	t.Helper()
	key := func(n string) string { return "acme-co/spec::" + n }
	edges := func(names []string, extra map[string]any) []map[string]any {
		var out []map[string]any
		for _, n := range names {
			e := map[string]any{"to": key(n)}
			for k, v := range extra {
				e[k] = v
			}
			out = append(out, e)
		}
		return out
	}
	units := make([]map[string]any, 0, len(specs))
	for _, s := range specs {
		u := map[string]any{"key": key(s.name), "displayName": s.name, "kind": s.kind, "repository": "acme-co/spec", "path": s.name}
		if len(s.dependsOn) > 0 {
			u["dependsOn"] = edges(s.dependsOn, nil)
		}
		if len(s.bundles) > 0 {
			u["bundles"] = edges(s.bundles, nil)
		}
		if len(s.calls) > 0 {
			u["calls"] = edges(s.calls, map[string]any{"via": "HTTP", "provenance": "Extracted"})
		}
		if len(s.wraps) > 0 {
			u["wraps"] = edges(s.wraps, map[string]any{"provenance": "Extracted"})
		}
		var topics []map[string]any
		for _, tp := range s.topics {
			e := map[string]any{"name": tp.name, "provenance": "Inferred"}
			if tp.direction != "" {
				e["direction"], e["joinKey"] = tp.direction, "topic"
			}
			topics = append(topics, e)
		}
		if topics != nil {
			u["publishesConsumes"] = topics
		}
		units = append(units, u)
	}
	raw, err := json.Marshal(map[string]any{"repositories": []map[string]any{{"name": "acme-co/spec"}}, "units": units})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// The two groups the drawer lists the impact in.
const (
	impactBuildGroup   = "Impact: rebuild risk (Depends on, Bundles)"
	impactRuntimeGroup = "Impact: runtime risk (Calls, Publishes / Consumes, one hop)"
)

func TestShowImpactDoesNotListASiblingProviderInBrowser(t *testing.T) {
	// A and Sibling both depend on Lib 0: Sibling is a provider's other user, not something A's change reaches.
	ctx := impactPage(t, specMap(t,
		unitSpec{name: "Lib 0", kind: "Library"},
		unitSpec{name: "A", kind: "Library", dependsOn: []string{"Lib 0"}},
		unitSpec{name: "Sibling", kind: "Library", dependsOn: []string{"Lib 0"}},
		unitSpec{name: "User of A", kind: "App", dependsOn: []string{"A"}},
	))
	showImpact(ctx, t, "A")

	want := []impactEntry{{"User of A", "build", "true", impactBuildGroup}}
	if got := impactEntries(ctx, t); !reflect.DeepEqual(got, want) {
		t.Errorf("impact of A = %+v, want %+v", got, want)
	}
}

func TestShowImpactFollowsABundlesEdgeInTheChainInBrowser(t *testing.T) {
	// Pack bundles Mid, which is reached through Depends on; Outer depends on Pack.
	ctx := impactPage(t, specMap(t,
		unitSpec{name: "Core", kind: "Library"},
		unitSpec{name: "Mid", kind: "Library", dependsOn: []string{"Core"}},
		unitSpec{name: "Pack", kind: "App", bundles: []string{"Mid"}},
		unitSpec{name: "Outer", kind: "App", dependsOn: []string{"Pack"}},
	))
	showImpact(ctx, t, "Core")

	want := []impactEntry{
		{"Mid", "build", "true", impactBuildGroup},
		{"Outer", "build", "false", impactBuildGroup},
		{"Pack", "build", "false", impactBuildGroup},
	}
	if got := impactEntries(ctx, t); !reflect.DeepEqual(got, want) {
		t.Errorf("impact of Core = %+v, want %+v", got, want)
	}
}

func TestShowImpactTreatsClientLibraryUsersAsUsersOfAServiceReachedThroughTheChainInBrowser(t *testing.T) {
	// Base is not the Service: Svc depends on Base, so Svc is only reached through the chain.
	// Cli wraps Svc and Cli User depends on Cli, so both are direct users of Svc.
	ctx := impactPage(t, specMap(t,
		unitSpec{name: "Base", kind: "Library"},
		unitSpec{name: "Svc", kind: "Service", dependsOn: []string{"Base"}},
		unitSpec{name: "Cli", kind: "Library", wraps: []string{"Svc"}},
		unitSpec{name: "Cli User", kind: "App", dependsOn: []string{"Cli"}},
	))
	showImpact(ctx, t, "Base")

	want := []impactEntry{
		{"Cli", "runtime", "true", impactRuntimeGroup},
		{"Cli User", "runtime", "true", impactRuntimeGroup},
		{"Svc", "build", "true", impactBuildGroup},
	}
	if got := impactEntries(ctx, t); !reflect.DeepEqual(got, want) {
		t.Errorf("impact of Base = %+v, want %+v", got, want)
	}
}

func TestShowImpactListsAUnitReachedBothWaysOnceAsBuildTimeInBrowser(t *testing.T) {
	// Dual depends on Base (build-time) and calls Mid, which the build-time chain reaches (runtime).
	ctx := impactPage(t, specMap(t,
		unitSpec{name: "Base", kind: "Library"},
		unitSpec{name: "Mid", kind: "Library", dependsOn: []string{"Base"}},
		unitSpec{name: "Dual", kind: "Service", dependsOn: []string{"Base"}, calls: []string{"Mid"}},
	))
	showImpact(ctx, t, "Base")

	want := []impactEntry{
		{"Dual", "build", "true", impactBuildGroup},
		{"Mid", "build", "true", impactBuildGroup},
	}
	if got := impactEntries(ctx, t); !reflect.DeepEqual(got, want) {
		t.Errorf("impact of Base = %+v, want %+v", got, want)
	}
}

// bigImpactMap is a Map with a build-time chain of n Libraries, and a Service calling each of them.
func bigImpactMap(t *testing.T, n int) []byte {
	t.Helper()
	key := func(p string, i int) string { return fmt.Sprintf("acme-co/big::%s%03d", p, i) }
	units := make([]map[string]any, 0, 2*n+1)
	for i := 0; i <= n; i++ {
		u := map[string]any{"key": key("lib", i), "displayName": fmt.Sprintf("Lib %03d", i), "kind": "Library", "repository": "acme-co/big", "path": fmt.Sprintf("lib%03d", i)}
		if i > 0 {
			u["dependsOn"] = []map[string]any{{"to": key("lib", i-1)}}
		}
		units = append(units, u)
	}
	for i := 1; i <= n; i++ {
		units = append(units, map[string]any{"key": key("svc", i), "displayName": fmt.Sprintf("Svc %03d", i), "kind": "Service", "repository": "acme-co/big", "path": fmt.Sprintf("svc%03d", i),
			"calls": []map[string]any{{"to": key("lib", i), "via": "HTTP", "provenance": "Extracted"}}})
	}
	raw, err := json.Marshal(map[string]any{"repositories": []map[string]any{{"name": "acme-co/big"}}, "units": units})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestShowImpactStaysResponsiveWithAFewHundredUnitsInBrowser(t *testing.T) {
	const n = 300
	ctx := impactPage(t, bigImpactMap(t, n))
	start := time.Now()
	showImpact(ctx, t, "Lib 000")
	if _, err := chromedp.Run(ctx, chromedp.Poll[bool](fmt.Sprintf(`document.querySelectorAll('#drawer li[data-impact]').length === %d`, 2*n))); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("Show impact on %d Units took %v, want under 10s", 2*n, took)
	}
	// The graph draws the whole impact set too, and the page still answers afterwards.
	if err := chromedp.Do(ctx, chromedp.Click(`#tab-graph`)); err != nil {
		t.Fatal(err)
	}
	if _, err := chromedp.Run(ctx, chromedp.Poll[bool](fmt.Sprintf(`document.getElementById('cy').getAttribute('data-units') === '%d'`, 2*n+1))); err != nil {
		t.Fatal(err)
	}
	if got, err := chromedp.Run(ctx, chromedp.Evaluate[int](`1 + 1`)); err != nil || got != 2 {
		t.Errorf("page unresponsive after drawing the impact: got %d, err %v", got, err)
	}
}

func TestShowImpactAddsConsumersOfAReachedUnitsTopicsOneHopInBrowser(t *testing.T) {
	// Lib is reached by its build-time user Pub, which publishes T. Sub consumes T and publishes U, which Far consumes.
	// Upstream publishes S, which Pub consumes: providers are not walked backwards.
	ctx := impactPage(t, specMap(t,
		unitSpec{name: "Lib", kind: "Library"},
		unitSpec{name: "Pub", kind: "Service", dependsOn: []string{"Lib"}, topics: append(publishes("T"), consumes("S")...)},
		unitSpec{name: "Sub", kind: "Service", topics: append(consumes("T"), publishes("U")...)},
		unitSpec{name: "Far", kind: "Service", topics: consumes("U")},
		unitSpec{name: "Upstream", kind: "Service", topics: publishes("S")},
	))
	showImpact(ctx, t, "Lib")

	want := []impactEntry{
		{"Pub", "build", "true", impactBuildGroup},
		{"Sub", "runtime", "true", impactRuntimeGroup},
	}
	if got := impactEntries(ctx, t); !reflect.DeepEqual(got, want) {
		t.Errorf("impact of Lib = %+v, want %+v", got, want)
	}
}

func TestShowImpactListsConsumersOfTheSelectedUnitsOwnTopicsInBrowser(t *testing.T) {
	ctx := impactPage(t, specMap(t,
		unitSpec{name: "Pub", kind: "Service", topics: publishes("T")},
		unitSpec{name: "Sub", kind: "Service", topics: consumes("T")},
		unitSpec{name: "Other Pub", kind: "Service", topics: publishes("T")},
	))
	showImpact(ctx, t, "Pub")

	want := []impactEntry{{"Sub", "runtime", "true", impactRuntimeGroup}}
	if got := impactEntries(ctx, t); !reflect.DeepEqual(got, want) {
		t.Errorf("impact of Pub = %+v, want %+v", got, want)
	}
}

func TestShowImpactIgnoresTopicsWithoutADirectionInBrowser(t *testing.T) {
	// A Topic named only by deployment config says nothing about who publishes and who consumes.
	ctx := impactPage(t, specMap(t,
		unitSpec{name: "Pub", kind: "Service", topics: []topicSpec{{"T", ""}}},
		unitSpec{name: "Sub", kind: "Service", topics: []topicSpec{{"T", ""}}},
		unitSpec{name: "Dir Sub", kind: "Service", topics: consumes("T")},
	))
	showImpact(ctx, t, "Pub")

	if got := impactEntries(ctx, t); len(got) != 0 {
		t.Errorf("impact of Pub = %+v, want none", got)
	}
}

func TestShowImpactListsATopicConsumerReachedBuildTimeOnceAsBuildInBrowser(t *testing.T) {
	ctx := impactPage(t, specMap(t,
		unitSpec{name: "Base", kind: "Library"},
		unitSpec{name: "Pub", kind: "Service", dependsOn: []string{"Base"}, topics: publishes("T")},
		unitSpec{name: "Sub", kind: "Service", dependsOn: []string{"Base"}, topics: consumes("T")},
	))
	showImpact(ctx, t, "Base")

	want := []impactEntry{
		{"Pub", "build", "true", impactBuildGroup},
		{"Sub", "build", "true", impactBuildGroup},
	}
	if got := impactEntries(ctx, t); !reflect.DeepEqual(got, want) {
		t.Errorf("impact of Base = %+v, want %+v", got, want)
	}
}

func TestShowImpactDoesNotTreatAnUndirectedTopicEntryAsAConsumerInBrowser(t *testing.T) {
	// Cfg names T in deployment config only; it is no consumer of what Pub publishes.
	ctx := impactPage(t, specMap(t,
		unitSpec{name: "Pub", kind: "Service", topics: publishes("T")},
		unitSpec{name: "Cfg", kind: "Service", topics: []topicSpec{{"T", ""}}},
	))
	showImpact(ctx, t, "Pub")

	if got := impactEntries(ctx, t); len(got) != 0 {
		t.Errorf("impact of Pub = %+v, want none", got)
	}
}

func TestShowImpactDoesNotFollowACallsUsersTopicsInBrowser(t *testing.T) {
	// B calls A (runtime, one hop) and publishes T; C consumes T, which is a second runtime hop.
	ctx := impactPage(t, specMap(t,
		unitSpec{name: "A", kind: "Service"},
		unitSpec{name: "B", kind: "Service", calls: []string{"A"}, topics: publishes("T")},
		unitSpec{name: "C", kind: "Service", topics: consumes("T")},
	))
	showImpact(ctx, t, "A")

	want := []impactEntry{{"B", "runtime", "true", impactRuntimeGroup}}
	if got := impactEntries(ctx, t); !reflect.DeepEqual(got, want) {
		t.Errorf("impact of A = %+v, want %+v", got, want)
	}
}

func TestShowImpactDoesNotFollowATopicConsumersCallsUsersInBrowser(t *testing.T) {
	// C consumes what A publishes (one hop); D calls C, which is a second runtime hop.
	ctx := impactPage(t, specMap(t,
		unitSpec{name: "A", kind: "Service", topics: publishes("T")},
		unitSpec{name: "C", kind: "Service", topics: consumes("T")},
		unitSpec{name: "D", kind: "Service", calls: []string{"C"}},
	))
	showImpact(ctx, t, "A")

	want := []impactEntry{{"C", "runtime", "true", impactRuntimeGroup}}
	if got := impactEntries(ctx, t); !reflect.DeepEqual(got, want) {
		t.Errorf("impact of A = %+v, want %+v", got, want)
	}
}
