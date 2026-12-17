# Implement Atlas in Go

The design was first drafted for TypeScript on Bun. Atlas is a CLI that teams run locally and in CI, so it should install as one static binary with a fixed toolchain and no runtime to manage. Go gives that with `go build`.

## Decisions

- **Go, one static binary.** Built with `go build`; the binary currently builds with `CGO_ENABLED=0`.
- **Identifiers are distinct Go types** with validating `From`/`Of` constructors (for example `RepositoryName`, `UnitKey`). There is no Zod or branded-type layer.
- **Ports and adapters stay as designed**: one adapter per Extractor behind the Extractor port.

## Considered Options

- **TypeScript on Bun** (the original draft): fast to write, but the compiled binary bundles a runtime and ties installs to Bun's release cadence.

## Consequences

Java source is parsed with gotreesitter (`github.com/odvcencio/gotreesitter`), a pure-Go tree-sitter runtime, so the binary still builds with `CGO_ENABLED=0` and release builds need no C toolchain. The cgo go-tree-sitter binding was not adopted. Builds set `-tags grammar_subset,grammar_subset_java` to embed only the Java grammar; without them every bundled grammar is embedded and the binary grows from about 16 MB to about 37 MB (darwin/arm64, stripped). `scripts/build-release.sh` sets the tags and strips the binary. The module is pinned in `go.mod` and `go.sum`, so the build needs no network access beyond the module cache.
