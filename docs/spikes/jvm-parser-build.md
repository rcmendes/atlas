# Spike: parser build for the JVM messaging Extractor

Status: **partial**. The cgo tree-sitter build is measured. The pure-Go candidate is named but not yet fetched or measured (it needs the maintainer's go-ahead to download third-party code), so the choice below is provisional and the install docs are unchanged.

## Question

The JVM messaging Extractor (ISSUES-35) reads production Java source: listener methods found through a configured annotation, their payload parameter types, and calls to a configured publisher. Atlas ships as one static binary built with `CGO_ENABLED=0` (ADR-0005). ADR-0005 notes that tree-sitter needs cgo and that adopting it means release builds need a C toolchain, or a pure-Go parser instead. Which build?

## Method

The harness is `scripts/spikes/jvm-parser/`, a separate Go module (its own `go.mod`, so atlas's `go.mod` is untouched and `go test ./...` at the root does not enter it). It holds:

- Neutral Java fixtures (`example.orders`, `org.example.messaging`): a listener class with generics, a wildcard import, a nested class, a record, a switch expression, a lambda, a text block and an unresolvable payload; a base class that declares the publisher field; a sealed subclass that publishes three ways; a test-source listener; and a file with a syntax error.
- `facts_test.go`: the facts every parser build must report, written by hand from the fixtures (package, imports, `extends`, publisher fields, listener methods with their parameter types, publish calls with their payload argument) and a check that a broken file is flagged.
- `bench_test.go`: parse-and-walk timing on a fixture and on synthetic neutral files of about 5,000 and 50,000 lines.

Machine: Apple M2 Pro, darwin/arm64, Go 1.27.4, Apple clang. Modules fetched into the throwaway module only: `github.com/tree-sitter/go-tree-sitter` v0.25.0, `github.com/tree-sitter/tree-sitter-java` v0.23.5.

## Results: cgo tree-sitter

Parse correctness: all five fixtures report exactly the expected facts (7 harness tests pass). It handles generics (`Record<String, RefundIssued>`), wildcard imports, nested classes, records, sealed classes, switch expressions, lambdas and text blocks. A file with a syntax error is flagged by `HasError` and the rest of the tree stays usable.

Speed (parse plus the fact walk, which makes many cgo calls):

| Input | Time per file | Throughput |
| --- | --- | --- |
| fixture (about 1 KB) | 0.20 ms | 5.4 MB/s |
| synthetic, about 5,000 lines | 40 ms | 3.5 MB/s |
| synthetic, about 50,000 lines | 396 ms | 3.6 MB/s |

Time is linear in size. A file over the per-file size cap (ISSUES-35) is the only case that could be slow.

Binary size, stripped (`-trimpath -ldflags="-s -w"`):

| Binary | Size |
| --- | --- |
| atlas today, `CGO_ENABLED=0` | 9.82 MB |
| spike harness with tree-sitter and the Java grammar, cgo | 2.29 MB |
| same imports with no parser (reference) | 1.57 MB |

The parser adds about 0.7 MB.

Release matrix cost (measured from darwin/arm64):

- darwin/amd64 from darwin/arm64 with `CGO_ENABLED=1`: builds (2.38 MB), because Apple clang cross-targets.
- linux/amd64 from darwin with `CGO_ENABLED=1`: fails in `runtime/cgo` (`gcc_clearenv.c`, `gcc_amd64.S`): the host compiler cannot target Linux. No Linux cross compiler, zig or Go container image is installed here, so no Linux cgo build was measured.
- `scripts/build-release.sh` builds all four tarballs on one `ubuntu-latest` runner with `CGO_ENABLED=0`. With cgo that no longer works. Options: native runners per target (macOS arm64, macOS amd64, Linux amd64, Linux arm64), or one runner with a cross C toolchain (zig cc or per-target gcc).
- Linking: the cgo binary links `libSystem` and `libresolv` on macOS; on Linux a default cgo build links glibc dynamically, so it stops being a single static binary unless built with `-extldflags -static` (works with glibc only with caveats, or needs musl).
- `go install` and `go build ./cmd/atlas` from a checkout then need a C compiler; the documented `CGO_ENABLED=0 go build ./cmd/atlas` stops working.
- Supply chain: `tree-sitter-java`'s go.mod pulls ten sibling grammar modules into the module graph (only Java is compiled in).

## Pure-Go candidates: not measured

Found by web search only; nothing fetched or built.

| Candidate | Source | Note |
| --- | --- | --- |
| `github.com/odvcencio/gotreesitter` | https://pkg.go.dev/github.com/odvcencio/gotreesitter | Pure-Go tree-sitter runtime with a Java grammar. Same grammar tables as the cgo build, so the same node shapes and the same walker would apply. Performance claims are the project's own. |
| `github.com/xo/transit` | https://pkg.go.dev/github.com/xo/transit | Pure-Go port of tree-sitter with a tree-sitter-java v0.23.5 module. |
| `github.com/antlr4-go/antlr/v4` with the Java grammar from `antlr/grammars-v4` | https://github.com/antlr/grammars-v4 | ANTLR generates Go code; the runtime is pure Go. A different tree shape, so the walker would be rewritten, and the generated parser is large. |

The same harness runs them: add one file that registers an extractor, and the existing fixture facts and benchmarks apply unchanged.

## Choice (provisional)

Not final. If the pure-Go tree-sitter runtime passes the fixture facts and is within a small factor of the cgo timings above, choose it: it keeps the single static `CGO_ENABLED=0` binary, the four-target release script, `install.sh` and the install docs unchanged. If it does not, choose cgo tree-sitter, whose correctness and speed are measured above, and do the follow-on release work below.

## Follow-on work

- Measure the pure-Go candidate on this harness (needs the maintainer to approve fetching it) and finalise the choice here.
- If cgo is chosen: change `scripts/build-release.sh` and `.github/workflows/release.yml` to a native-runner or cross-toolchain matrix; decide static versus dynamic Linux linking; update `docs/install.md` ("From source" and "Cutting a release") and ADR-0005's Decisions; add a C-compiler note to the contributor docs.
- If pure Go is chosen: update ADR-0005's Consequences and the `go-tree-sitter` mention in `docs/design.md`.
- Either way: record the third-party licence of the chosen parser under "Third-party code in the binary" in `docs/install.md`.
