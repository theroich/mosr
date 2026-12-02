package publisher

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mosr-cli/mosr/internal/errs"
	"github.com/mosr-cli/mosr/internal/git"
	"github.com/mosr-cli/mosr/internal/skills"
	"github.com/mosr-cli/mosr/internal/state"
)

// ImportOptions configures importing skills from an external marketplace repository into a destination branch.
type ImportOptions struct {
	HomeDir       string
	SourceRepoURL string
	SourceBranch  string
	SkillIDs      []string
	ImportAll     bool
	DestRepoURL   string
	DestBranch    string
	Message       string
	Mode          SaveMode
	DryRun        bool
	OnProgress    func(stage, detail string)
}

// DeleteSkillsOptions configures deleting one or more skills from an existing branch.
type DeleteSkillsOptions struct {
	HomeDir  string
	RepoURL  string
	Branch   string
	SkillIDs []string
	Message  string
}

// DeleteSkillsResult summarizes the outcome of removing skills from a remote branch.
type DeleteSkillsResult struct {
	RepoDisplay   string   `json:"repo"`
	Branch        string   `json:"branch"`
	CommitSHA     string   `json:"commit_sha,omitempty"`
	ShortSHA      string   `json:"short_sha,omitempty"`
	DeletedSkills []string `json:"deleted_skills"`
	NoChanges     bool     `json:"no_changes,omitempty"`
}

// DeleteBranchOptions configures deleting a remote branch from the configured repository.
type DeleteBranchOptions struct {
	HomeDir string
	RepoURL string
	Branch  string
}

// DeleteBranchResult summarizes a remote branch deletion.
type DeleteBranchResult struct {
	RepoDisplay string `json:"repo"`
	Branch      string `json:"branch"`
}

// ImportFromMarketplace fetches skills from SourceRepoURL (using SourceBranch or its default branch),
// selects the requested skills, and saves them into DestBranch of DestRepoURL.
func ImportFromMarketplace(ctx context.Context, opts ImportOptions) (SaveResult, error) {
	if !opts.ImportAll && len(opts.SkillIDs) == 0 {
		return SaveResult{}, errs.Usagef("select at least one skill to import (or use --all)")
	}
	srcRef, err := git.NormalizeRepoURL(opts.SourceRepoURL)
	if err != nil {
		return SaveResult{}, err
	}
	destRef, err := git.NormalizeRepoURL(opts.DestRepoURL)
	if err != nil {
		return SaveResult{}, err
	}
	destBranch := strings.TrimSpace(opts.DestBranch)
	if err := git.CheckBranchName(ctx, destBranch); err != nil {
		return SaveResult{}, err
	}

	homeDir, err := resolveHomeDir(opts.HomeDir)
	if err != nil {
		return SaveResult{}, err
	}
	if err := state.EnsureHomeLayout(homeDir); err != nil {
		return SaveResult{}, err
	}

	progress := func(stage, detail string) {
		if opts.OnProgress != nil {
			opts.OnProgress(stage, detail)
		}
	}

	srcBranch := strings.TrimSpace(opts.SourceBranch)
	if srcBranch == "" {
		progress("source", fmt.Sprintf("Detecting default branch for %s...", srcRef.Display))
		srcBranch, err = git.DefaultBranch(ctx, srcRef.CloneURL)
		if err != nil {
			return SaveResult{}, err
		}
	} else {
		if err := git.CheckBranchName(ctx, srcBranch); err != nil {
			return SaveResult{}, err
		}
	}

	srcTmp, err := os.MkdirTemp(state.TmpDir(homeDir), "import-src-*")
	if err != nil {
		return SaveResult{}, errs.Opf(homeDir, "check permissions and disk space", err, "could not create temporary directory")
	}
	defer func() { _ = os.RemoveAll(srcTmp) }()

	progress("fetch-source", fmt.Sprintf("Fetching skills from %s#%s...", srcRef.Display, srcBranch))
	if _, err := git.Run(ctx, srcTmp, nil, nil, "init", "--quiet"); err != nil {
		return SaveResult{}, err
	}
	if _, err := git.Run(ctx, srcTmp, nil, nil, "remote", "add", "origin", srcRef.CloneURL); err != nil {
		return SaveResult{}, err
	}
	if _, err := git.Run(ctx, srcTmp, nil, nil, "fetch", "--no-tags", "--depth=1", "origin", "refs/heads/"+srcBranch); err != nil {
		return SaveResult{}, err
	}
	if _, err := git.Run(ctx, srcTmp, nil, nil, "checkout", "--quiet", "FETCH_HEAD"); err != nil {
		return SaveResult{}, err
	}

	scanRes, err := skills.Scan(ctx, srcTmp)
	if err != nil {
		return SaveResult{}, err
	}
	if len(scanRes.Skills) == 0 {
		return SaveResult{}, errs.Conflictf(srcRef.Display, "check the marketplace branch", "no skills found in %s#%s", srcRef.Display, srcBranch)
	}

	var chosen []skills.Skill
	if opts.ImportAll {
		chosen = scanRes.Skills
	} else {
		byID := make(map[string]skills.Skill, len(scanRes.Skills))
		for _, sk := range scanRes.Skills {
			byID[sk.ID] = sk
		}
		seen := make(map[string]bool)
		for _, rawID := range opts.SkillIDs {
			id := strings.TrimSpace(rawID)
			if id == "" || seen[id] {
				continue
			}
			sk, ok := byID[id]
			if !ok {
				return SaveResult{}, errs.Usagef("skill %q does not exist in %s#%s", id, srcRef.Display, srcBranch)
			}
			seen[id] = true
			chosen = append(chosen, sk)
		}
	}
	if len(chosen) == 0 {
		return SaveResult{}, errs.Usagef("no valid skill selected for import")
	}

	msg := strings.TrimSpace(opts.Message)
	if msg == "" {
		ids := make([]string, 0, len(chosen))
		for _, sk := range chosen {
			ids = append(ids, sk.ID)
		}
		sort.Strings(ids)
		if len(ids) <= 3 {
			msg = fmt.Sprintf("feat(skills): import %s from %s", strings.Join(ids, ", "), srcRef.Display)
		} else {
			msg = fmt.Sprintf("feat(skills): import %d skills from %s", len(ids), srcRef.Display)
		}
	}

	return Save(ctx, SaveOptions{
		HomeDir:    homeDir,
		RepoURL:    destRef.CloneURL,
		Branch:     destBranch,
		Skills:     chosen,
		Message:    msg,
		Mode:       opts.Mode,
		DryRun:     opts.DryRun,
		OnProgress: opts.OnProgress,
	})
}

