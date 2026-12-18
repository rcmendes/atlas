package mapview

import (
	"context"
	"encoding/json"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// wsProfileKeys are the Unit keys of wsProfileMap, in display-name order.
var wsProfileKeys = []string{"acme-co/geo::geo", "acme-co/pay::pay", "acme-co/geo::route", "odd-co/old::stray"}

// wsProfileMap is a Map whose Repositories record the Workspace profiles that list them.
//
//	acme-co/pay (payments): Pay Svc
//	acme-co/geo (geo): Geo Svc, Route Svc (deployed from acme-co/ops)
//	acme-co/ops (payments): no Unit of its own
//	odd-co/old (no profile): Stray Svc
func wsProfileMap(t *testing.T) []byte {
	t.Helper()
	unit := func(key, name, repo string, deployedFrom ...string) map[string]any {
		u := map[string]any{"key": key, "displayName": name, "kind": "Service", "repository": repo, "path": strings.SplitN(key, "::", 2)[1]}
		var deps []map[string]any
		for _, r := range deployedFrom {
			deps = append(deps, map[string]any{"tool": "kubernetes", "unit": key, "source": map[string]any{"repository": r, "location": "deploy/" + name}})
		}
		if deps != nil {
			u["deployments"] = deps
		}
		return u
	}
	raw, err := json.Marshal(map[string]any{
		"repositories": []map[string]any{
			{"name": "acme-co/pay", "profiles": []string{"payments"}},
			{"name": "acme-co/geo", "profiles": []string{"geo"}},
			{"name": "acme-co/ops", "profiles": []string{"payments"}},
			{"name": "odd-co/old"},
		},
		"units": []map[string]any{
			unit("acme-co/pay::pay", "Pay Svc", "acme-co/pay"),
			unit("acme-co/geo::geo", "Geo Svc", "acme-co/geo"),
			unit("acme-co/geo::route", "Route Svc", "acme-co/geo", "acme-co/ops"),
			unit("odd-co/old::stray", "Stray Svc", "odd-co/old"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// wsProfileView drives the Workspace profile selector of a page opened by impactPage.
type wsProfileView struct {
	ctx context.Context
	t   *testing.T
}

// eval runs js in the page and returns its string result.
func (v wsProfileView) eval(js string) string {
	v.t.Helper()
	s, err := chromedp.Run(v.ctx, chromedp.Evaluate[string](js))
	if err != nil {
		v.t.Fatal(err)
	}
	return s
}

// choose sets the Workspace profile selector to name ("" clears it) as a person would.
func (v wsProfileView) choose(name string) {
	v.t.Helper()
	if err := chromedp.Do(v.ctx, chromedp.SetValue(`#f-wsprofile`, name)); err != nil {
		v.t.Fatal(err)
	}
	v.eval(`(() => { document.getElementById('f-wsprofile').dispatchEvent(new Event('input', {bubbles: true})); return ''; })()`)
}

// indexNames lists the display names of the Units the index shows, in page order.
func (v wsProfileView) indexNames() []string {
	v.t.Helper()
	var names []string
	if err := json.Unmarshal([]byte(v.eval(`JSON.stringify([...document.querySelectorAll('#units tbody tr td:first-child')].map(td => td.textContent))`)), &names); err != nil {
		v.t.Fatal(err)
	}
	return names
}

// graphUnits is how many Units the graph draws.
func (v wsProfileView) graphUnits() string {
	v.t.Helper()
	return v.eval(`String(document.getElementById('cy').getAttribute('data-units'))`)
}

// openGraphWithAllPlaced reloads the page on the graph with every Unit of wsProfileMap placed.
func (v wsProfileView) openGraphWithAllPlaced() {
	v.t.Helper()
	target := v.eval(`location.origin`) + "/#placed=" + url.QueryEscape(strings.Join(wsProfileKeys, ","))
	if err := chromedp.Do(v.ctx, chromedp.Navigate("about:blank"), chromedp.Navigate(target), chromedp.WaitVisible(`#cy`)); err != nil {
		v.t.Fatal(err)
	}
	if _, err := chromedp.Run(v.ctx, chromedp.Poll[bool](`document.getElementById('cy').getAttribute('data-units') === '4'`)); err != nil {
		v.t.Fatalf("graph with every Unit placed: %v", err)
	}
}

// TestChoosingAWorkspaceProfileShowsOnlyItsUnitsInBrowser chooses a Workspace profile, then clears the choice,
// and reads the index and the graph each time.
func TestChoosingAWorkspaceProfileShowsOnlyItsUnitsInBrowser(t *testing.T) {
	v := wsProfileView{impactPage(t, wsProfileMap(t)), t}
	if got, want := v.eval(`[...document.querySelectorAll('#f-wsprofile option')].map(o => o.value).join(',')`), ",geo,payments"; got != want {
		t.Errorf("Workspace profile options = %q, want %q", got, want)
	}

	v.choose("geo")
	if got, want := v.indexNames(), []string{"Geo Svc", "Route Svc"}; !reflect.DeepEqual(got, want) {
		t.Errorf("index with Workspace profile geo = %v, want %v", got, want)
	}
	v.choose("")
	if got, want := v.indexNames(), []string{"Geo Svc", "Pay Svc", "Route Svc", "Stray Svc"}; !reflect.DeepEqual(got, want) {
		t.Errorf("index with the Workspace profile cleared = %v, want %v", got, want)
	}

	v.openGraphWithAllPlaced()
	v.choose("geo")
	if got := v.graphUnits(); got != "2" {
		t.Errorf("graph Units with Workspace profile geo = %s, want 2 (Geo Svc, Route Svc)", got)
	}
	v.choose("")
	if got := v.graphUnits(); got != "4" {
		t.Errorf("graph Units with the Workspace profile cleared = %s, want 4", got)
	}
}

// TestAUnitSpanningTwoRepositoriesShowsWhenEitherIsInTheWorkspaceProfileInBrowser chooses the profile that lists only
// the Repository a Unit is deployed from, not the one that holds its code.
func TestAUnitSpanningTwoRepositoriesShowsWhenEitherIsInTheWorkspaceProfileInBrowser(t *testing.T) {
	v := wsProfileView{impactPage(t, wsProfileMap(t)), t}
	v.choose("payments")
	if got, want := v.indexNames(), []string{"Pay Svc", "Route Svc"}; !reflect.DeepEqual(got, want) {
		t.Errorf("index with Workspace profile payments = %v, want %v", got, want)
	}

	v.openGraphWithAllPlaced()
	v.choose("payments")
	if got := v.graphUnits(); got != "2" {
		t.Errorf("graph Units with Workspace profile payments = %s, want 2 (Pay Svc, Route Svc)", got)
	}
}
