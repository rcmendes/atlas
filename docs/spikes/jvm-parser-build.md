# Spike: parser build for the JVM messaging Extractor

Status: **final**. Chosen build: the pure-Go tree-sitter runtime `github.com/odvcencio/gotreesitter`, built with `CGO_ENABLED=0` and the `grammar_subset grammar_subset_java` tags.

## Question

The JVM messaging Extractor (ISSUES-35) reads production Java source: listener methods found through a configured annotation, their payload parameter types, and calls to a configured publisher. Atlas ships as one static binary built with `CGO_ENABLED=0` (ADR-0005). ADR-0005 notes that tree-sitter needs cgo and that adopting it means release builds need a C toolchain, or a pure-Go parser instead. Which build?

## Method

The harness is `scripts/spikes/jvm-parser/`, a separate Go module (its own `go.mod`, so atlas's `go.mod` is untouched and `go test ./...` at the root does not enter it). It holds:

- Neutral Java fixtures (`example.orders`, `org.example.messaging`): a listener class with generics, a wildcard import, a nested class, a record, a switch expression, a lambda, a text block and an unresolvable payload; a base class that declares the publisher field; a sealed subclass that publishes three ways; a test-source listener; and a file with a syntax error.
- `facts_test.go`: the facts every parser build must report, written by hand from the fixtures (package, imports, `extends`, publisher fields, listener methods with their parameter types, publish calls with their payload argument) and a check that a broken file is flagged.
- `bench_test.go`: parse-and-walk timing on a fixture and on synthetic neutral files of about 5,000 and 50,000 lines.

Machine: Apple M2 Pro, darwin/arm64, Go 1.27.4, Apple clang. Modules fetched into the throwaway module only: `github.com/tree-sitter/go-tree-sitter` v0.25.0, `github.com/tree-sitter/tree-sitter-java` v0.23.5, `github.com/odvcencio/gotreesitter` v0.59.0. The cgo walker has a `cgo` build tag, so `CGO_ENABLED=0` builds only the pure-Go one.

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

## Candidate selection

The maintainer's rule: take the candidate with the most GitHub stars, read with `gh api repos/<owner>/<repo> --jq .stargazers_count` on 2026-12-16 (the ANTLR option is compared by its Go runtime repo).

| Candidate | Repository | Stars |
| --- | --- | --- |
| Pure-Go tree-sitter runtime with a Java grammar | `odvcencio/gotreesitter` | 607 |
| ANTLR Go runtime (Java grammar from `antlr/grammars-v4`) | `antlr4-go/antlr` | 152 |
| Pure-Go tree-sitter port | `xo/transit` | 0 |

Only the winner, `github.com/odvcencio/gotreesitter` v0.59.0 (MIT), was fetched, into the throwaway module under `scripts/spikes/jvm-parser/` (never atlas's `go.mod`). ANTLR and `xo/transit` were not fetched or measured. Because the winner is a tree-sitter runtime, its Java node shapes match the cgo build and the walker (`treesitter_purego.go`) is the cgo walker with the API differences only; no ANTLR rewrite was needed.

## Results: gotreesitter (pure Go)

Parse correctness: all five fixtures report exactly the expected facts under `CGO_ENABLED=0` (same 7 harness tests as the cgo build, both with and without the subset tags). The broken file is flagged by `HasError`.

Speed (parse plus the fact walk; Go benchmark, 20 iterations, subset build; the synthetic 5,000-line figure varied between 18 and 25 ms across runs):

| Input | cgo tree-sitter | gotreesitter |
| --- | --- | --- |
| fixture (about 1 KB) | 0.24 ms | 0.19 ms |
| synthetic, about 5,000 lines | 40 ms | 18-25 ms |
| synthetic, about 50,000 lines | 410 ms | 182 ms |

Pure Go is about 2x faster than the cgo build on this walk, because the cgo build pays a cgo call per node. Memory is higher: about 67 MB allocated for the 50,000-line file against 26 MB for cgo. A `Parser` is not safe for concurrent use; the Extractor needs one parser per goroutine. Cold start (grammar load plus parse of the five fixtures) is 34 ms wall.

Binary size of the spike binary, stripped (`-trimpath -ldflags="-s -w"`), `CGO_ENABLED=0`:

| Build | darwin/arm64 | darwin/amd64 | linux/amd64 | linux/arm64 |
| --- | --- | --- | --- | --- |
| all bundled grammars (default tags) | 29.9 MB | 30.6 MB | 30.3 MB | 29.6 MB |
| `grammar_subset grammar_subset_java` | 9.4 MB | 10.1 MB | 10.0 MB | 9.2 MB |

The same imports with no parser are 1.57 MB, so the parser adds about 7.8 MB with the subset tags and about 28 MB without them; the tags are required. The cgo build adds about 0.7 MB (see above). On atlas's 9.82 MB binary that is roughly 17.6 MB with the subset tags.

Build matrix: all four release targets build from one host with `CGO_ENABLED=0` and no C toolchain; the linux/amd64 output is `ELF 64-bit, statically linked`. `scripts/build-release.sh`, the single `ubuntu-latest` runner, `install.sh` and `go build ./cmd/atlas` keep working. `go build ./cmd/atlas` in the checkout still succeeds.

Licence and supply chain: gotreesitter is MIT. Its README lists a few copyleft grammars (caddy, disassembly, jq, nim); the subset build does not embed them. Its `go.mod` has two requirements, against the cgo path's ten sibling grammar modules. The project is young (created 2026-02-20) and moves fast (v0.59.0, last push 2026-12-16), so pin the version.

## Choice

**gotreesitter, pure Go, `CGO_ENABLED=0`, subset tags.** It passes every fixture fact the cgo build does, parses about 2x faster, and keeps the single static binary, the one-runner four-target release and the documented build commands, which the cgo build would break (no Linux cross-compile from macOS here, glibc linking, a C compiler for `go install`). The costs are about 7.8 MB of binary instead of 0.7 MB, higher memory per parse, and dependence on a young project. The maintainer reviews this choice in the pull request.

## Follow-on work

- ISSUES-35 adds `github.com/odvcencio/gotreesitter` v0.59.0 (pinned) to atlas's `go.mod`, one parser per goroutine, and a per-file size cap to bound memory.
- Release build: add `-tags 'grammar_subset grammar_subset_java'` to `scripts/build-release.sh` and to any CI build or test job that compiles the Extractor; add a check that the release binary stays under an agreed size (about 18 MB expected).
- Update ADR-0005's Consequences (pure-Go parser chosen, cgo not needed) and the `go-tree-sitter` mention in `docs/design.md`.
- Re-measure when a newer gotreesitter release is adopted, and when the Extractor reads a Kotlin or Scala grammar, since each grammar adds a blob.
