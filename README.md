# MOSR

**MOSR** (*My Own Skill Repository*) is an interactive terminal application for organizing AI Agent Skills (`SKILL.md`) in your own GitHub repository, installing them into any project, and importing skills from external repositories.

With MOSR you can:

1. **Scan & publish local skills (`Local`)**: Discover skills inside any project folder, read their documentation and file trees, select one or more skills, and save them to a branch in your GitHub repository.
2. **Browse branches & install (`Repo`)**: Explore every branch in your skills repository, preview and copy the `npx skills add` install command (or run it directly when `-y` is enabled), and remove skills or entire branches.
3. **Import from external repositories (`Market`)**: Save external skill repositories as Marketplaces, browse their skills, and import selected skills into an existing or new branch of your own repository.

## Requirements

- **Git** configured with access to your GitHub account
- **Node.js / `npx`** *(optional)* — required only if you want MOSR to run `npx skills add` directly for you

## Installation

### macOS & Linux

```bash
curl -fsSL https://raw.githubusercontent.com/theroich/mosr/main/install.sh | sh
```

By default, `mosr` is installed into `~/.local/bin`. You can customize the destination folder or pick a specific version with `MOSR_INSTALL_DIR` and `MOSR_VERSION`:

```bash
MOSR_INSTALL_DIR=/usr/local/bin MOSR_VERSION=v0.1.0 sh -c 'curl -fsSL https://raw.githubusercontent.com/theroich/mosr/main/install.sh | sh'
```

### Using Go

```bash
go install github.com/theroich/mosr/cmd/mosr@latest
```

### Prebuilt Binaries

