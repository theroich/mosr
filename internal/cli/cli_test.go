package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/theroich/mosr/internal/errs"
	"github.com/theroich/mosr/internal/git"
	"github.com/theroich/mosr/internal/skills"
)

func TestCLIScanConfigAndSave(t *testing.T) {
	home := filepath.Join(t.TempDir(), "mosr-home")
	t.Setenv("MOSR_HOME", home)

	bareRepo := filepath.Join(t.TempDir(), "remote.git")
	if _, err := git.Run(context.Background(), "", nil, nil, "init", "--bare", bareRepo); err != nil {
		t.Fatalf("git init --bare failed: %v", err)
	}

	skillsDir := t.TempDir()
	s1 := filepath.Join(skillsDir, ".agents", "skills", "skill-one")
	s2 := filepath.Join(skillsDir, ".agents", "skills", "skill-two")
	if err := os.MkdirAll(s1, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s2, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s1, "SKILL.md"), []byte("---\nname: skill-one\ndescription: First skill\n---\nHello 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s2, "SKILL.md"), []byte("---\nname: skill-two\ndescription: Second skill\n---\nHello 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. scan (table)
	var out, errBuf bytes.Buffer
	code := Execute(context.Background(), []string{"scan", skillsDir}, &out, &errBuf)
	if code != errs.ExitOK {
		t.Fatalf("scan exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "skill-one") || !strings.Contains(out.String(), "skill-two") {
		t.Fatalf("expected skills in scan output:\n%s", out.String())
	}

	// 2. scan --json
	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"scan", "--json", skillsDir}, &out, &errBuf)
	if code != errs.ExitOK {
		t.Fatalf("scan --json exited %d: %s", code, errBuf.String())
	}
	var sr skills.ScanResult
	if err := json.Unmarshal(out.Bytes(), &sr); err != nil {
		t.Fatalf("invalid json from scan: %v", err)
	}
	if len(sr.Skills) != 2 {
		t.Fatalf("expected 2 skills in json, got %d", len(sr.Skills))
	}

	// 3. config set + show
	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"config", "set", bareRepo, "--branch", "skills-main"}, &out, &errBuf)
	if code != errs.ExitOK {
		t.Fatalf("config set exited %d: %s", code, errBuf.String())
	}
	out.Reset()
	code = Execute(context.Background(), []string{"config"}, &out, &errBuf)
	if code != errs.ExitOK || !strings.Contains(out.String(), "skills-main") {
		t.Fatalf("unexpected config output (code=%d): %s", code, out.String())
	}

	// 4. save --skills skill-one
	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"save", skillsDir, "--skills", "skill-one"}, &out, &errBuf)
	if code != errs.ExitOK {
		t.Fatalf("save exited %d: %s", code, errBuf.String())
	}
	tree, err := git.RunString(context.Background(), bareRepo, nil, "ls-tree", "-r", "--name-only", "refs/heads/skills-main")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tree, "skills/skill-one/SKILL.md") || strings.Contains(tree, "skill-two") {
		t.Fatalf("expected only skill-one in remote branch, got:\n%s", tree)
	}

	// 5. branches (list + branch inspection + json)
	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"branches"}, &out, &errBuf)
	if code != errs.ExitOK || !strings.Contains(out.String(), "skills-main") {
		t.Fatalf("branches list failed (code=%d): %s %s", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"branches", "--branch", "skills-main", "--skills", "skill-one", "--global", "--yes"}, &out, &errBuf)
	if code != errs.ExitOK || !strings.Contains(out.String(), "npx skills add") || !strings.Contains(out.String(), "--skill skill-one -g -y") {
		t.Fatalf("branches --branch failed (code=%d): %s %s", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"branches", "--branch", "skills-main", "--json"}, &out, &errBuf)
	if code != errs.ExitOK || !strings.Contains(out.String(), `"install_command"`) {
		t.Fatalf("branches --json failed (code=%d): %s %s", code, out.String(), errBuf.String())
	}

	// 6. marketplace add / list / import / branches remove-skills / branches delete / marketplace remove
	marketRepo := filepath.Join(t.TempDir(), "market.git")
	if _, err := git.Run(context.Background(), "", nil, nil, "init", "--bare", marketRepo); err != nil {
		t.Fatal(err)
	}
	mktSkills := t.TempDir()
	ms := filepath.Join(mktSkills, "skills", "mkt-skill")
	if err := os.MkdirAll(ms, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ms, "SKILL.md"), []byte("---\nname: mkt-skill\ndescription: Market skill\n---\nHello Market\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"save", mktSkills, "--repo", marketRepo, "--branch", "main", "--all"}, &out, &errBuf)
	if code != errs.ExitOK {
		t.Fatalf("seed marketRepo failed: %s", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"marketplace", "add", marketRepo, "--name", "demo-market"}, &out, &errBuf)
	if code != errs.ExitOK {
		t.Fatalf("marketplace add failed (code=%d): %s", code, errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"marketplace", "list"}, &out, &errBuf)
	if code != errs.ExitOK || !strings.Contains(out.String(), "demo-market") {
		t.Fatalf("marketplace list failed (code=%d): %s %s", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"marketplace", "import", "demo-market", "--branch", "imported-branch", "--all"}, &out, &errBuf)
	if code != errs.ExitOK || !strings.Contains(out.String(), "mkt-skill") {
		t.Fatalf("marketplace import failed (code=%d): %s %s", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"branches", "remove-skills", "--branch", "skills-main", "--skills", "skill-one"}, &out, &errBuf)
	if code != errs.ExitOK || !strings.Contains(out.String(), "skill-one") {
		t.Fatalf("branches remove-skills failed (code=%d): %s %s", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"branches", "delete", "imported-branch", "--yes"}, &out, &errBuf)
	if code != errs.ExitOK {
		t.Fatalf("branches delete failed (code=%d): %s %s", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"marketplace", "remove", "demo-market"}, &out, &errBuf)
	if code != errs.ExitOK {
		t.Fatalf("marketplace remove failed (code=%d): %s %s", code, out.String(), errBuf.String())
	}

	// 7. config clear
	out.Reset()
	code = Execute(context.Background(), []string{"config", "clear"}, &out, &errBuf)
	if code != errs.ExitOK {
		t.Fatalf("config clear exited %d", code)
	}
}

