// Package remote inspects branches in a GitHub/Git repository, scans their skills,
// and generates ready-to-run `npx skills add` installation commands.
package remote

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/theroich/mosr/internal/errs"
	"github.com/theroich/mosr/internal/git"
	"github.com/theroich/mosr/internal/skills"
	"github.com/theroich/mosr/internal/state"
)

var (
	safeArgPattern = regexp.MustCompile(`^[A-Za-z0-9_./:@#+-]+$`)
	npxBinary      = "npx"
)

// BranchSnapshot holds the scanned skills and head commit info for a single remote branch.
type BranchSnapshot struct {
	Repo          git.RepoRef       `json:"repo"`
	Branch        string            `json:"branch"`
	CommitSHA     string            `json:"commit_sha"`
	ShortSHA      string            `json:"short_sha"`
	CommitSubject string            `json:"commit_subject,omitempty"`
	CommitAuthor  string            `json:"commit_author,omitempty"`
	CommitDateRel string            `json:"commit_date_rel,omitempty"`
	Scan          skills.ScanResult `json:"scan"`
}

// InstallCmdOptions configures optional flags on the generated `npx skills add` command.
type InstallCmdOptions struct {
	Global bool
	Yes    bool
	Copy   bool
	Agent  string
}

// FetchBranchSkills fetches branch from repoURL into a clean temporary directory,
// scans its Agent Skills into memory, and cleans up the temporary checkout.
func FetchBranchSkills(ctx context.Context, homeDir, repoURL, branch string) (BranchSnapshot, error) {
	repoRef, err := git.NormalizeRepoURL(repoURL)
	if err != nil {
		return BranchSnapshot{}, err
	}
	b := strings.TrimSpace(branch)
	if err := git.CheckBranchName(ctx, b); err != nil {
		return BranchSnapshot{}, err
	}

	home := homeDir
	if home == "" {
		home, err = state.HomeDir()
		if err != nil {
			return BranchSnapshot{}, err
		}
	}
	if err := state.EnsureHomeLayout(home); err != nil {
		return BranchSnapshot{}, err
	}

	tmpDir, err := os.MkdirTemp(state.TmpDir(home), "browse-*")
	if err != nil {
		return BranchSnapshot{}, errs.Opf(home, "check disk space and permissions", err, "could not create temporary directory")
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	if _, err := git.Run(ctx, tmpDir, nil, nil, "init", "--quiet"); err != nil {
		return BranchSnapshot{}, err
	}
	if _, err := git.Run(ctx, tmpDir, nil, nil, "remote", "add", "origin", repoRef.CloneURL); err != nil {
		return BranchSnapshot{}, err
	}
	if _, err := git.Run(ctx, tmpDir, nil, nil, "fetch", "--no-tags", "--depth=1", "origin", "refs/heads/"+b); err != nil {
		return BranchSnapshot{}, err
	}
	if _, err := git.Run(ctx, tmpDir, nil, nil, "checkout", "--quiet", "FETCH_HEAD"); err != nil {
		return BranchSnapshot{}, err
	}

	logOut, err := git.RunString(ctx, tmpDir, nil, "log", "-1", "--format=%H%x00%s%x00%an%x00%cr", "FETCH_HEAD")
	if err != nil {
		return BranchSnapshot{}, err
	}
	var sha, subject, author, dateRel string
	parts := strings.Split(logOut, "\x00")
	if len(parts) >= 1 {
		sha = strings.TrimSpace(parts[0])
	}
	if len(parts) >= 2 {
		subject = strings.TrimSpace(parts[1])
	}
	if len(parts) >= 3 {
		author = strings.TrimSpace(parts[2])
	}
	if len(parts) >= 4 {
		dateRel = strings.TrimSpace(parts[3])
	}

	scanRes, err := skills.Scan(ctx, tmpDir)
	if err != nil {
		return BranchSnapshot{}, err
	}
	// Strip ephemeral temp path prefixes from Locations/RootDir for clean display.
	scanRes.RootDir = repoRef.Display + "#" + b

	short := sha
	if len(short) > 7 {
		short = short[:7]
	}

	return BranchSnapshot{
		Repo:          repoRef,
		Branch:        b,
		CommitSHA:     sha,
		ShortSHA:      short,
		CommitSubject: subject,
		CommitAuthor:  author,
		CommitDateRel: dateRel,
		Scan:          scanRes,
	}, nil
}

// InstallRunResult holds the outcome of executing `npx skills` in a target directory.
type InstallRunResult struct {
	Command  string
	WorkDir  string
	Output   string
	Duration time.Duration
}

// BuildInstallArgs returns the argument slice for `npx` (excluding the leading `npx` binary and `-y` wrapper).
func BuildInstallArgs(repo git.RepoRef, branch string, selected []skills.Skill, opts InstallCmdOptions) []string {
	source := FormatNPXSource(repo, branch)
	if source == "" {
		return nil
	}

	args := []string{"skills", "add", source}
	for _, sk := range selected {
		name := strings.TrimSpace(sk.Name)
		if name == "" {
			name = sk.ID
		}
		if name == "" {
			continue
		}
		args = append(args, "--skill", name)
	}

	if opts.Global {
		args = append(args, "-g")
	}
	if opts.Copy {
		args = append(args, "--copy")
	}
	if a := strings.TrimSpace(opts.Agent); a != "" {
		args = append(args, "-a", a)
	}
	if opts.Yes {
		args = append(args, "-y")
	}
	return args
}

// BuildInstallCommand builds the `npx skills add` command for the selected skills on a repository branch.
func BuildInstallCommand(repo git.RepoRef, branch string, selected []skills.Skill, opts InstallCmdOptions) string {
	args := BuildInstallArgs(repo, branch, selected, opts)
	if len(args) == 0 {
		return ""
	}
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, "npx")
	for _, a := range args {
		parts = append(parts, shellQuote(a))
	}
	return strings.Join(parts, " ")
}