Download prebuilt archives for macOS, Linux, and Windows from the [GitHub Releases](https://github.com/theroich/mosr/releases) page, extract the `mosr` binary, and place it in a folder on your `PATH`.

## Getting Started

### 1. Configure your GitHub repository

Set the repository where MOSR should store your skills (you can also do this interactively anytime by pressing `c` inside MOSR):

```bash
mosr config set <your-username>/<your-skills-repo> --branch main
# or using a full HTTPS / SSH URL:
mosr config set https://github.com/<your-username>/<your-skills-repo>.git
```

### 2. Launch MOSR

```bash
mosr                     # Open Local mode in the current directory
mosr ./my-project        # Open Local mode in a specific directory
mosr browse              # Open My Repo mode directly
mosr marketplace browse  # Open Marketplaces mode directly
```

## User Guide

### 1. Local Mode

![MOSR Local Mode](docs/img/Local.png)

Use **Local** mode to find and back up skills from your machine into your repository:

- **Automatic discovery**: MOSR scans the current folder (press `d` to switch folders) and groups duplicate agent copies so you see each skill once with its source badges (`agents`, `claude`, etc.).
- **Inspect before saving**: Switch between **Overview & `SKILL.md`** (`1`) and **Files** (`2`) in the right-hand inspector to review instructions, metadata, and bundled files.
- **Filter & multi-select**: Press `/` to search by name, description, or source. Use `space` (or `x`) to toggle individual skills, `a` to select all, `u` (or `A`) to deselect all, and `i` to invert your selection.
- **Save to a branch**: Press `s` (or `enter`) to pick an existing branch or create a new one, choose whether to merge into or replace `skills/`, and push your selected skills.

### 2. My Repo Mode (`tab`)

![MOSR Repo Mode](docs/img/Repo.png)

Press `tab` (or run `mosr browse`) to explore the branches stored in your configured GitHub repository:

- **Branch & skill explorer**: Navigate branches on the left, open a branch (`→` or `enter`) to list its skills in the middle panel, and read `SKILL.md` or inspect its files on the right.
- **Install command bar**: Select one or more skills with `space` (or `a` / `u` to select all / deselect all) to build the exact `npx skills add` command at the bottom of the screen.
  - Toggle `-g` (`g`) for global installation, `-y` (`y`) to auto-confirm, and `--copy` (`o`) to copy files instead of symlinking.
  - Press `w` to copy the command to your clipboard or `p` to expand the full command preview.
  - When `-y` is enabled, press `e` to **run `npx skills add` directly in your current working directory**.
- **Clean up branches and skills**: Press `D` (or `delete`) from the skills panel to remove selected skills from the branch, or press `D` from the branches panel to delete the entire remote branch.

### 3. Marketplaces Mode (`tab`)

![MOSR Marketplaces Mode](docs/img/Market.png)

Press `tab` to cycle to **Market** (or `shift+tab` from **Local**, or run `mosr marketplace browse`) to pull skills from public or shared external repositories into your own:

- **Manage marketplaces**: Press `+` to add an external GitHub repository (with an optional custom display name and branch), or `D` to remove a saved marketplace from your list.
- **Browse & inspect**: Select a marketplace to view all skills inside it and read their documentation before importing.
- **Import to your repo**: Select the skills you want (`space`, `a` for all, `u` to deselect all) and press `s` to import them directly into an existing or new branch of your own MOSR repository.

## Keyboard & Mouse Shortcuts

| Key / Mouse | Action |
| --- | --- |
| `tab` / `shift+tab` | Switch between **Local**, **My Repo**, and **Marketplaces** |
| `↑` / `↓` or `j` / `k` | Move cursor or scroll inspector |
| `←` / `→` or `h` / `l` | Switch active panel (`List / Branches / Marketplaces` ↔ `Skills` ↔ `Inspector`) |
| `space` / `x` | Select or unselect skill |
| `a` / `u` (`A`) / `i` | Select all / Deselect all / Invert selection |
| `/` | Live filter skills by name, description, or source |
| `1` / `2` | Switch Inspector tab (`Overview & SKILL.md` / `Files`) |
| `s` / `enter` | Save local skills or import Marketplace skills into a branch |
| `+` | *(Market mode)* Add a Marketplace repository |
| `D` / `delete` | *(Repo mode)* Delete selected skills or entire branch / *(Market mode)* remove marketplace |
| `w` / `p` | *(Repo mode)* Copy / expand the `npx skills add` command |
| `g` / `y` / `o` | *(Repo mode)* Toggle `-g`, `-y`, and `--copy` flags on `npx skills add` |
| `e` | *(Repo mode, with `-y` enabled)* Run `npx skills add` directly in the current directory |
| `c` / `d` / `r` | Configure target repo / Change local folder / Refresh |
| `?` / `q` | Toggle help / Quit |

## Command-Line Usage

In addition to the interactive terminal interface, MOSR provides subcommands for scripting and quick operations:

| Command | Description |
| --- | --- |
| `mosr [directory]` | Open MOSR in Local mode on `directory` (`.` by default). Supports `--repo` and `--branch`. |
| `mosr browse` | Open MOSR directly in My Repo mode. |
| `mosr branches` | List branches, inspect branch skills (`--branch`), and print `npx skills add` commands. |
| `mosr branches remove-skills` | Delete one or more skills from a branch (`--branch`, `--skills id1,id2`). |
| `mosr branches delete <branch>` | Delete an entire remote branch (requires `--yes`). |
| `mosr marketplace add <repo>` | Save an external repository as a marketplace (`--name`, `--branch`). |
| `mosr marketplace list` | List saved marketplaces (`--json`). |
| `mosr marketplace browse` | Open MOSR directly in Marketplaces mode. |
| `mosr marketplace import <mp>` | Import skills into a new or existing branch (`--branch`, `--skills` or `--all`, `--replace`). |
| `mosr marketplace remove <mp>` | Remove a saved marketplace. |
| `mosr scan [directory]` | List detected skills in a local directory (`--json`). |
| `mosr config [set\|clear]` | Show or configure your target GitHub repository. |
| `mosr save [directory]` | Non-interactive save of local skills to a branch. |
| `mosr version` | Print the installed MOSR version (`--json`). |

### Examples

```bash
# List branches, or print the npx command for a branch with -g and -y
mosr branches
mosr branches --branch main -g -y

# Add a marketplace and import selected skills into a new branch
mosr marketplace add vercel-labs/agent-skills --name vercel
mosr marketplace import vercel --branch react-pack --skills vercel-react-best-practices

# Delete a skill from a branch or delete an entire branch
mosr branches remove-skills --branch react-pack --skills old-skill
mosr branches delete old-branch --yes
```

## Configuration & Storage

MOSR stores your saved configuration (`config.json`, containing your target repository, default branch, last directory, and saved marketplaces) in your system's user configuration folder:

- **macOS**: `~/Library/Application Support/mosr`
- **Linux**: `~/.config/mosr` (or `$XDG_CONFIG_HOME/mosr`)
- **Windows**: `%AppData%\mosr`

You can override this location anytime by setting the `MOSR_HOME` environment variable. Any temporary repository checkouts used while browsing, saving, or importing are automatically removed as soon as each operation finishes.

## Technical Documentation

Architecture details, build instructions, testing, and release workflows live in [`docs/README.md`](docs/README.md).
