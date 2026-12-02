// Package publisher commits and pushes selected Agent Skills to a GitHub repository branch.
package publisher

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/theroich/mosr/internal/errs"
	"github.com/theroich/mosr/internal/git"
	"github.com/theroich/mosr/internal/skills"
	"github.com/theroich/mosr/internal/state"
)

// SaveMode controls how skills/ in the target branch is updated.
type SaveMode string

const (
	// ModeMerge adds or updates selected skills in skills/ while preserving existing files and other skills.
	ModeMerge SaveMode = "merge"
	// ModeReplace replaces the skills/ directory with only the newly selected skills.
	ModeReplace SaveMode = "replace"
)

// SaveOptions configures a Save operation.
type SaveOptions struct {
	HomeDir    string
	RepoURL    string
	Branch     string
	Skills     []skills.Skill
	Message    string
	Mode       SaveMode
	DryRun     bool
	OnProgress func(stage, detail string)
}

// SaveResult summarizes what was saved or previewed.
type SaveResult struct {
	RepoDisplay      string   `json:"repo"`
	WebURL           string   `json:"web_url,omitempty"`
	Branch           string   `json:"branch"`
	CommitSHA        string   `json:"commit_sha,omitempty"`
	ShortSHA         string   `json:"short_sha,omitempty"`
	CreatedBranch    bool     `json:"created_branch"`
	NoChanges        bool     `json:"no_changes,omitempty"`
	SavedSkills      []string `json:"saved_skills"`
	SkippedForbidden []string `json:"skipped_forbidden,omitempty"`
}

