package publisher

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/theroich/mosr/internal/git"
	"github.com/theroich/mosr/internal/skills"
)

func TestImportFromMarketplaceAndDeleteOps(t *testing.T) {
	ctx := context.Background()
	home := filepath.Join(t.TempDir(), "mosr-home")

	marketRepo := filepath.Join(t.TempDir(), "marketplace.git")
	myRepo := filepath.Join(t.TempDir(), "my-repo.git")
	if _, err := git.Run(ctx, "", nil, nil, "init", "--bare", marketRepo); err != nil {
		t.Fatal(err)
	}
	if _, err := git.Run(ctx, "", nil, nil, "init", "--bare", myRepo); err != nil {
		t.Fatal(err)
	}

	// Populate marketplace.git on branch main with 2 skills (one with executable script)
	ws := t.TempDir()
	s1 := filepath.Join(ws, "skills", "skill-alpha")
	s2 := filepath.Join(ws, "skills", "skill-beta")
	mustMkdir(t, filepath.Join(s1, "scripts"))
	mustMkdir(t, s2)
	mustWrite(t, filepath.Join(s1, "SKILL.md"), "---\nname: skill-alpha\ndescription: Alpha from market\n---\nAlpha\n", 0o644)
	mustWrite(t, filepath.Join(s1, "scripts", "tool.sh"), "#!/bin/sh\necho ok\n", 0o755)
	mustWrite(t, filepath.Join(s2, "SKILL.md"), "---\nname: skill-beta\ndescription: Beta from market\n---\nBeta\n", 0o644)

	scanned, err := skills.Scan(ctx, ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Save(ctx, SaveOptions{
		HomeDir: home,
		RepoURL: marketRepo,
		Branch:  "main",
		Skills:  scanned.Skills,
	}); err != nil {
		t.Fatal(err)
	}

	// 1. Import only skill-alpha into a brand-new branch "imported-pack" of myRepo (auto-detecting marketplace branch!)
	imp1, err := ImportFromMarketplace(ctx, ImportOptions{
		HomeDir:       home,
		SourceRepoURL: marketRepo,
		SkillIDs:      []string{"skill-alpha"},
		DestRepoURL:   myRepo,
		DestBranch:    "imported-pack",
	})
	if err != nil {
		t.Fatalf("ImportFromMarketplace 1 failed: %v", err)
	}
	if !imp1.CreatedBranch || len(imp1.SavedSkills) != 1 || imp1.SavedSkills[0] != "skill-alpha" {
		t.Fatalf("unexpected imp1: %+v", imp1)
	}

	// 2. Import skill-beta into the existing "imported-pack" branch (merge)
	imp2, err := ImportFromMarketplace(ctx, ImportOptions{
		HomeDir:       home,
		SourceRepoURL: marketRepo,
		SkillIDs:      []string{"skill-beta"},
		DestRepoURL:   myRepo,
		DestBranch:    "imported-pack",
		Mode:          ModeMerge,
	})
	if err != nil {
		t.Fatalf("ImportFromMarketplace 2 failed: %v", err)
	}
	if imp2.CreatedBranch {
		t.Fatalf("expected CreatedBranch=false on merge import")
	}

	tree1, err := git.RunString(ctx, myRepo, nil, "ls-tree", "-r", "refs/heads/imported-pack")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tree1, "100755") || !strings.Contains(tree1, "skills/skill-alpha/scripts/tool.sh") || !strings.Contains(tree1, "skills/skill-beta/SKILL.md") {
		t.Fatalf("unexpected tree after imports:\n%s", tree1)
	}

	// 3. Delete skill-alpha from "imported-pack" -> only skill-beta remains
	delRes, err := DeleteSkills(ctx, DeleteSkillsOptions{
		HomeDir:  home,
		RepoURL:  myRepo,
		Branch:   "imported-pack",
		SkillIDs: []string{"skill-alpha"},
	})
	if err != nil {
		t.Fatalf("DeleteSkills failed: %v", err)
	}
	if len(delRes.DeletedSkills) != 1 || delRes.DeletedSkills[0] != "skill-alpha" || delRes.NoChanges {
		t.Fatalf("unexpected delRes: %+v", delRes)
	}
	treeAfterDel, err := git.RunString(ctx, myRepo, nil, "ls-tree", "-r", "--name-only", "refs/heads/imported-pack")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(treeAfterDel, "skill-alpha") || !strings.Contains(treeAfterDel, "skills/skill-beta/SKILL.md") {
		t.Fatalf("expected only skill-beta after delete, got:\n%s", treeAfterDel)
	}

	// 4. Create an extra branch "to-delete" and delete it completely
	if _, err := ImportFromMarketplace(ctx, ImportOptions{
		HomeDir:       home,
		SourceRepoURL: marketRepo,
		ImportAll:     true,
		DestRepoURL:   myRepo,
		DestBranch:    "to-delete",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := DeleteBranch(ctx, DeleteBranchOptions{
		HomeDir: home,
		RepoURL: myRepo,
		Branch:  "to-delete",
	}); err != nil {
		t.Fatalf("DeleteBranch failed: %v", err)
	}
	branches, err := git.ListRemoteBranches(ctx, myRepo)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range branches {
		if b.Name == "to-delete" {
			t.Fatalf("branch to-delete should have been deleted")
		}
	}
	if len(branches) != 1 || branches[0].Name != "imported-pack" {
		t.Fatalf("expected only imported-pack branch left, got %+v", branches)
	}
}
