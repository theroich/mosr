# Development & Releases

## Prerequisites

- **Go** `1.26+`
- **Git** `2.25+` (tested with Apple Git `2.39.5`)
- **Node.js / `npx`** *(optional)* — for end-to-end testing of direct `npx skills add` execution

## Building from Source

Use the [`Makefile`](../Makefile) to compile or install `mosr` with Git-derived version metadata:

```bash
make build    # Builds ./mosr with -ldflags Version, Commit, and BuildDate
make install  # Installs mosr into $(go env GOPATH)/bin
make clean    # Removes ./mosr and ./dist
```

Or build directly with Go:

```bash
go build -o mosr ./cmd/mosr
```

### Build-Time Version Metadata

[`internal/cli/version.go`](../internal/cli/version.go) exposes three variables overridden via `-ldflags`:

- `github.com/theroich/mosr/internal/cli.Version` (default `"dev"`)
- `github.com/theroich/mosr/internal/cli.Commit` (default `"none"`)
- `github.com/theroich/mosr/internal/cli.BuildDate` (default `"unknown"`)

When built without `-ldflags` (for example via `go install github.com/theroich/mosr/cmd/mosr@v0.1.0`), `CurrentBuildInfo()` falls back to `runtime/debug.ReadBuildInfo()` to populate the module version and `vcs.revision` / `vcs.time` settings. Inspect metadata anytime with:

```bash
mosr --version
mosr version --json
```

## Verification & Testing

Run the full check suite (including the Go race detector):

```bash
make test
# Equivalent to:
go vet ./...
go test -race -count=1 ./...
```

## CI/CD & Automated Releases

### Continuous Integration ([`.github/workflows/ci.yml`](../.github/workflows/ci.yml))

Runs on every push to `main` and every pull request (`ubuntu-latest`, Go version from [`go.mod`](../go.mod)):

1. `go vet ./...`
2. `go test -race -count=1 ./...`
3. `go build ./cmd/mosr`

### Release Pipeline ([`.github/workflows/release.yml`](../.github/workflows/release.yml) & [`.goreleaser.yaml`](../.goreleaser.yaml))

MOSR follows Semantic Versioning (`vMAJOR.MINOR.PATCH`, with optional prerelease suffixes such as `v0.1.0-rc.1`).

To tag and trigger a release from a clean `main` branch:

```bash
make release VERSION=v0.1.0
```

`make release` verifies that `VERSION` was passed on the command line, matches SemVer (`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`), and that `git status --porcelain` is empty before creating an annotated tag and pushing it to `origin`.

Pushing any `v*` tag runs `.github/workflows/release.yml` (`fetch-depth: 0`, `permissions: contents: write`), which runs `go vet` and `go test -race` and then executes GoReleaser v2 (`release --clean`):

- Runs `go mod verify` as a pre-build hook.
- Cross-compiles static (`CGO_ENABLED=0`) binaries for `darwin`, `linux`, and `windows` (`amd64` and `arm64`).
- Packages `.tar.gz` archives for macOS/Linux and `.zip` archives for Windows (`mosr_<version>_<os>_<arch>`).
- Generates `checksums.txt` and grouped release notes (excluding `docs:`, `test:`, and `chore:` commits).
- Marks prerelease tags (`prerelease: auto`) automatically.

## Installer Script Mechanics ([`install.sh`](../install.sh))

[`install.sh`](../install.sh) is POSIX `/bin/sh` (`set -eu`) with no `jq` dependency:

- Detects OS (`darwin` / `linux`) and architecture (`amd64` / `arm64`).
- Supports three download paths:
  1. Authenticated `gh` CLI (`gh release view` / `gh release download`) unless `MOSR_NO_GH=1`.
  2. `curl` with `GITHUB_TOKEN` or `GH_TOKEN` via the GitHub Release Assets API (`Accept: application/octet-stream`), supporting private repositories.
  3. Unauthenticated `curl` from `https://github.com/theroich/mosr/releases/download/...` for public repositories.
- Verifies archive integrity against `checksums.txt` via `sha256sum` or `shasum -a 256` before installing into `${MOSR_INSTALL_DIR:-$HOME/.local/bin}/mosr`.
