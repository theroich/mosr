# MOSR

**MOSR** (*My Own Skill Repository*) is a Go CLI and **modern, interactive TUI** (Bubble Tea + Lip Gloss) built around three integrated modes:

1. **`📁 Local`**: Scan any folder for Agent Skills (`SKILL.md`), inspect their documentation and files, multi-select skills, and save them to a branch in your GitHub repository.
2. **`⎇ Repo [b]`**: List branches in your repository, browse skills per branch, generate (and copy or run directly when `-y` is enabled) the exact `npx skills add` install command, and **delete skills from a branch or delete an entire branch** (`D`).
3. **`🏪 Market [m]`**: Save external skill repositories as **Marketplaces**, browse their catalog, and import selected skills into an existing or new branch of your own repository (`s`).

## Requirements

- **Git** (`2.25+` recommended; tested with Apple Git `2.39.5`)
- **Go** `1.26+` (to build from source)
- **Node.js / `npx`** (optional, for running `npx skills add` directly from MOSR)

## Installation

### Install script (macOS / Linux)

Run [`install.sh`](install.sh) to download the latest release archive, verify its SHA256 checksum, and install `mosr` into `~/.local/bin` (override with `MOSR_INSTALL_DIR` or `MOSR_VERSION`):

```bash
# While the repository is private (uses authenticated `gh` CLI automatically):
./install.sh

# Or using a GitHub token without `gh`:
GITHUB_TOKEN=<your_token> ./install.sh

# Once the repository is public:
curl -fsSL https://raw.githubusercontent.com/theroich/mosr/main/install.sh | sh
```

### Go install

```bash
# While the repository is private:
GOPRIVATE=github.com/theroich/mosr go install github.com/theroich/mosr/cmd/mosr@latest

# Once the repository is public:
go install github.com/theroich/mosr/cmd/mosr@latest
```

### Build from source

```bash
make build
# or:
go build -o mosr ./cmd/mosr
```

## Quick Start

### 1. Configure your GitHub repository

You can configure it via CLI or directly inside MOSR by pressing `c`:

```bash
./mosr config set theroich/mosr-skills --branch main
# or using a full HTTPS / SSH URL:
./mosr config set https://github.com/theroich/mosr-skills.git
```

### 2. Launch MOSR

```bash
./mosr                     # Local mode on current directory
./mosr ./my-project        # Local mode on a specific directory
./mosr browse              # My Repo mode (branches, npx skills, delete)
./mosr marketplace browse  # Marketplaces mode (add repos & import)
```

### TUI Keyboard & Mouse Shortcuts

| Key / Mouse | Action |
| --- | --- |
| `b` / `m` | Switch between **Local**, **My Repo (`b`)**, and **Marketplaces (`m`)** |
| `↑` / `↓` or `j` / `k` | Move cursor or scroll inspector |
| `←` / `→` or `tab` | Switch panel (`Branches/Marketplaces` → `Skills` → `Inspector`) |
| `space` / `x` | Select or unselect skill |
| `a` / `i` | Select all / Invert selection |
| `/` | Live filter skills by name, description, tag, or source |
| `1` / `2` | Switch Inspector tab (`Overview & SKILL.md` / `Files`) |
| `s` / `enter` | Save local skills or **import from Marketplace** into a branch (new or existing) |
| `+` | (Market mode) Add a Marketplace repository |
| `D` / `delete` | (Repo mode) **Delete skills or entire branch** / (Market mode) remove marketplace |
| `w` / `p` | (Repo mode) Copy / expand the `npx skills add` command |
| `g` / `y` / `o` | (Repo mode) Toggle `-g`, `-y`, and `--copy` flags on `npx skills add` |
| `e` | (Repo mode, when `-y` is enabled) **Run `npx skills add` directly in the current directory** |
| `c` / `d` / `r` | Configure repo / Change directory / Refresh |
| `?` / `q` | Help / Quit |

## CLI Subcommands

| Command | Description |
| --- | --- |
| `mosr [directory]` | Open MOSR in Local mode on `directory` (`.` by default). Supports `--repo` and `--branch`. |
| `mosr browse` | Open MOSR directly in the repository branch explorer (`⎇ Repo`). |
| `mosr branches` | List branches, inspect branch skills (`--branch`), and generate `npx skills add`. |
| `mosr branches remove-skills` | Delete one or more skills from a branch (`--branch`, `--skills id1,id2`). |
| `mosr branches delete <branch>` | Delete an entire remote branch (requires `--yes`). |
| `mosr marketplace add <repo>` | Save an external repository as a skill marketplace (`--name`, `--branch`). |
| `mosr marketplace list` | List saved marketplaces (`--json`). |
| `mosr marketplace browse` | Open MOSR directly in Marketplaces mode. |
| `mosr marketplace import <mp>` | Import skills into a new or existing branch (`--branch`, `--skills` or `--all`, `--replace`). |
| `mosr marketplace remove <mp>` | Remove a saved marketplace. |
| `mosr scan [directory]` | List detected skills in a local directory (`--json`). |
| `mosr config [set\|clear]` | Show or configure your target GitHub repository. |
| `mosr save [directory]` | Non-interactive save of local skills to a branch. |
| `mosr version` | Print MOSR version, commit, and build metadata (`--json`). |

### CLI Examples

```bash
# List branches and inspect skills + npx command
./mosr branches
./mosr branches --branch main -g -y

# Add a marketplace and import selected skills into a new branch
./mosr marketplace add vercel-labs/agent-skills --name vercel
./mosr marketplace import vercel --branch react-pack --skills vercel-react-best-practices

# Delete a skill from a branch or delete an entire branch
./mosr branches remove-skills --branch react-pack --skills old-skill
./mosr branches delete old-branch --yes
```

## Development Verification

```bash
make test
# or directly:
go vet ./...
go test -race -v ./...
```

## Versioning & Releases

MOSR follows [Semantic Versioning](https://semver.org/) (`vMAJOR.MINOR.PATCH`, with optional prerelease suffixes such as `v0.1.0-rc.1`):

1. Ensure `main` is clean and all checks pass (`make test`).
2. Create and push a SemVer tag:

```bash
make release VERSION=v0.1.0
```

Pushing any `v*` tag triggers [`.github/workflows/release.yml`](.github/workflows/release.yml), which runs `go vet` and `go test -race`, then invokes GoReleaser ([`.goreleaser.yaml`](.goreleaser.yaml)) to publish cross-platform binaries (`darwin`, `linux`, `windows` for `amd64` and `arm64`), `checksums.txt`, and changelog notes on GitHub Releases (marking `-rc`/prerelease tags automatically).