// Save packages selected skills into skills/<id>/ inside Branch on RepoURL and pushes to origin.
func Save(ctx context.Context, opts SaveOptions) (SaveResult, error) {
	if len(opts.Skills) == 0 {
		return SaveResult{}, errs.Usagef("select at least one skill to save")
	}
	repoRef, err := git.NormalizeRepoURL(opts.RepoURL)
	if err != nil {
		return SaveResult{}, err
	}
	branch := strings.TrimSpace(opts.Branch)
	if err := git.CheckBranchName(ctx, branch); err != nil {
		return SaveResult{}, err
	}
	mode := opts.Mode
	if mode == "" {
		mode = ModeMerge
	}

	seenIDs := make(map[string]bool, len(opts.Skills))
	savedIDs := make([]string, 0, len(opts.Skills))
	for _, sk := range opts.Skills {
		if err := skills.ValidateID(sk.ID); err != nil {
			return SaveResult{}, err
		}
		if seenIDs[sk.ID] {
			return SaveResult{}, errs.Conflictf(sk.ID, "uncheck the duplicate skill", "duplicate skill ID in selection: %q", sk.ID)
		}
		seenIDs[sk.ID] = true
		savedIDs = append(savedIDs, sk.ID)
	}
	sort.Strings(savedIDs)

	progress := func(stage, detail string) {
		if opts.OnProgress != nil {
			opts.OnProgress(stage, detail)
		}
	}

	progress("remote", fmt.Sprintf("Checking branch %q on %s...", branch, repoRef.Display))
	branches, err := git.ListRemoteBranches(ctx, repoRef.CloneURL)
	if err != nil {
		return SaveResult{}, err
	}
	branchExists := false
	for _, b := range branches {
		if b.Name == branch {
			branchExists = true
			break
		}
	}

	result := SaveResult{
		RepoDisplay:   repoRef.Display,
		Branch:        branch,
		CreatedBranch: !branchExists,
		SavedSkills:   savedIDs,
	}
	if repoRef.WebURL != "" {
		result.WebURL = repoRef.WebURL + "/tree/" + branch
	}

	if opts.DryRun {
		return result, nil
	}

	homeDir := opts.HomeDir
	if homeDir == "" {
		homeDir, err = state.HomeDir()
		if err != nil {
			return SaveResult{}, err
		}
	}
	if err := state.EnsureHomeLayout(homeDir); err != nil {
		return SaveResult{}, err
	}

	tmpDir, err := os.MkdirTemp(state.TmpDir(homeDir), "publish-*")
	if err != nil {
		return SaveResult{}, errs.Opf(homeDir, "check disk space and permissions", err, "could not create temporary directory")
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	if _, err := git.Run(ctx, tmpDir, nil, nil, "init", "--quiet"); err != nil {
		return SaveResult{}, err
	}
	if _, err := git.Run(ctx, tmpDir, nil, nil, "remote", "add", "origin", repoRef.CloneURL); err != nil {
		return SaveResult{}, err
	}

	if branchExists {
		progress("fetch", fmt.Sprintf("Fetching existing branch %q...", branch))
		if _, err := git.Run(ctx, tmpDir, nil, nil, "fetch", "--no-tags", "--depth=1", "origin", "refs/heads/"+branch); err != nil {
			return SaveResult{}, err
		}
		if _, err := git.Run(ctx, tmpDir, nil, nil, "checkout", "-B", branch, "FETCH_HEAD"); err != nil {
			return SaveResult{}, err
		}
		if mode == ModeReplace {
			if err := os.RemoveAll(filepath.Join(tmpDir, "skills")); err != nil {
				return SaveResult{}, err
			}
		}
	} else {
		progress("branch", fmt.Sprintf("Creating new branch %q...", branch))
		if _, err := git.Run(ctx, tmpDir, nil, nil, "checkout", "-b", branch); err != nil {
			return SaveResult{}, err
		}
	}

	progress("copy", fmt.Sprintf("Preparing %d skill(s)...", len(opts.Skills)))
	var skippedForbidden []string
	for _, sk := range opts.Skills {
		destSkillDir := filepath.Join(tmpDir, "skills", sk.ID)
		if err := os.RemoveAll(destSkillDir); err != nil {
			return SaveResult{}, err
		}
		skipped, err := copySkillFiles(sk, destSkillDir)
		if err != nil {
			return SaveResult{}, err
		}
		skippedForbidden = append(skippedForbidden, skipped...)
	}
	sort.Strings(skippedForbidden)
	result.SkippedForbidden = skippedForbidden

	if _, err := git.Run(ctx, tmpDir, nil, nil, "add", "-A"); err != nil {
		return SaveResult{}, err
	}

	statusOut, err := git.RunString(ctx, tmpDir, nil, "status", "--porcelain")
	if err != nil {
		return SaveResult{}, err
	}
	if statusOut == "" && branchExists {
		sha, _ := git.RunString(ctx, tmpDir, nil, "rev-parse", "HEAD")
		result.NoChanges = true
		result.CommitSHA = sha
		result.ShortSHA = shortSHA(sha)
		return result, nil
	}

	msg := strings.TrimSpace(opts.Message)
	if msg == "" {
		msg = DefaultCommitMessage(savedIDs)
	}

	progress("commit", "Creating commit...")
	commitArgs := []string{"-c", "commit.gpgsign=false"}
	userName, userEmail := git.HasUserIdentity(ctx, tmpDir)
	if userName == "" {
		commitArgs = append(commitArgs, "-c", "user.name=MOSR")
	}
	if userEmail == "" {
		commitArgs = append(commitArgs, "-c", "user.email=mosr@local")
	}
	commitArgs = append(commitArgs, "commit")
	if statusOut == "" {
		commitArgs = append(commitArgs, "--allow-empty")
	}
	commitArgs = append(commitArgs, "-F", "-")

	if _, err := git.Run(ctx, tmpDir, nil, []byte(msg+"\n"), commitArgs...); err != nil {
		return SaveResult{}, err
	}

	sha, err := git.RunString(ctx, tmpDir, nil, "rev-parse", "HEAD")
	if err != nil {
		return SaveResult{}, err
	}
	result.CommitSHA = sha
	result.ShortSHA = shortSHA(sha)

	progress("push", fmt.Sprintf("Publishing to %s (%s)...", repoRef.Display, branch))
	if _, err := git.Run(ctx, tmpDir, nil, nil, "push", "origin", "HEAD:refs/heads/"+branch); err != nil {
		return SaveResult{}, err
	}

	return result, nil
}

// DefaultCommitMessage formats a concise default commit message for saved skill IDs.
func DefaultCommitMessage(skillIDs []string) string {
	if len(skillIDs) == 0 {
		return "feat(skills): save skills"
	}
	if len(skillIDs) <= 3 {
		return fmt.Sprintf("feat(skills): save %s", strings.Join(skillIDs, ", "))
	}
	return fmt.Sprintf("feat(skills): save %d skills (%s, ...)", len(skillIDs), strings.Join(skillIDs[:2], ", "))
}

func copySkillFiles(sk skills.Skill, destDir string) ([]string, error) {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return nil, err
	}
	var skipped []string
	for _, f := range sk.Files {
		if f.Forbidden {
			skipped = append(skipped, sk.ID+"/"+f.RelPath)
			continue
		}
		src := filepath.Join(sk.RootDir, filepath.FromSlash(f.RelPath))
		dst := filepath.Join(destDir, filepath.FromSlash(f.RelPath))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		mode := os.FileMode(0o644)
		if f.Executable {
			mode = 0o755
		}
		if err := copyFile(src, dst, mode); err != nil {
			return nil, err
		}
	}
	return skipped, nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
