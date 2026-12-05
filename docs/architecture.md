# Architecture

MOSR is structured around a thin CLI/TUI presentation layer backed by self-contained internal packages for skill discovery, ephemeral Git operations, remote inspection, and atomic local configuration.

## Package Map

| Path | Responsibility |
| --- | --- |
| [`cmd/mosr/main.go`](../cmd/mosr/main.go) | Process entrypoint; passes args and `os.Stdout`/`os.Stderr` to `cli.Execute` and exits with the mapped code. |
| [`internal/cli/`](../internal/cli/) | Cobra command tree (`root`, `browse`, `branches`, `marketplace`, `scan`, `config`, `save`, `version`), table/JSON output, and build metadata (`version.go`). |
| [`internal/tui/`](../internal/tui/) | Interactive Bubble Tea + Lip Gloss UI across **Local**, **Repo**, and **Market** modes, inspector tabs, modals, and mouse/keyboard handling. |
| [`internal/skills/`](../internal/skills/) | Recursive local skill scanner, `SKILL.md` YAML frontmatter parser, content hashing, and symlink deduplication. |
| [`internal/git/`](../internal/git/) | Git subprocess runner (`runner.go`), repository URL normalization, branch name validation, and remote branch queries (`repo.go`). |
| [`internal/publisher/`](../internal/publisher/) | Branch publishing (`Save` with `merge`/`replace`), marketplace importing (`ImportFromMarketplace`), skill removal (`DeleteSkills`), and branch deletion (`DeleteBranch`). |
| [`internal/remote/`](../internal/remote/) | Remote branch snapshot fetching (`FetchBranchSkills`), `npx skills add` command generation, and direct `npx` execution. |
| [`internal/state/`](../internal/state/) | `MOSR_HOME` / `os.UserConfigDir()` path resolution (`paths.go`), `config.json` loading (`config.go`), and atomic temp-file writes (`atomic.go`). |
| [`internal/errs/`](../internal/errs/) | Structured `CLIError` types with resource/action hints and deterministic exit codes. |

## Local Skill Scanning & Symlink Deduplication

`skills.Scan` ([`internal/skills/scanner.go`](../internal/skills/scanner.go)) traverses the target directory up to `maxScanDepth = 6`, skipping build/cache folders such as `.git`, `node_modules`, `vendor`, `dist`, `build`, `.next`, `.nuxt`, `.venv`, `venv`, `__pycache__`, `.cache`, `target`, `.harness-home`, `.harness`, `.mosr-home`, and `.mosr`.

Many agent tools install the same skill into multiple directories (for example `.agents/skills/<name>` and a symlink at `.claude/skills/<name>`). To avoid duplicate entries while keeping source visibility:

1. Each directory is resolved via `filepath.EvalSymlinks` before checking `visitedWalkDirs`.
2. If `<canonicalDir>/SKILL.md` exists as a regular file, that location and its inferred source badge are recorded under `canonicalDir` before deciding whether to skip further descent.
3. Deduplicated entries appear once in the skill list with all detected `locations` and `sources` preserved.

## Ephemeral Git Workspace Model

MOSR never modifies or requires a local Git clone in the directory you are scanning, and it never keeps persistent cloned repositories on disk:

- **Browse & inspect** ([`internal/remote/remote.go`](../internal/remote/remote.go)): Creates a temporary directory under `<MOSR_HOME>/tmp/browse-*`, initializes an empty repo, performs `git fetch --no-tags --depth=1 origin refs/heads/<branch>`, checks out `FETCH_HEAD`, scans skills in memory, and deletes the temporary directory with `defer os.RemoveAll`.
- **Publish, import, & delete** ([`internal/publisher/publisher.go`](../internal/publisher/publisher.go), [`internal/publisher/manage.go`](../internal/publisher/manage.go)): Uses `<MOSR_HOME>/tmp/publish-*` and `import-src-*` shallow checkouts. Branch updates copy selected skills into `skills/<id>/` (either merging alongside existing skills or replacing `skills/`), commit with `-c commit.gpgsign=false` (defaulting `user.name=MOSR` / `user.email=mosr@local` only when Git identity is unset), push `HEAD:refs/heads/<branch>`, and clean up the temporary directory immediately afterward.

## On-Disk State & `config.json`

State paths are resolved by [`internal/state/paths.go`](../internal/state/paths.go):

- If `MOSR_HOME` is set, MOSR resolves it (expanding `~` and symlinks).
- Otherwise, MOSR uses `filepath.Join(os.UserConfigDir(), "mosr")`.
- Directories use `0700` permissions and state files use `0600` permissions.

[`internal/state/atomic.go`](../internal/state/atomic.go) writes `config.json` atomically (`os.CreateTemp` in the destination directory → `Chmod` → `Sync` → `Close` → `os.Rename`).

Current `config.json` schema (`SchemaVersion = 1`, [`internal/state/config.go`](../internal/state/config.go)):

```json
{
  "schema_version": 1,
  "repo_url": "owner/skills-repo",
  "default_branch": "main",
  "last_dir": "/path/to/last/project",
  "marketplaces": [
    {
      "name": "vercel",
      "repo_url": "vercel-labs/agent-skills",
      "branch": "main"
    }
  ]
}
```

## CLI Exit Codes

Defined in [`internal/errs/errs.go`](../internal/errs/errs.go):

| Code | Constant | Meaning |
| --- | --- | --- |
| `0` | `ExitOK` | Command completed successfully. |
| `1` | `ExitError` | General operational or filesystem error. |
| `2` | `ExitUsage` | Invalid arguments, flags, or input configuration. |
| `3` | `ExitConflict` | Resource/branch conflict or safety constraint. |
| `4` | `ExitGit` | Git command or transport failure. |
