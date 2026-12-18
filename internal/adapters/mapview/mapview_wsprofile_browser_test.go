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

// wsEval runs js in the page of ctx, opened by impactPage, and returns its string result.
func wsEval(ctx context.Context, t *testing.T, js string) string {
	t.Helper()
	s, err := chromedp.Run(ctx, chromedp.Evaluate[string](js))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// wsChoose sets the Workspace profile selector to name ("" clears it) as a person would.
func wsChoose(ctx context.Context, t *testing.T, name string) {
	t.Helper()
	if err := chromedp.Do(ctx, chromedp.SetValue(`#f-wsprofile`, name)); err != nil {
		t.Fatal(err)
	}
	wsEval(ctx, t, `(() => { document.getElementById('f-wsprofile').dispatchEvent(new Event('input', {bubbles: true})); return ''; })()`)
}

// wsIndexNames lists the display names of the Units the index shows, in page order.
func wsIndexNames(ctx context.Context, t *testing.T) []string {
	t.Helper()
	var names []string
	if err := json.Unmarshal([]byte(wsEval(ctx, t, `JSON.stringify([...document.querySelectorAll('#units tbody tr td:first-child')].map(td => td.textContent))`)), &names); err != nil {
		t.Fatal(err)
	}
	return names
}

// wsGraphUnits is how many Units the graph draws.
func wsGraphUnits(ctx context.Context, t *testing.T) string {
	t.Helper()
	return wsEval(ctx, t, `String(document.getElementById('cy').getAttribute('data-units'))`)
}

// wsOpenGraphWithAllPlaced reloads the page on the graph with every Unit of wsProfileMap placed.
func wsOpenGraphWithAllPlaced(ctx context.Context, t *testing.T) {
	t.Helper()
	target := wsEval(ctx, t, `location.origin`) + "/#placed=" + url.QueryEscape(strings.Join(wsProfileKeys, ","))
	if err := chromedp.Do(ctx, chromedp.Navigate("about:blank"), chromedp.Navigate(target), chromedp.WaitVisible(`#cy`)); err != nil {
		t.Fatal(err)
	}
	if _, err := chromedp.Run(ctx, chromedp.Poll[bool](`document.getElementById('cy').getAttribute('data-units') === '4'`)); err != nil {
		t.Fatalf("graph with every Unit placed: %v", err)
	}
}

// TestChoosingAWorkspaceProfileShowsOnlyItsUnitsInBrowser chooses a Workspace profile, then clears the choice,
// and reads the index and the graph each time.
func TestChoosingAWorkspaceProfileShowsOnlyItsUnitsInBrowser(t *testing.T) {
	ctx := impactPage(t, wsProfileMap(t))
	if got, want := wsEval(ctx, t, `[...document.querySelectorAll('#f-wsprofile option')].map(o => o.value).join(',')`), ",geo,payments"; got != want {
		t.Errorf("Workspace profile options = %q, want %q", got, want)
	}

	wsChoose(ctx, t, "geo")
	if got, want := wsIndexNames(ctx, t), []string{"Geo Svc", "Route Svc"}; !reflect.DeepEqual(got, want) {
		t.Errorf("index with Workspace profile geo = %v, want %v", got, want)
	}
	wsChoose(ctx, t, "")
	if got, want := wsIndexNames(ctx, t), []string{"Geo Svc", "Pay Svc", "Route Svc", "Stray Svc"}; !reflect.DeepEqual(got, want) {
		t.Errorf("index with the Workspace profile cleared = %v, want %v", got, want)
	}

	wsOpenGraphWithAllPlaced(ctx, t)
	wsChoose(ctx, t, "geo")
	if got := wsGraphUnits(ctx, t); got != "2" {
		t.Errorf("graph Units with Workspace profile geo = %s, want 2 (Geo Svc, Route Svc)", got)
	}
	wsChoose(ctx, t, "")
	if got := wsGraphUnits(ctx, t); got != "4" {
		t.Errorf("graph Units with the Workspace profile cleared = %s, want 4", got)
	}
}

// TestAUnitSpanningTwoRepositoriesShowsWhenEitherIsInTheWorkspaceProfileInBrowser chooses the Workspace profile that lists only
// the Repository a Unit is deployed from, not the one that holds its code.
func TestAUnitSpanningTwoRepositoriesShowsWhenEitherIsInTheWorkspaceProfileInBrowser(t *testing.T) {
	ctx := impactPage(t, wsProfileMap(t))
	wsChoose(ctx, t, "payments")
	if got, want := wsIndexNames(ctx, t), []string{"Pay Svc", "Route Svc"}; !reflect.DeepEqual(got, want) {
		t.Errorf("index with Workspace profile payments = %v, want %v", got, want)
	}

	wsOpenGraphWithAllPlaced(ctx, t)
	wsChoose(ctx, t, "payments")
	if got := wsGraphUnits(ctx, t); got != "2" {
		t.Errorf("graph Units with Workspace profile payments = %s, want 2 (Pay Svc, Route Svc)", got)
	}
}
