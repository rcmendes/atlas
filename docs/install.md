# Install

## One-line install

```bash
curl -fsSL https://raw.githubusercontent.com/rcmendes/atlas/main/install.sh | sh
```

The script detects your platform (darwin/linux, arm64/amd64), downloads the latest release tarball, verifies its sha256 checksum and installs the binary to `~/.local/bin`.

Environment overrides:

| Variable | Default | Meaning |
| --- | --- | --- |
| `ATLAS_VERSION` | latest release | pin a release tag, e.g. `ATLAS_VERSION=v0.1.0` |
| `ATLAS_PREFIX` | `~/.local/bin` | where the binary lands |

```bash
curl -fsSL https://raw.githubusercontent.com/rcmendes/atlas/main/install.sh | ATLAS_VERSION=v0.1.0 sh
```

Running the script again upgrades Atlas. When an `atlas` skill is already installed, it also runs `atlas install`, so the skills match the new binary. A Workspace-specific skill from atlas v0.16 is left alone: migrate that machine with `atlas setup <folder of clones> --name <workspace>`, which lists the Workspace and then installs the current skill.

If the install directory is not on PATH, the script says so. Add it permanently (the line depends on your shell), then verify:

```bash
atlas doctor
```

## Troubleshoot with Atlas doctor

`atlas doctor` compares the directory holding the running binary with the PATH a login shell computes and prints the exact fix for zsh or bash when they disagree. It also checks the installed harness files, including that they were written by the running Atlas version (each file records it; the fix is `atlas install`) and that none is the v0.16 Workspace-specific skill. It flags a v0.16 `~/.atlas/<name>/<name>` Map folder, which `atlas setup` moves up. It checks registered Map homes (including whether a resolvable remote contains the entry's Map folder) and Workspace scan state. When the scan root is known (recorded in the Workspace list or by the last local-only scan, or inferred for an in-Repository Map), missing Repository clones are blocking failures; when Atlas cannot determine that root, doctor says so explicitly in a non-blocking warning instead of passing the check.

## Verify

```bash
atlas version    # prints the release version and commit, e.g. atlas v0.1.0 (0123456789ab)
```

A build straight from a checkout prints `atlas dev` plus the commit when the go tool recorded one.

## From source

```bash
go install -tags grammar_subset,grammar_subset_java github.com/rcmendes/atlas/cmd/atlas@v0.1.0   # pinned
CGO_ENABLED=0 go build -tags grammar_subset,grammar_subset_java ./cmd/atlas                    # from a checkout
```

`go install` compiles from source on every machine; the release binaries are the fast path and are what CI should use.

The JVM messaging Extractor reads Java source through gotreesitter (`github.com/odvcencio/gotreesitter`, pinned in `go.mod` and `go.sum`), a pure-Go tree-sitter runtime. It needs no C compiler and no network at build time beyond fetching the pinned module. The build tags `grammar_subset` and `grammar_subset_java` embed only the Java grammar. Release builds (`scripts/build-release.sh`) always set them and strip the binary (`-s -w`), which gives about 16 MB on darwin/arm64; without the tags gotreesitter embeds every bundled grammar and the binary grows to about 37 MB. A local build or `go install` without the tags still works and reads Java the same way, only larger, so the tags are recommended and not required. Measured sizes per target are in `docs/spikes/jvm-parser-build.md`. ADR-0005 records the decision.

## Cutting a release

```bash
git tag v0.1.0 && git push origin v0.1.0
```

`.github/workflows/release.yml` builds the four tarballs with `scripts/build-release.sh` — the same script you can run locally — and publishes them plus `checksums.txt` as release assets. Asset names carry no version (`atlas_darwin_arm64.tar.gz`) so both `/releases/latest/download/…` and pinned `/releases/download/<tag>/…` URLs work.

The build stamps version and commit with `-ldflags -X` into `internal/buildinfo`; that stamp is what `atlas version` prints.

## Third-party code in the binary

`atlas view` embeds Cytoscape.js 3.35.1, cytoscape-fcose 2.2.0, cose-base 2.2.0 and layout-base 2.0.1, all MIT-licensed. Their licence files sit beside them in `internal/adapters/mapview/assets/vendor/` (ADR-0009).
