# MOSR Technical Documentation

Technical reference for contributors, maintainers, and developers working on **MOSR** (*My Own Skill Repository*). For end-user installation and usage instructions, see the [User Manual](../README.md).

## Contents

- **[Architecture](architecture.md)** — Package layout, skill scanner and symlink deduplication, ephemeral Git staging workspaces, on-disk `config.json` schema, and CLI exit codes.
- **[Development & Releases](development.md)** — Local builds, build-time version injection, test suite, GitHub Actions CI/CD, GoReleaser v2 packaging, and the `install.sh` installer internals.

## Technology Stack

- **Language & Toolchain**: Go `1.26+` (`CGO_ENABLED=0` static builds)
- **CLI Framework**: Cobra (`github.com/spf13/cobra`)
- **Terminal UI**: Bubble Tea (`github.com/charmbracelet/bubbletea`), Bubbles, Lip Gloss
- **YAML Parsing**: `go.yaml.in/yaml/v3`
- **Clipboard**: `github.com/atotto/clipboard`
- **Packaging & CI**: GoReleaser v2 ([`../.goreleaser.yaml`](../.goreleaser.yaml)) + GitHub Actions ([`../.github/workflows/`](../.github/workflows/))
