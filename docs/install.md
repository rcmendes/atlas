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

If the install directory is not on PATH, the script says so. Add it permanently (the line depends on your shell), then verify:

```bash
atlas doctor
```

## Troubleshoot with Atlas doctor

`atlas doctor` compares the directory holding the running binary with the PATH a login shell computes and prints the exact fix for zsh or bash when they disagree. It also checks the installed harness files, registered Map homes (including whether a resolvable remote contains the configured Workspace path) and Workspace scan state. For an in-Repository Map whose scan root can be inferred, or a local-only Map whose last scan recorded its `--root`, missing Repository clones are blocking failures; when Atlas cannot determine that root, doctor says so explicitly in a non-blocking warning instead of passing the check.

## Verify

```bash
atlas version    # prints the release version and commit, e.g. atlas v0.1.0 (0123456789ab)
```

A build straight from a checkout prints `atlas dev` plus the commit when the go tool recorded one.

## From source

```bash
go install github.com/rcmendes/atlas/cmd/atlas@v0.1.0   # pinned
CGO_ENABLED=0 go build ./cmd/atlas                    # from a checkout
```

`go install` compiles from source on every machine; the release binaries are the fast path and are what CI should use.

## Cutting a release

```bash
git tag v0.1.0 && git push origin v0.1.0
```

`.github/workflows/release.yml` builds the four tarballs with `scripts/build-release.sh` — the same script you can run locally — and publishes them plus `checksums.txt` as release assets. Asset names carry no version (`atlas_darwin_arm64.tar.gz`) so both `/releases/latest/download/…` and pinned `/releases/download/<tag>/…` URLs work.

The build stamps version and commit with `-ldflags -X` into `internal/buildinfo`; that stamp is what `atlas version` prints.
