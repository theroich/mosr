package publisher

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mosr-cli/mosr/internal/git"
	"github.com/mosr-cli/mosr/internal/skills"
)

func TestSaveMergeReplaceIdempotencyAndForbiddenFiles(t *testing.T) {
	ctx := context.Background()
	home := filepath.Join(t.TempDir(), "mosr-home")
	bareRepo := filepath.Join(t.TempDir(), "remote.git")
	if _, err := git.Run(ctx, "", nil, nil, "init", "--bare", bareRepo); err != nil {
		t.Fatalf("git init --bare failed: %v", err)
	}

	workspaceDir := t.TempDir()
	alphaDir := filepath.Join(workspaceDir, ".agents", "skills", "alpha-skill")
	betaDir := filepath.Join(workspaceDir, ".agents", "skills", "beta-skill")
	mustMkdir(t, filepath.Join(alphaDir, "scripts"))
	mustMkdir(t, betaDir)

	mustWrite(t, filepath.Join(alphaDir, "SKILL.md"), "---\nname: alpha-skill\ndescription: Alpha\n---\nBody A\n", 0o644)
	mustWrite(t, filepath.Join(alphaDir, "scripts", "run.sh"), "#!/bin/sh\necho alpha\n", 0o755)
	mustWrite(t, filepath.Join(alphaDir, ".env"), "API_KEY=secret\n", 0o600)
	mustWrite(t, filepath.Join(betaDir, "SKILL.md"), "---\nname: beta-skill\ndescription: Beta\n---\nBody B\n", 0o644)

	scanRes, err := skills.Scan(ctx, workspaceDir)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if len(scanRes.Skills) != 2 {
		t.Fatalf("expected 2 skills, got %d", len(scanRes.Skills))
	}

	// 1. Dry-run should not create branch in bareRepo
	dryRes, err := Save(ctx, SaveOptions{
		HomeDir: home,
		RepoURL: bareRepo,
		Branch:  "skills-pack",
		Skills:  scanRes.Skills[:1],
		DryRun:  true,
	})
	if err != nil {
		t.Fatalf("DryRun Save failed: %v", err)
	}
	if !dryRes.CreatedBranch {
		t.Fatalf("expected CreatedBranch=true on dry-run")
	}
	branches, err := git.ListRemoteBranches(ctx, bareRepo)
	if err != nil || len(branches) != 0 {
		t.Fatalf("expected 0 branches after dry-run, got %v (err=%v)", branches, err)
	}

	// 2. Save alpha-skill to new branch skills-pack
	res1, err := Save(ctx, SaveOptions{
		HomeDir: home,
		RepoURL: bareRepo,
		Branch:  "skills-pack",
		Skills:  []skills.Skill{scanRes.Skills[0]},
	})
	if err != nil {
		t.Fatalf("Save 1 failed: %v", err)
	}
	if !res1.CreatedBranch || res1.CommitSHA == "" || res1.NoChanges {
		t.Fatalf("unexpected res1: %+v", res1)
	}
	if len(res1.SkippedForbidden) != 1 || res1.SkippedForbidden[0] != "alpha-skill/.env" {
		t.Fatalf("expected alpha-skill/.env skipped, got %v", res1.SkippedForbidden)
	}

	// Verify executable bit and absence of .env in remote tree
	treeOut, err := git.RunString(ctx, bareRepo, nil, "ls-tree", "-r", "refs/heads/skills-pack")
	if err != nil {
		t.Fatalf("ls-tree failed: %v", err)
	}
	if !strings.Contains(treeOut, "100755") || !strings.Contains(treeOut, "skills/alpha-skill/scripts/run.sh") {
		t.Fatalf("expected executable script in tree, got:\n%s", treeOut)
	}
	if strings.Contains(treeOut, ".env") {
		t.Fatalf(".env must never be committed:\n%s", treeOut)
	}

	// 3. Re-saving alpha-skill identically reports NoChanges=true
	resNoop, err := Save(ctx, SaveOptions{
		HomeDir: home,
		RepoURL: bareRepo,
		Branch:  "skills-pack",
		Skills:  []skills.Skill{scanRes.Skills[0]},
	})
	if err != nil {
		t.Fatalf("Noop Save failed: %v", err)
	}
	if !resNoop.NoChanges || resNoop.CommitSHA != res1.CommitSHA {
		t.Fatalf("expected NoChanges=true with same SHA, got %+v", resNoop)
	}

	// 4. Merge beta-skill into existing skills-pack -> both alpha & beta exist
	res2, err := Save(ctx, SaveOptions{
		HomeDir: home,
		RepoURL: bareRepo,
		Branch:  "skills-pack",
		Skills:  []skills.Skill{scanRes.Skills[1]},
		Mode:    ModeMerge,
	})
	if err != nil {
		t.Fatalf("Merge Save failed: %v", err)
	}
	if res2.CreatedBranch {
		t.Fatalf("expected CreatedBranch=false on existing branch")
	}
	treeMerge, err := git.RunString(ctx, bareRepo, nil, "ls-tree", "-r", "--name-only", "refs/heads/skills-pack")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(treeMerge, "skills/alpha-skill/SKILL.md") || !strings.Contains(treeMerge, "skills/beta-skill/SKILL.md") {
		t.Fatalf("expected both alpha and beta skills after merge, got:\n%s", treeMerge)
	}

	// 5. Replace mode with only beta-skill -> alpha-skill removed
	_, err = Save(ctx, SaveOptions{
		HomeDir: home,
		RepoURL: bareRepo,
		Branch:  "skills-pack",
		Skills:  []skills.Skill{scanRes.Skills[1]},
		Mode:    ModeReplace,
	})
	if err != nil {
		t.Fatalf("Replace Save failed: %v", err)
	}
	treeReplace, err := git.RunString(ctx, bareRepo, nil, "ls-tree", "-r", "--name-only", "refs/heads/skills-pack")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(treeReplace, "alpha-skill") || !strings.Contains(treeReplace, "skills/beta-skill/SKILL.md") {
		t.Fatalf("expected only beta-skill after replace, got:\n%s", treeReplace)
	}
}

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, p, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}