func TestFormatVersionAndCommands(t *testing.T) {
	if got := FormatVersion(BuildInfo{Version: "dev", Commit: "none", BuildDate: "unknown"}); got != "dev" {
		t.Fatalf("expected bare dev version, got %q", got)
	}
	if got := FormatVersion(BuildInfo{Version: "v0.1.0", Commit: "abc1234", BuildDate: "2026-12-02T22:00:00Z"}); got != "v0.1.0 (commit abc1234, built 2026-12-02T22:00:00Z)" {
		t.Fatalf("unexpected formatted version: %q", got)
	}

	origVersion, origCommit, origDate := Version, Commit, BuildDate
	t.Cleanup(func() {
		Version, Commit, BuildDate = origVersion, origCommit, origDate
	})
	Version, Commit, BuildDate = "v0.2.0", "deadbee", "2026-12-02T23:00:00Z"

	var out, errBuf bytes.Buffer
	code := Execute(context.Background(), []string{"--version"}, &out, &errBuf)
	if code != errs.ExitOK {
		t.Fatalf("--version exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "v0.2.0 (commit deadbee, built 2026-12-02T23:00:00Z)") {
		t.Fatalf("unexpected --version output: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"version"}, &out, &errBuf)
	if code != errs.ExitOK {
		t.Fatalf("version exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "mosr v0.2.0 (commit deadbee, built 2026-12-02T23:00:00Z)") {
		t.Fatalf("unexpected version output: %q", out.String())
	}

	out.Reset()
	errBuf.Reset()
	code = Execute(context.Background(), []string{"version", "--json"}, &out, &errBuf)
	if code != errs.ExitOK {
		t.Fatalf("version --json exited %d: %s", code, errBuf.String())
	}
	var bi BuildInfo
	if err := json.Unmarshal(out.Bytes(), &bi); err != nil {
		t.Fatalf("invalid json from version --json: %v\n%s", err, out.String())
	}
	if bi.Version != "v0.2.0" || bi.Commit != "deadbee" || bi.BuildDate != "2026-12-02T23:00:00Z" || bi.GoVersion == "" || bi.OS == "" || bi.Arch == "" {
		t.Fatalf("unexpected BuildInfo JSON: %+v", bi)
	}
}
