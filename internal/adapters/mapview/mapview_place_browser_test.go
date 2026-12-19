package mapview

import (
	"context"
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// placeFromSearch switches to the graph, searches for name and places the result with that name.
func placeFromSearch(ctx context.Context, t *testing.T, name string) {
	t.Helper()
	if err := chromedp.Do(ctx,
		chromedp.Click(`#tab-graph`),
		chromedp.SendKeys(`#q`, name),
		chromedp.WaitVisible(`#results`),
		chromedp.Click(fmt.Sprintf(`//ul[@id="results"]//button[normalize-space(.)=%q]`, name)),
		chromedp.WaitNotVisible(`#results`),
	); err != nil {
		t.Fatal(err)
	}
}

// placedNames lists the placed Units by name, sorted and joined with commas.
func placedNames(ctx context.Context, t *testing.T) string {
	t.Helper()
	s, err := chromedp.Run(ctx, chromedp.Evaluate[string](`[...document.querySelectorAll('#placed .tag')].map(e => e.textContent).sort().join(',')`))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func drawnUnits(ctx context.Context, t *testing.T) string {
	t.Helper()
	s, err := chromedp.Run(ctx, chromedp.Evaluate[string](`String(document.getElementById('cy').getAttribute('data-units'))`))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestPlacingAUnitPlacesItsFirstLevelNeighboursInBrowser: on a line where Unit 000 calls Unit 001 and so on, placing a
// Unit from the search places it with the Unit it calls and the Unit that calls it, and no further.
func TestPlacingAUnitPlacesItsFirstLevelNeighboursInBrowser(t *testing.T) {
	ctx := impactPage(t, chainMap(t, 7))

	placeFromSearch(ctx, t, "Unit 003")
	if got, want := placedNames(ctx, t), "Unit 002,Unit 003,Unit 004"; got != want {
		t.Errorf("after placing Unit 003: placed %q, want %q", got, want)
	}
	if got := drawnUnits(ctx, t); got != "3" {
		t.Errorf("after placing Unit 003: drawn Units = %s, want 3", got)
	}

	// A Unit at the end of the line has one neighbour; Units already placed stay, each once.
	placeFromSearch(ctx, t, "Unit 000")
	if got, want := placedNames(ctx, t), "Unit 000,Unit 001,Unit 002,Unit 003,Unit 004"; got != want {
		t.Errorf("after placing Unit 000 too: placed %q, want %q", got, want)
	}

	// A Unit with no Relationship is placed alone.
	placeFromSearch(ctx, t, "Unit 007")
	if got := drawnUnits(ctx, t); got != "6" {
		t.Errorf("after placing the lone Unit 007: drawn Units = %s, want 6", got)
	}
}

// TestPlacingAUnitPlacesTheUnitsItExchangesMessagesWithInBrowser: Pub publishes T and Sub consumes it, so each is a
// first-level neighbour of the other. Cfg names T with no direction, which says nothing about who sends and who
// receives, and Other publishes an unrelated Topic: neither is placed.
func TestPlacingAUnitPlacesTheUnitsItExchangesMessagesWithInBrowser(t *testing.T) {
	m := specMap(t,
		unitSpec{name: "Pub", kind: "Service", topics: publishes("T")},
		unitSpec{name: "Sub", kind: "Service", topics: consumes("T")},
		unitSpec{name: "Cfg", kind: "Service", topics: []topicSpec{{name: "T"}}},
		unitSpec{name: "Other", kind: "Service", topics: publishes("U")},
	)

	for _, c := range []struct{ place, want string }{
		{"Pub", "Pub,Sub"},
		{"Sub", "Pub,Sub"},
		{"Other", "Other"},
	} {
		ctx := impactPage(t, m)
		placeFromSearch(ctx, t, c.place)
		if got := placedNames(ctx, t); got != c.want {
			t.Errorf("after placing %s: placed %q, want %q", c.place, got, c.want)
		}
	}

	// Topics are drawn by default, so the link between Pub and Sub shows without touching the legend.
	ctx := impactPage(t, m)
	placeFromSearch(ctx, t, "Pub")
	on, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`[...document.querySelectorAll('#legend label')].find((l) => l.textContent.includes('Topics')).querySelector('input').checked`))
	if err != nil {
		t.Fatal(err)
	}
	if !on {
		t.Error("the Topics edge type starts hidden, want it shown")
	}
}
