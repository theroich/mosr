package git

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/theroich/mosr/internal/errs"
	"github.com/theroich/mosr/internal/state"
)

var (
	githubShorthandRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	scpGitHubRe       = regexp.MustCompile(`^git@github\.com:([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+?)(?:\.git)?/?$`)
	genericSCPRe      = regexp.MustCompile(`^[^@\s]+@[^:\s]+:.+$`)
)

// RepoRef represents a normalized Git repository target.
type RepoRef struct {
	Input    string
	CloneURL string
	WebURL   string
	Display  string
}

// RemoteBranch represents one branch head on a remote repository.
type RemoteBranch struct {
	Name     string
	SHA      string
	ShortSHA string
}

// NormalizeRepoURL parses GitHub shorthands (owner/repo), HTTPS/SSH GitHub URLs,
// generic Git URLs, file:// URLs, and local filesystem paths into a canonical RepoRef.
func NormalizeRepoURL(raw string) (RepoRef, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return RepoRef{}, errs.Usagef("repository URL or path cannot be empty")
	}

	if m := scpGitHubRe.FindStringSubmatch(trimmed); len(m) == 2 {
		slug := strings.TrimSuffix(m[1], ".git")
		return RepoRef{
			Input:    trimmed,
			CloneURL: "git@github.com:" + slug + ".git",
			WebURL:   "https://github.com/" + slug,
			Display:  slug,
		}, nil
	}

	if githubShorthandRe.MatchString(trimmed) && !looksLikeLocalPath(trimmed) {
		slug := strings.TrimSuffix(trimmed, ".git")
		return RepoRef{
			Input:    trimmed,
			CloneURL: "https://github.com/" + slug + ".git",
			WebURL:   "https://github.com/" + slug,
			Display:  slug,
		}, nil
	}

	if strings.HasPrefix(trimmed, "https://") || strings.HasPrefix(trimmed, "http://") {
		u, err := url.Parse(trimmed)
		if err != nil || u.Host == "" {
			return RepoRef{}, errs.Usagef("invalid repository URL %q", raw)
		}
		cleanPath := strings.Trim(u.Path, "/")
		if strings.EqualFold(u.Hostname(), "github.com") {
			parts := strings.Split(cleanPath, "/")
			if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
				return RepoRef{}, errs.Usagef("incomplete GitHub URL %q (use https://github.com/owner/repo)", raw)
			}
			slug := parts[0] + "/" + strings.TrimSuffix(parts[1], ".git")
			return RepoRef{
				Input:    trimmed,
				CloneURL: "https://github.com/" + slug + ".git",
				WebURL:   "https://github.com/" + slug,
				Display:  slug,
			}, nil
		}
		if cleanPath == "" {
			return RepoRef{}, errs.Usagef("incomplete repository URL %q", raw)
		}
		return RepoRef{
			Input:    trimmed,
			CloneURL: trimmed,
			WebURL:   strings.TrimSuffix(trimmed, ".git"),
			Display:  u.Host + "/" + strings.TrimSuffix(cleanPath, ".git"),
		}, nil
	}

	if strings.HasPrefix(trimmed, "ssh://") || genericSCPRe.MatchString(trimmed) {
		return RepoRef{
			Input:    trimmed,
			CloneURL: trimmed,
			Display:  trimmed,
		}, nil
	}

	if strings.HasPrefix(trimmed, "file://") {
		p := strings.TrimPrefix(trimmed, "file://")
		return RepoRef{
			Input:    trimmed,
			CloneURL: trimmed,
			Display:  filepath.Base(strings.TrimSuffix(p, ".git")),
		}, nil
	}

	if looksLikeLocalPath(trimmed) {
		resolved, err := state.RealPath(trimmed)
		if err != nil {
			return RepoRef{}, errs.Usagef("invalid repository path %q: %v", raw, err)
		}
		return RepoRef{
			Input:    trimmed,
			CloneURL: resolved,
			Display:  filepath.Base(resolved),
		}, nil
	}

	return RepoRef{}, errs.Usagef("unrecognized repository format %q (use owner/repo, HTTPS URL, or SSH)", raw)
}

func looksLikeLocalPath(s string) bool {
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") || strings.HasPrefix(s, "~/") {
		return true
	}
	if _, err := os.Stat(s); err == nil {
		return true
	}
	return false
}

// CheckBranchName validates a Git branch name using `git check-ref-format --branch`.
func CheckBranchName(ctx context.Context, name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || strings.HasPrefix(trimmed, "-") {
		return errs.Usagef("invalid branch name %q", name)
	}
	if _, err := Run(ctx, "", nil, nil, "check-ref-format", "--branch", trimmed); err != nil {
		return errs.Usagef("invalid Git branch name %q", name)
	}
	return nil
}

// ListRemoteBranches queries remote heads via `git ls-remote --heads <cloneURL>`.
// An empty repository returns an empty slice with nil error.
func ListRemoteBranches(ctx context.Context, cloneURL string) ([]RemoteBranch, error) {
	res, err := Run(ctx, "", nil, nil, "ls-remote", "--heads", cloneURL)
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(string(res.Stdout))
	if raw == "" {
		return nil, nil
	}
	var branches []RemoteBranch
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sha := fields[0]
		ref := fields[1]
		if !strings.HasPrefix(ref, "refs/heads/") {
			continue
		}
		name := strings.TrimPrefix(ref, "refs/heads/")
		short := sha
		if len(short) > 7 {
			short = short[:7]
		}
		branches = append(branches, RemoteBranch{
			Name:     name,
			SHA:      sha,
			ShortSHA: short,
		})
	}
	sort.Slice(branches, func(i, j int) bool {
		pi := branchPriority(branches[i].Name)
		pj := branchPriority(branches[j].Name)
		if pi != pj {
			return pi < pj
		}
		return branches[i].Name < branches[j].Name
	})
	return branches, nil
}

func branchPriority(name string) int {
	switch name {
	case "main":
		return 0
	case "master":
		return 1
	default:
		return 2
	}
}

// HasUserIdentity checks whether git user.name and user.email are configured.
func HasUserIdentity(ctx context.Context, dir string) (string, string) {
	name, _ := RunString(ctx, dir, nil, "config", "user.name")
	email, _ := RunString(ctx, dir, nil, "config", "user.email")
	return strings.TrimSpace(name), strings.TrimSpace(email)
}

// DefaultBranch resolves the remote repository's default branch via HEAD symref or branch fallback.
func DefaultBranch(ctx context.Context, cloneURL string) (string, error) {
	branches, err := ListRemoteBranches(ctx, cloneURL)
	if err != nil {
		return "", err
	}
	if len(branches) == 0 {
		return "", errs.Conflictf(cloneURL, "create a branch first or specify --source-branch", "repository %s has no branches", cloneURL)
	}

	existing := make(map[string]bool, len(branches))
	for _, b := range branches {
		existing[b.Name] = true
	}

	if res, symErr := Run(ctx, "", nil, nil, "ls-remote", "--symref", cloneURL, "HEAD"); symErr == nil {
		for _, line := range strings.Split(string(res.Stdout), "\n") {
			if strings.HasPrefix(line, "ref: refs/heads/") {
				rest := strings.TrimPrefix(line, "ref: refs/heads/")
				fields := strings.Fields(rest)
				if len(fields) > 0 && existing[fields[0]] {
					return fields[0], nil
				}
			}
		}
	}

	return branches[0].Name, nil
}
