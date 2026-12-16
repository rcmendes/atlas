package jvmparser

import (
	"fmt"
	"strings"
	"testing"
)

// syntheticSource builds a neutral Java file of about n classes, each with a listener, a
// publisher field and a publish call.
func syntheticSource(n int) []byte {
	var b strings.Builder
	b.WriteString("package example.bulk;\nimport org.example.messaging.Listen;\nimport org.example.messaging.Publisher;\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "public class Handler%d extends BaseHandler<String> {\n  private Publisher publisher;\n  @Listen(topics = \"t%d\")\n  public void on(Event%d e) {\n    for (int i = 0; i < 10; i++) { if (e != null) { publisher.send(\"t\", new Out%d(i)); } }\n  }\n  String key() { return \"k\" + %d; }\n}\n", i, i, i, i, i)
	}
	return []byte(b.String())
}

func BenchmarkParse(b *testing.B) {
	small := readFixture(&testing.T{}, "OrderListener.java")
	for name, ex := range Extractors() {
		for _, c := range []struct {
			label string
			src   []byte
		}{{"fixture", small}, {"synthetic-5000-lines", syntheticSource(500)}, {"synthetic-50000-lines", syntheticSource(5000)}} {
			b.Run(name+"/"+c.label, func(b *testing.B) {
				b.SetBytes(int64(len(c.src)))
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if _, _, err := ex(c.src, DefaultSettings); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
