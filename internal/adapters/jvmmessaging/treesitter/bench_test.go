package treesitter_test

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rcmendes/atlas/internal/adapters/jvmmessaging/treesitter"
)

var (
	corpusDir   = flag.String("corpus", "", "directory of production Java sources for TestMeasureCorpus; the test skips without it")
	corpusFiles = flag.Int("corpus-files", 0, "read at most this many files of the corpus; 0 reads all")
)

// syntheticSource builds a neutral Java file of about n classes of 8 lines each, with a listener, a publisher field
// and a publish call in each.
func syntheticSource(n int) []byte {
	var b strings.Builder
	b.WriteString("package example.bulk;\nimport org.example.messaging.Listen;\nimport org.example.messaging.Publisher;\n")
	for i := range n {
		fmt.Fprintf(&b, "public class Handler%d extends BaseHandler<String> {\n  private Publisher publisher;\n  @Listen(topics = \"t%d\")\n  public void on(Event%d e) {\n    for (int i = 0; i < 10; i++) { if (e != null) { publisher.send(\"t\", new Out%d(i)); } }\n  }\n  String key() { return \"k\" + %d; }\n}\n", i, i, i, i, i)
	}
	return []byte(b.String())
}

func BenchmarkParse(b *testing.B) {
	fixture, err := os.ReadFile(filepath.Join("testdata", "OrderListener.java"))
	if err != nil {
		b.Fatal(err)
	}
	for _, c := range []struct {
		label string
		src   []byte
	}{{"fixture", fixture}, {"synthetic-4003-lines", syntheticSource(500)}, {"synthetic-40003-lines", syntheticSource(5000)}} {
		b.Run(c.label, func(b *testing.B) {
			p := treesitter.New()
			b.SetBytes(int64(len(c.src)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := p.Parse(c.src, annotations, publisherTypes); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// TestMeasureCorpus parses every production Java file under -corpus (files over the Extractor's 1 MiB default cap
// are skipped) and logs the totals. It measures; it asserts only that parsing does not fail.
func TestMeasureCorpus(t *testing.T) {
	if *corpusDir == "" {
		t.Skip("set -corpus to a directory of Java sources to measure")
	}
	var files []string
	err := filepath.WalkDir(*corpusDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && filepath.Ext(p) == ".java" && strings.Contains(filepath.ToSlash(p), "/src/main/") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if *corpusFiles > 0 && len(files) > *corpusFiles {
		files = files[:*corpusFiles]
	}
	p := treesitter.New()
	var parsed, skipped, syntax, listeners, sites int
	var bytes int64
	var elapsed, slowest time.Duration
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if len(src) > 1<<20 {
			skipped++
			continue
		}
		start := time.Now()
		got, err := p.Parse(src, []string{"KafkaListener", "RabbitListener", "JmsListener", "SqsListener"}, []string{"KafkaTemplate", "RabbitTemplate", "JmsTemplate", "Outbox"})
		d := time.Since(start)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		elapsed += d
		slowest = max(slowest, d)
		parsed++
		bytes += int64(len(src))
		listeners += len(got.Listeners)
		sites += len(got.Publishes)
		if got.SyntaxError {
			syntax++
		}
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	t.Logf("files parsed %d, skipped over cap %d, with syntax error %d; %.1f MB of source", parsed, skipped, syntax, float64(bytes)/1e6)
	t.Logf("parse time total %s, mean %s per file, slowest %s, %.1f MB/s", elapsed.Round(time.Millisecond), (elapsed / time.Duration(max(parsed, 1))).Round(time.Microsecond), slowest.Round(time.Millisecond), float64(bytes)/1e6/elapsed.Seconds())
	t.Logf("listeners %d, publish sites %d; Go heap in use at end %.1f MB, total allocated %.0f MB, runtime sys %.1f MB", listeners, sites, float64(ms.HeapInuse)/1e6, float64(ms.TotalAlloc)/1e6, float64(ms.Sys)/1e6)
}