// DeleteSkills removes one or more skills from Branch in RepoURL and pushes a new commit.
func DeleteSkills(ctx context.Context, opts DeleteSkillsOptions) (DeleteSkillsResult, error) {
	if len(opts.SkillIDs) == 0 {
		return DeleteSkillsResult{}, errs.Usagef("specify at least one skill to delete")
	}
	repoRef, err := git.NormalizeRepoURL(opts.RepoURL)
	if err != nil {
		return DeleteSkillsResult{}, err
	}
	branch := strings.TrimSpace(opts.Branch)
	if err := git.CheckBranchName(ctx, branch); err != nil {
		return DeleteSkillsResult{}, err
	}

	homeDir, err := resolveHomeDir(opts.HomeDir)
	if err != nil {
		return DeleteSkillsResult{}, err
	}
	if err := state.EnsureHomeLayout(homeDir); err != nil {
		return DeleteSkillsResult{}, err
	}

	tmpDir, err := os.MkdirTemp(state.TmpDir(homeDir), "delete-skills-*")
	if err != nil {
		return DeleteSkillsResult{}, errs.Opf(homeDir, "check permissions and disk space", err, "could not create temporary directory")
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	if _, err := git.Run(ctx, tmpDir, nil, nil, "init", "--quiet"); err != nil {
		return DeleteSkillsResult{}, err
	}
	if _, err := git.Run(ctx, tmpDir, nil, nil, "remote", "add", "origin", repoRef.CloneURL); err != nil {
		return DeleteSkillsResult{}, err
	}
	if _, err := git.Run(ctx, tmpDir, nil, nil, "fetch", "--no-tags", "--depth=1", "origin", "refs/heads/"+branch); err != nil {
		return DeleteSkillsResult{}, err
	}
	if _, err := git.Run(ctx, tmpDir, nil, nil, "checkout", "-B", branch, "FETCH_HEAD"); err != nil {
		return DeleteSkillsResult{}, err
	}

	scanRes, err := skills.Scan(ctx, tmpDir)
	if err != nil {
		return DeleteSkillsResult{}, err
	}
	byID := make(map[string]skills.Skill, len(scanRes.Skills))
	for _, sk := range scanRes.Skills {
		byID[sk.ID] = sk
	}

	var deletedIDs []string
	seen := make(map[string]bool)
	for _, rawID := range opts.SkillIDs {
		id := strings.TrimSpace(rawID)
		if id == "" || seen[id] {
			continue
		}
		sk, ok := byID[id]
		if !ok {
			return DeleteSkillsResult{}, errs.Usagef("skill %q was not found on branch %q", id, branch)
		}
		if sk.RelPath == "." || sk.RelPath == "" {
			return DeleteSkillsResult{}, errs.Conflictf(id, "delete the entire branch if the skill lives at the repository root", "skill %q is at the root of branch %q rather than a subfolder", id, branch)
		}
		targetAbs := filepath.Join(tmpDir, filepath.FromSlash(sk.RelPath))
		if err := os.RemoveAll(targetAbs); err != nil {
			return DeleteSkillsResult{}, err
		}
		seen[id] = true
		deletedIDs = append(deletedIDs, id)
	}
	sort.Strings(deletedIDs)

	if _, err := git.Run(ctx, tmpDir, nil, nil, "add", "-A"); err != nil {
		return DeleteSkillsResult{}, err
	}
	statusOut, err := git.RunString(ctx, tmpDir, nil, "status", "--porcelain")
	if err != nil {
		return DeleteSkillsResult{}, err
	}
	if statusOut == "" {
		sha, _ := git.RunString(ctx, tmpDir, nil, "rev-parse", "HEAD")
		return DeleteSkillsResult{
			RepoDisplay:   repoRef.Display,
			Branch:        branch,
			CommitSHA:     sha,
			ShortSHA:      shortSHA(sha),
			DeletedSkills: deletedIDs,
			NoChanges:     true,
		}, nil
	}

	msg := strings.TrimSpace(opts.Message)
	if msg == "" {
		if len(deletedIDs) <= 3 {
			msg = fmt.Sprintf("chore(skills): remove %s", strings.Join(deletedIDs, ", "))
		} else {
			msg = fmt.Sprintf("chore(skills): remove %d skills", len(deletedIDs))
		}
	}

	commitArgs := []string{"-c", "commit.gpgsign=false"}
	userName, userEmail := git.HasUserIdentity(ctx, tmpDir)
	if userName == "" {
		commitArgs = append(commitArgs, "-c", "user.name=MOSR")
	}
	if userEmail == "" {
		commitArgs = append(commitArgs, "-c", "user.email=mosr@local")
	}
	commitArgs = append(commitArgs, "commit", "-F", "-")
	if _, err := git.Run(ctx, tmpDir, nil, []byte(msg+"\n"), commitArgs...); err != nil {
		return DeleteSkillsResult{}, err
	}

	sha, err := git.RunString(ctx, tmpDir, nil, "rev-parse", "HEAD")
	if err != nil {
		return DeleteSkillsResult{}, err
	}

	if _, err := git.Run(ctx, tmpDir, nil, nil, "push", "origin", "HEAD:refs/heads/"+branch); err != nil {
		return DeleteSkillsResult{}, err
	}

	return DeleteSkillsResult{
		RepoDisplay:   repoRef.Display,
		Branch:        branch,
		CommitSHA:     sha,
		ShortSHA:      shortSHA(sha),
		DeletedSkills: deletedIDs,
	}, nil
}

// DeleteBranch deletes a remote branch from RepoURL.
func DeleteBranch(ctx context.Context, opts DeleteBranchOptions) (DeleteBranchResult, error) {
	repoRef, err := git.NormalizeRepoURL(opts.RepoURL)
	if err != nil {
		return DeleteBranchResult{}, err
	}
	branch := strings.TrimSpace(opts.Branch)
	if err := git.CheckBranchName(ctx, branch); err != nil {
		return DeleteBranchResult{}, err
	}

	branches, err := git.ListRemoteBranches(ctx, repoRef.CloneURL)
	if err != nil {
		return DeleteBranchResult{}, err
	}
	found := false
	for _, b := range branches {
		if b.Name == branch {
			found = true
			break
		}
	}
	if !found {
		return DeleteBranchResult{}, errs.Usagef("branch %q does not exist on %s", branch, repoRef.Display)
	}

	homeDir, err := resolveHomeDir(opts.HomeDir)
	if err != nil {
		return DeleteBranchResult{}, err
	}
	if err := state.EnsureHomeLayout(homeDir); err != nil {
		return DeleteBranchResult{}, err
	}

	tmpDir, err := os.MkdirTemp(state.TmpDir(homeDir), "delete-branch-*")
	if err != nil {
		return DeleteBranchResult{}, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	if _, err := git.Run(ctx, tmpDir, nil, nil, "init", "--quiet"); err != nil {
		return DeleteBranchResult{}, err
	}
	if _, err := git.Run(ctx, tmpDir, nil, nil, "remote", "add", "origin", repoRef.CloneURL); err != nil {
		return DeleteBranchResult{}, err
	}
	if _, err := git.Run(ctx, tmpDir, nil, nil, "push", "origin", "--delete", "refs/heads/"+branch); err != nil {
		return DeleteBranchResult{}, err
	}

	return DeleteBranchResult{
		RepoDisplay: repoRef.Display,
		Branch:      branch,
	}, nil
}

func resolveHomeDir(homeDir string) (string, error) {
	if strings.TrimSpace(homeDir) != "" {
		return homeDir, nil
	}
	return state.HomeDir()
}
