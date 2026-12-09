# Implement Atlas in Go

The design was first drafted for TypeScript on Bun. Atlas is a CLI that teams run locally and in CI, so it should install as one static binary with a fixed toolchain and no runtime to manage. Go gives that with `go build`.

## Decisions

- **Go, one static binary.** Built with `go build`; the binary currently builds with `CGO_ENABLED=0`.
- **Identifiers are distinct Go types** with validating `From`/`Of` constructors (for example `RepositoryName`, `UnitKey`). There is no Zod or branded-type layer.
- **Ports and adapters stay as designed**: one adapter per Extractor behind the Extractor port.

## Considered Options

- **TypeScript on Bun** (the original draft): fast to write, but the compiled binary bundles a runtime and ties installs to Bun's release cadence.

## Consequences

Source parsing through tree-sitter (go-tree-sitter) needs cgo. It is not used yet, so the binary still builds with `CGO_ENABLED=0`; adopting it means CI and release builds need a C toolchain, or a pure-Go parser instead.
