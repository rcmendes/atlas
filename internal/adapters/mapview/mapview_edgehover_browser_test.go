package mapview

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// tipRow is one Interface the edge tooltip lists, as the page marks it.
type tipRow struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Direction string `json:"direction"`
	Text      string `json:"text"` // what the row shows
}

// tipState is the edge tooltip as the page shows it.
type tipState struct {
	Visible bool     `json:"visible"`
	Title   string   `json:"title"`
	Rows    []tipRow `json:"rows"`
}

// leaveEdges moves the mouse to the bottom right corner of the graph, which is empty because the layout fits the
// Units with a margin, and waits until the edge tooltip hides. The corner is inside the graph: a mouse that leaves the
// graph altogether does not always end Cytoscape's hover, and the tooltip would stay up.
func leaveEdges(ctx context.Context, t *testing.T) {
	t.Helper()
	corner, err := chromedp.Run(ctx, chromedp.Evaluate[struct{ X, Y float64 }](`(() => { const r = document.getElementById('cy').getBoundingClientRect(); return {x: r.right - 6, y: r.bottom - 6}; })()`))
	if err != nil {
		t.Fatal(err)
	}
	if err := chromedp.Do(ctx, chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, corner.X, corner.Y)); err != nil {
		t.Fatal(err)
	}
	if _, err := chromedp.Run(ctx, chromedp.Poll[bool](`document.getElementById('edge-tip').hidden`, chromedp.WithPollingTimeout(5*time.Second))); err != nil {
		t.Fatalf("the edge tooltip stays visible with the mouse off the edges: %v", err)
	}
}

// edgeAim returns JavaScript that finds the one edge matching the filter expression and gives a page point the mouse
// can hover it at, or null while there is none. The layout is random, so another edge or a node can lie over the
// edge's midpoint and take the hover; the point is the first one along the edge where Cytoscape's own hit test,
// which its hover uses, finds this edge and no page element covers the graph.
func edgeAim(filter string) string {
	return `(() => {
	  const el = document.getElementById('cy'), cy = el._cyreg.cy, r = el.getBoundingClientRect();
	  const es = cy.edges().filter(` + filter + `);
	  if (es.length !== 1) return null;
	  const e = es[0], s = e.sourceEndpoint(), m = e.midpoint(), d = e.targetEndpoint();
	  if (![s, m, d].every(p => p && isFinite(p.x) && isFinite(p.y))) return null;
	  const along = (a, b, f) => ({x: a.x + (b.x - a.x) * f, y: a.y + (b.y - a.y) * f});
	  for (const f of [0.5, 0.4, 0.6, 0.3, 0.7, 0.2, 0.8]) {
	    const p = f <= 0.5 ? along(s, m, f * 2) : along(m, d, (f - 0.5) * 2);
	    const hit = cy.renderer().findNearestElement(p.x, p.y, true, false);
	    const at = {x: r.left + cy.pan().x + p.x * cy.zoom(), y: r.top + cy.pan().y + p.y * cy.zoom()};
	    if (hit && hit.id() === e.id() && el.contains(document.elementFromPoint(at.x, at.y))) return at;
	  }
	  return null;
	})()`
}