// RunInstallCommand runs `npx -y skills add ...` directly inside workDir when opts.Yes is true.
func RunInstallCommand(ctx context.Context, workDir string, repo git.RepoRef, branch string, selected []skills.Skill, opts InstallCmdOptions) (InstallRunResult, error) {
	if !opts.Yes {
		return InstallRunResult{}, errs.Usagef("enable -y before running npx skills directly")
	}
	if len(selected) == 0 {
		return InstallRunResult{}, errs.Usagef("select at least one skill to install")
	}
	dir := strings.TrimSpace(workDir)
	if dir == "" {
		dir = "."
	}
	resolvedDir, err := state.RealPath(dir)
	if err != nil {
		return InstallRunResult{}, errs.Opf(dir, "check target directory path", err, "could not resolve directory %q", dir)
	}
	info, err := os.Stat(resolvedDir)
	if err != nil || !info.IsDir() {
		return InstallRunResult{}, errs.Usagef("target directory %q does not exist or is not a folder", resolvedDir)
	}

	args := BuildInstallArgs(repo, branch, selected, opts)
	if len(args) == 0 {
		return InstallRunResult{}, errs.Usagef("missing repository or branch to build npx command")
	}

	displayCmd := BuildInstallCommand(repo, branch, selected, opts)
	// Pass -y before `skills` so npx itself never pauses on `Ok to proceed? (y)`.
	execArgs := append([]string{"-y"}, args...)
	cmd := exec.CommandContext(ctx, npxBinary, execArgs...)
	cmd.Dir = resolvedDir
	cmd.Stdin = nil

	start := time.Now()
	outBytes, runErr := cmd.CombinedOutput()
	elapsed := time.Since(start)
	cleanOut := strings.TrimSpace(ansi.Strip(string(outBytes)))

	res := InstallRunResult{
		Command:  displayCmd,
		WorkDir:  resolvedDir,
		Output:   cleanOut,
		Duration: elapsed,
	}
	if runErr != nil {
		if cleanOut != "" {
			return res, errs.Opf(resolvedDir, "check npx skills output or network access", runErr, "npx skills failed: %s", tailLines(cleanOut, 6))
		}
		return res, errs.Opf(resolvedDir, "ensure Node.js/npx is installed", runErr, "npx skills failed")
	}
	return res, nil
}

func tailLines(s string, maxLines int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) <= maxLines {
		return strings.Join(lines, " | ")
	}
	return strings.Join(lines[len(lines)-maxLines:], " | ")
}

// FormatNPXSource formats repo + branch into the source argument expected by `npx skills add`.
func FormatNPXSource(repo git.RepoRef, branch string) string {
	b := strings.TrimSpace(branch)
	base := strings.TrimSpace(repo.CloneURL)

	switch {
	case strings.HasPrefix(repo.CloneURL, "https://github.com/") || strings.HasPrefix(repo.CloneURL, "http://github.com/"):
		if repo.Display != "" {
			base = repo.Display
		}
	case base == "":
		base = strings.TrimSpace(repo.Display)
	}
	if base == "" {
		return ""
	}
	// Local filesystem paths do not take a #branch suffix in npx skills.
	if strings.HasPrefix(base, "/") || strings.HasPrefix(base, "file://") {
		return base
	}
	if b != "" {
		return fmt.Sprintf("%s#%s", base, b)
	}
	return base
}

func shellQuote(s string) string {
	if s != "" && safeArgPattern.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}
