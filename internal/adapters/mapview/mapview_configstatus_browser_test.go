package mapview

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// configStatusMap is a Map whose Orders Svc publishes one Topic that configuration confirms, one it does not list and
// one it says nothing about, and holds a Topic only configuration names.
func configStatusMap(t *testing.T) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"repositories": []map[string]any{{"name": "acme-co/cfg"}}, "units": []map[string]any{
		{"key": "acme-co/cfg::Orders Svc", "displayName": "Orders Svc", "kind": "Service", "repository": "acme-co/cfg", "path": "orders",
			"publishesConsumes": []map[string]any{
				{"name": "orders.confirmed", "provenance": "Extracted", "direction": "publishes", "joinKey": "topic", "configuration": "confirmed"},
				{"name": "orders.mismatched", "provenance": "Extracted", "direction": "publishes", "joinKey": "topic", "configuration": "mismatch"},
				{"name": "orders.plain", "provenance": "Extracted", "direction": "publishes", "joinKey": "topic"},
				{"name": "orders.acl-only", "provenance": "Inferred", "direction": "publishes", "joinKey": "topic"},
			}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestTheDrawerShowsConfigurationConfirmationsAndMismatchWarningsInBrowser(t *testing.T) {
	ctx := impactPage(t, configStatusMap(t))
	if err := chromedp.Do(ctx,
		chromedp.Click(`//td[normalize-space(.)="Orders Svc"]`),
		chromedp.WaitVisible(`#drawer`),
	); err != nil {
		t.Fatal(err)
	}
	got, err := chromedp.Run(ctx, chromedp.Evaluate[map[string]string](`Object.fromEntries([...document.querySelectorAll('#drawer [data-topic]')].map(li =>
	  [li.dataset.topic, (li.querySelector('.chip.config') || {textContent: ''}).textContent + '|' + (li.querySelector('.chip.config') || {className: ''}).className]))`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"orders.confirmed":  "confirmed by configuration|chip config confirmed",
		"orders.mismatched": "mismatch: configuration does not list it|chip config mismatch warn",
		"orders.plain":      "|",
		"orders.acl-only":   "|",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("drawer Topics annotations = %v, want %v", got, want)
	}
}

func TestHoveringATopicEdgeShowsItsConfigurationStatusInBrowser(t *testing.T) {
	ctx := impactPage(t, configStatusMap(t))
	if err := chromedp.Do(ctx,
		chromedp.EmulateViewport(1400, 900),
		chromedp.Click(`#tab-graph`),
		chromedp.SendKeys(`#q`, "Orders Svc"),
		chromedp.WaitVisible(`#results`),
		chromedp.Click(`//ul[@id="results"]//button[normalize-space(.)="Orders Svc"]`),
		chromedp.WaitVisible(`#expand`),
		chromedp.Click(`//*[@id="drawer"]//button[normalize-space(.)="Close"]`),
		chromedp.WaitNotVisible(`#drawer`),
		chromedp.Click(`//div[@id="legend"]//label[contains(.,"Topics")]/input`),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := chromedp.Run(ctx, chromedp.Poll[bool](`document.getElementById('cy')._cyreg.cy.edges().length === 4`, chromedp.WithPollingTimeout(10*time.Second))); err != nil {
		t.Fatal(err)
	}
	for target, want := range map[string]string{"orders.confirmed": "confirmed", "orders.mismatched": "mismatch", "orders.plain": ""} {
		aim := `(() => {
		  const cy = document.getElementById('cy')._cyreg.cy;
		  const es = cy.edges().filter(e => e.target().data('label') === ` + "`" + target + "`" + `);
		  if (es.length !== 1) return null;
		  const m = es[0].midpoint(), r = document.getElementById('cy').getBoundingClientRect();
		  if (!m || !isFinite(m.x) || !isFinite(m.y)) return null;
		  return {x: r.left + cy.pan().x + m.x * cy.zoom(), y: r.top + cy.pan().y + m.y * cy.zoom()};
		})()`
		read := `(() => { const tip = document.getElementById('edge-tip'); const li = tip.querySelector('li');
		  return tip.hidden || !li ? null : li.dataset.configuration || ''; })()`
		deadline := time.Now().Add(10 * time.Second)
		for {
			pos, err := chromedp.Run(ctx, chromedp.Evaluate[*struct{ X, Y float64 }](aim))
			if err != nil {
				t.Fatal(err)
			}
			if pos != nil {
				if err := chromedp.Do(ctx,
					chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, pos.X-8, pos.Y-8),
					chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, pos.X, pos.Y),
					chromedp.Sleep(100*time.Millisecond),
				); err != nil {
					t.Fatal(err)
				}
				got, err := chromedp.Run(ctx, chromedp.Evaluate[*string](read))
				if err != nil {
					t.Fatal(err)
				}
				if got != nil {
					if *got != want {
						t.Errorf("hover the edge to %s: tooltip configuration = %q, want %q", target, *got, want)
					}
					break
				}
			}
			if time.Now().After(deadline) {
				t.Fatalf("hovering the edge to %s shows no tooltip", target)
			}
		}
		if err := chromedp.Do(ctx, chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, 1, 1)); err != nil {
			t.Fatal(err)
		}
	}
}