// edgeHoverMap is a Map whose Orders Svc has every kind of edge the hover must read:
//
//	Orders Svc calls Billing Svc, and the Map records the GraphQL Interface it uses (a pinned contract)
//	Orders Svc calls Audit Svc, with no Interface recorded
//	Orders Svc publishes the Message type OrderPlaced and consumes the Message type PaymentSettled
//	Orders Svc consumes the Topic orders-feed, with no direction recorded (a Map written before Direction existed)
//	Orders Svc publishes the Topic billing-events, joined on the Topic itself (joinKey "topic")
//	Orders Svc both publishes and consumes the Message type Refunded
//	Orders Svc calls Search Svc by a host its HTTP Interface declares, with no pinned contract (an Extracted Call)
//	Orders Svc has an HTTP Interface of its own named billing-graphql, the name Billing Svc gives its GraphQL one
func edgeHoverMap(t *testing.T) []byte {
	t.Helper()
	key := func(n string) string { return "acme-co/hover::" + n }
	unit := func(name string, rel map[string]any) map[string]any {
		u := map[string]any{"key": key(name), "displayName": name, "kind": "Service", "repository": "acme-co/hover", "path": name}
		for k, v := range rel {
			u[k] = v
		}
		return u
	}
	units := []map[string]any{
		unit("Orders Svc", map[string]any{
			"calls": []map[string]any{
				{"to": key("Billing Svc"), "via": "BILLING_URL", "provenance": "Extracted"},
				{"to": key("Audit Svc"), "via": "AUDIT_URL", "provenance": "Inferred"},
				{"to": key("Search Svc"), "via": "search.internal", "provenance": "Extracted"},
			},
			"pinnedContracts": []map[string]any{
				{"provider": "acme-co/hover", "asset": "billing.graphql", "pin": "v3", "to": key("Billing Svc"), "interface": "billing-graphql"},
			},
			"publishesConsumes": []map[string]any{
				{"name": "OrderPlaced", "provenance": "Extracted", "direction": "publishes", "joinKey": "messageType"},
				{"name": "PaymentSettled", "provenance": "Extracted", "direction": "consumes", "joinKey": "messageType"},
				{"name": "orders-feed", "provenance": "Inferred"},
				{"name": "billing-events", "provenance": "Extracted", "direction": "publishes", "joinKey": "topic"},
				{"name": "Refunded", "provenance": "Extracted", "direction": "publishes", "joinKey": "messageType"},
				{"name": "Refunded", "provenance": "Extracted", "direction": "consumes", "joinKey": "messageType"},
			},
			"interfaces": []map[string]any{{"kind": "HTTP", "name": "billing-graphql", "provenance": "Extracted"}},
		}),
		unit("Billing Svc", map[string]any{
			"interfaces": []map[string]any{{"kind": "GraphQL", "name": "billing-graphql", "provenance": "Extracted"}},
		}),
		unit("Audit Svc", nil),
		unit("Search Svc", map[string]any{
			"interfaces": []map[string]any{
				{"kind": "HTTP", "name": "search-api", "baseHosts": []string{"search.internal"}, "provenance": "Extracted"},
				{"kind": "HTTP", "name": "admin-api", "baseHosts": []string{"admin.internal"}, "provenance": "Extracted"},
			},
		}),
	}
	raw, err := json.Marshal(map[string]any{"repositories": []map[string]any{{"name": "acme-co/hover"}}, "units": units})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestHoveringAnEdgeListsItsInterfacesInBrowser(t *testing.T) {
	ctx := impactPage(t, edgeHoverMap(t))

	// Draw Orders Svc with its neighbours and its Topics, which are drawn by default.
	if err := chromedp.Do(ctx,
		chromedp.EmulateViewport(1400, 900), // room for the graph beside the legend
		chromedp.Click(`#tab-graph`),
		chromedp.SendKeys(`#q`, "Orders Svc"),
		chromedp.WaitVisible(`#results`),
		chromedp.Click(`//ul[@id="results"]//button[normalize-space(.)="Orders Svc"]`),
		chromedp.WaitVisible(`#expand`),
		chromedp.Click(`#expand`),
		chromedp.Click(`//*[@id="drawer"]//button[normalize-space(.)="Close"]`), // the drawer covers the legend
		chromedp.WaitNotVisible(`#drawer`),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := chromedp.Run(ctx, chromedp.Poll[bool](`document.getElementById('cy').getAttribute('data-units') === '4'`)); err != nil {
		t.Fatal(err)
	}

	// hover moves the mouse onto the one edge of the given type that ends at the node labelled target, and reads the tooltip.
	// The layout settles over a few frames, so it aims again until the tooltip shows.
	hover := func(t *testing.T, typ, target string, dir ...string) tipState {
		t.Helper()
		suffix := ""
		if len(dir) > 0 {
			suffix = ":" + dir[0] // a Topic edge id ends with its direction
		}
		leaveEdges(ctx, t) // so a tooltip left by the last hover cannot be read for this one
		aim := edgeAim(fmt.Sprintf(`e => e.data('type') === %q && e.target().data('label') === %q && e.id().endsWith(%q)`, typ, target, suffix))
		const read = `(() => {
		  const tip = document.getElementById('edge-tip');
		  if (!tip) return {visible: false, title: '', rows: []};
		  return {visible: !tip.hidden, title: (tip.querySelector('.tip-title') || {textContent: ''}).textContent,
		    rows: [...tip.querySelectorAll('li')].map(li => ({kind: li.dataset.kind, name: li.dataset.name, direction: li.dataset.direction, text: li.textContent}))};
		})()`
		deadline := time.Now().Add(10 * time.Second)
		aimed := false
		for {
			pos, err := chromedp.Run(ctx, chromedp.Evaluate[*struct{ X, Y float64 }](aim))
			if err != nil {
				t.Fatal(err)
			}
			if pos != nil {
				aimed = true
				if err := chromedp.Do(ctx,
					chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, pos.X-8, pos.Y-8),
					chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, pos.X, pos.Y),
					chromedp.Sleep(100*time.Millisecond),
				); err != nil {
					t.Fatal(err)
				}
				got, err := chromedp.Run(ctx, chromedp.Evaluate[tipState](read))
				if err != nil {
					t.Fatal(err)
				}
				if got.Visible {
					return got
				}
			}
			if time.Now().After(deadline) {
				t.Fatalf("hovering the %s edge to %q shows no tooltip (a point where only this edge takes the hover found: %v)", typ, target, aimed)
			}
		}
	}

	t.Run("Publishes / Consumes edge lists its Message type with direction", func(t *testing.T) {
		got := hover(t, "topic", "OrderPlaced")
		if want := []tipRow{{"Message type", "OrderPlaced", "publishes", "publishesMessage type: OrderPlaced"}}; !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("hover topic edge to OrderPlaced: rows = %+v, want %+v", got.Rows, want)
		}
		got = hover(t, "topic", "PaymentSettled")
		if want := []tipRow{{"Message type", "PaymentSettled", "consumes", "consumesMessage type: PaymentSettled"}}; !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("hover topic edge to PaymentSettled: rows = %+v, want %+v", got.Rows, want)
		}
	})

	t.Run("a Message type both published and consumed has an edge for each direction", func(t *testing.T) {
		got := hover(t, "topic", "Refunded", "publishes")
		if want := []tipRow{{"Message type", "Refunded", "publishes", "publishesMessage type: Refunded"}}; !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("hover the publishes edge to Refunded: rows = %+v, want %+v", got.Rows, want)
		}
		got = hover(t, "topic", "Refunded", "consumes")
		if want := []tipRow{{"Message type", "Refunded", "consumes", "consumesMessage type: Refunded"}}; !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("hover the consumes edge to Refunded: rows = %+v, want %+v", got.Rows, want)
		}
	})

	t.Run("an entry joined on the Topic lists a Topic with its direction", func(t *testing.T) {
		got := hover(t, "topic", "billing-events")
		if want := []tipRow{{"Topic", "billing-events", "publishes", "publishesTopic: billing-events"}}; !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("hover topic edge to billing-events: rows = %+v, want %+v", got.Rows, want)
		}
	})

	t.Run("an Extracted Call with no pinned contract lists the provider Interface that declares its host", func(t *testing.T) {
		got := hover(t, "calls", "Search Svc")
		if want := []tipRow{{"HTTP", "search-api", "", "HTTP: search-api"}}; !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("hover Calls edge to Search Svc: rows = %+v, want %+v", got.Rows, want)
		}
	})

	t.Run("a Topic with no recorded direction lists the Topic and no direction", func(t *testing.T) {
		got := hover(t, "topic", "orders-feed")
		if want := []tipRow{{"Topic", "orders-feed", "", "Topic: orders-feed"}}; !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("hover topic edge to orders-feed: rows = %+v, want %+v", got.Rows, want)
		}
	})

	t.Run("Calls edge lists the Interface the Map records for it", func(t *testing.T) {
		got := hover(t, "calls", "Billing Svc")
		if want := []tipRow{{"GraphQL", "billing-graphql", "", "GraphQL: billing-graphql"}}; !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("hover Calls edge to Billing Svc: rows = %+v, want %+v", got.Rows, want)
		}
	})

	t.Run("an edge with no recorded Interface shows a plain label", func(t *testing.T) {
		got := hover(t, "calls", "Audit Svc")
		if len(got.Rows) != 0 {
			t.Errorf("hover Calls edge to Audit Svc: rows = %+v, want none", got.Rows)
		}
		if got.Title != "Calls" {
			t.Errorf("hover Calls edge to Audit Svc: label = %q, want %q", got.Title, "Calls")
		}
	})

	t.Run("the tooltip goes when the mouse leaves the edge", func(t *testing.T) {
		leaveEdges(ctx, t)
	})
}
