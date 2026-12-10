# Distribute Atlas as release binaries with a one-line install script

Install today is `go install ./cmd/atlas` from a checkout, then fixing `~/go/bin` on PATH by hand. The CI template already pins `ATLAS_VERSION`, so tagged, versioned builds must exist for the pin to mean anything.

## Decisions

- **Tagged builds publish binaries.** Pushing a `v*` tag runs `.github/workflows/release.yml`, which builds darwin/linux × arm64/amd64 tarballs with `scripts/build-release.sh` — the same script anyone can run locally — and publishes them as release assets with a `checksums.txt`.
- **Asset names carry no version** (`atlas_darwin_arm64.tar.gz`, not `atlas_v0.1.0_…`) so the `/releases/latest/download/` shortcut and pinned `/releases/download/<tag>/` URLs serve the same file names.
- **A one-line install script, no Homebrew tap** (the ticket left "one of them, to be decided"). `install.sh` detects the platform, downloads the right tarball, verifies the sha256 checksum, installs to `~/.local/bin` (`ATLAS_PREFIX` overrides) and prints a PATH hint. A tap would need a second repository, a formula per release and its own update automation — more maintenance for the same result, and it only serves macOS while the script serves darwin and linux alike.
- **`atlas version` prints version and commit**, stamped at build time with `-ldflags -X` into `internal/buildinfo`; `go install` builds fall back to the VCS revision the go tool records.
- **`atlas doctor` carries the PATH check.** When the running binary's directory is missing from the PATH a login shell computes, doctor prints the shell-specific fix (the profile file for zsh or bash). Further checks (git, gh, Map clone, skill install) belong to the doctor story.

## Considered Options

- **Homebrew tap**: familiar to macOS users, but needs a separate tap repository and release automation, and does nothing for linux.
- **goreleaser**: the standard tool, but one more dependency and config format; `scripts/build-release.sh` is thirty lines of POSIX shell testable on any machine.
- **`go install` only**: works once tags exist, but compiles from source on every machine and in every CI run, and still leaves the PATH problem unsolved.

## Consequences

- Cutting a release is `git tag v0.x.y && git push --tags`; nothing else to run.
- The install one-liner is `curl -fsSL https://raw.githubusercontent.com/rcmendes/atlas/main/install.sh | sh`; pinning is `ATLAS_VERSION=v0.x.y`.
- `sha256sum` or `shasum` must exist for checksum verification; without either the script warns and skips rather than failing.
