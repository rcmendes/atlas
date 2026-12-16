package jvmparser

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// want holds the facts a correct parser must report, written by hand from the fixtures.
var want = map[string][]string{
	"BaseHandler.java": {
		"field BaseHandler.publisher Publisher",
		"import org.example.messaging.Publisher",
		"package example.orders",
	},
	"OrderListener.java": {
		"extends OrderListener BaseHandler",
		"import example.events.*",
		"import example.events.OrderPlaced",
		"import java.util.List",
		"import org.example.messaging.Listen",
		"import org.example.messaging.Record",
		"listener OrderListener.Nested.onNested (NestedEvent)",
		"listener OrderListener.onPlaced (OrderPlaced)",
		"listener OrderListener.onRefund (Record<String, RefundIssued>,int)",
		"listener OrderListener.onShipped (List<ShipmentSent>)",
		"listener OrderListener.onUnknown (Mystery)",
		"package example.orders",
	},
	"OrderService.java": {
		"extends OrderService BaseHandler",
		"import example.events.OrderCancelled",
		"import example.events.OrderPlaced",
		"package example.orders",
		"send OrderService.place publisher.send arg=build()",
		"send OrderService.place publisher.send arg=c",
		"send OrderService.place publisher.send arg=new OrderPlaced",
	},
	"OrderListenerTest.java": {
		"import example.events.OrderPlaced",
		"import org.example.messaging.Listen",
		"listener OrderListenerTest.onTest (OrderPlaced)",
		"package example.orders",
	},
}

func TestFixtureFacts(t *testing.T) {
	for name, p := range Parsers() {
		for file, wantFacts := range want {
			t.Run(name+"/"+file, func(t *testing.T) {
				src := readFixture(t, file)
				got, hasErr, err := p.Parse(src, DefaultSettings)
				if err != nil {
					t.Fatal(err)
				}
				if hasErr {
					t.Errorf("clean file reported a syntax error")
				}
				if !reflect.DeepEqual(got, wantFacts) {
					t.Errorf("facts differ\n got: %q\nwant: %q", got, wantFacts)
				}
			})
		}
		t.Run(name+"/Broken.java", func(t *testing.T) {
			_, hasErr, err := p.Parse(readFixture(t, "Broken.java"), DefaultSettings)
			if err != nil {
				t.Fatal(err)
			}
			if !hasErr {
				t.Errorf("broken file not flagged")
			}
		})
	}
}

func readFixture(t testing.TB, file string) []byte {
	t.Helper()
	var found string
	walkErr := filepath.WalkDir("fixtures", func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk %s: %w", p, err)
		}
		if !d.IsDir() && d.Name() == file {
			found = p
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("searching fixtures for %s: %v", file, walkErr)
	}
	if found == "" {
		t.Fatalf("fixture %s not found", file)
	}
	b, err := os.ReadFile(found)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParserBuildsAreRegistered(t *testing.T) {
	if len(Parsers()) == 0 {
		t.Fatal("no parser build is compiled in")
	}
}

func TestRegisterRejectsDuplicateAndNil(t *testing.T) {
	name := "test-duplicate-build"
	p := ParserFunc(func([]byte, Settings) ([]string, bool, error) { return nil, false, nil })
	Register(name, p)
	defer delete(registered, name)
	for label, fn := range map[string]func(){
		"duplicate": func() { Register(name, p) },
		"nil":       func() { Register("test-nil-build", nil) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s registration did not panic", label)
				}
			}()
			fn()
		}()
	}
}
