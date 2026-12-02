package remote

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mosr-cli/mosr/internal/git"
	"github.com/mosr-cli/mosr/internal/publisher"
	"github.com/mosr-cli/mosr/internal/skills"
)

func TestFetchBranchSkillsAcrossMultipleBranches(t *testing.T) {
	ctx := context.Background()
	home := filepath.Join(t.TempDir(), "mosr-home")
	bareRepo := filepath.Join(t.TempDir(), "skills-repo.git")
	if _, err := git.Run(ctx, "", nil, nil, "init", "--bare", bareRepo); err != nil {
		t.Fatalf("git init --bare failed: %v", err)
	}

	ws := t.TempDir()
	alphaDir := filepath.Join(ws, "skills", "alpha-skill")
	betaDir := filepath.Join(ws, "skills", "beta-skill")
	mustMkdir(t, alphaDir)
	mustMkdir(t, betaDir)
	mustWrite(t, filepath.Join(alphaDir, "SKILL.md"), "---\nname: alpha-skill\ndescription: Alpha skill\n---\nBody alpha\n")
	mustWrite(t, filepath.Join(betaDir, "SKILL.md"), "---\nname: beta-skill\ndescription: Beta skill\n---\nBody beta\n")

	scanned, err := skills.Scan(ctx, ws)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if len(scanned.Skills) != 2 {
		t.Fatalf("expected 2 skills, got %d", len(scanned.Skills))
	}

	if _, err := publisher.Save(ctx, publisher.SaveOptions{
		HomeDir: home,
		RepoURL: bareRepo,
		Branch:  "main",
		Skills:  scanned.Skills,
		Message: "Add alpha and beta on main",
	}); err != nil {
		t.Fatalf("Save main failed: %v", err)
	}

	if _, err := publisher.Save(ctx, publisher.SaveOptions{
		HomeDir: home,
		RepoURL: bareRepo,
		Branch:  "feature/ui",
		Skills:  scanned.Skills[:1],
		Message: "Only alpha on feature/ui",
	}); err != nil {
		t.Fatalf("Save feature/ui failed: %v", err)
	}

	snapMain, err := FetchBranchSkills(ctx, home, bareRepo, "main")
	if err != nil {
		t.Fatalf("FetchBranchSkills main failed: %v", err)
	}
	if len(snapMain.Scan.Skills) != 2 || snapMain.CommitSubject != "Add alpha and beta on main" || snapMain.ShortSHA == "" {
		t.Fatalf("unexpected snapMain: %+v", snapMain)
	}

	snapFeature, err := FetchBranchSkills(ctx, home, bareRepo, "feature/ui")
	if err != nil {
		t.Fatalf("FetchBranchSkills feature/ui failed: %v", err)
	}
	if len(snapFeature.Scan.Skills) != 1 || snapFeature.Scan.Skills[0].ID != "alpha-skill" {
		t.Fatalf("unexpected snapFeature: %+v", snapFeature)
	}
}

func TestBuildInstallCommand(t *testing.T) {
	ghHTTPS, err := git.NormalizeRepoURL("https://github.com/theroich/mosr-repo.git")
	if err != nil {
		t.Fatal(err)
	}
	selected := []skills.Skill{
		{ID: "frontend-design", Name: "frontend-design"},
		{ID: "my-custom", Name: "My Custom Skill"},
	}

	cmd := BuildInstallCommand(ghHTTPS, "feature/ui", selected, InstallCmdOptions{
		Global: true,
		Copy:   true,
		Yes:    true,
		Agent:  "opencode",
	})
	want := "npx skills add theroich/mosr-repo#feature/ui --skill frontend-design --skill 'My Custom Skill' -g --copy -a opencode -y"
	if cmd != want {
		t.Fatalf("got:\n  %s\nwant:\n  %s", cmd, want)
	}

	ghSSH, err := git.NormalizeRepoURL("git@github.com:theroich/mosr-repo.git")
	if err != nil {
		t.Fatal(err)
	}
	sshCmd := BuildInstallCommand(ghSSH, "main", selected[:1], InstallCmdOptions{})
	wantSSH := "npx skills add git@github.com:theroich/mosr-repo.git#main --skill frontend-design"
	if sshCmd != wantSSH {
		t.Fatalf("got:\n  %s\nwant:\n  %s", sshCmd, wantSSH)
	}
}

func TestRunInstallCommandRequiresYesAndExecutesInWorkDir(t *testing.T) {
	ctx := context.Background()
	repoRef, err := git.NormalizeRepoURL("theroich/mosr-repo")
	if err != nil {
		t.Fatal(err)
	}
	selected := []skills.Skill{{ID: "find-skills", Name: "find-skills"}}
	workDir := t.TempDir()

	// Without -y, RunInstallCommand must refuse.
	if _, err := RunInstallCommand(ctx, workDir, repoRef, "main", selected, InstallCmdOptions{Yes: false}); err == nil {
		t.Fatalf("expected error when Yes=false")
	}

	// With mock npx script, verify CWD, leading -y, and arguments.
	mockNPX := filepath.Join(t.TempDir(), "mock-npx")
	script := "#!/bin/sh\npwd\necho \"ARGS:$*\"\n"
	if err := os.WriteFile(mockNPX, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	prev := npxBinary
	npxBinary = mockNPX
	t.Cleanup(func() { npxBinary = prev })

	res, err := RunInstallCommand(ctx, workDir, repoRef, "main", selected, InstallCmdOptions{Yes: true, Global: true})
	if err != nil {
		t.Fatalf("RunInstallCommand failed: %v", err)
	}
	resolvedWork, _ := filepath.EvalSymlinks(workDir)
	if !strings.Contains(res.Output, resolvedWork) {
		t.Fatalf("expected output to contain workDir %q, got:\n%s", resolvedWork, res.Output)
	}
	if !strings.Contains(res.Output, "ARGS:-y skills add theroich/mosr-repo#main --skill find-skills -g -y") {
		t.Fatalf("unexpected args in output:\n%s", res.Output)
	}
}

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, p, body string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
