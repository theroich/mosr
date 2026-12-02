package skills

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestScanMultiAgentDeduplicatesSymlinks(t *testing.T) {
	root := t.TempDir()

	// Canonical skill in .agents/skills/frontend-design
	skillDir := filepath.Join(root, ".agents", "skills", "frontend-design")
	mustMkdir(t, filepath.Join(skillDir, "scripts"))
	mustMkdir(t, filepath.Join(skillDir, "references"))
	mustWrite(t, filepath.Join(skillDir, "SKILL.md"), `---
name: frontend-design
description: Create distinctive frontend interfaces
license: MIT
metadata:
  author: anthropic
  version: "1.2.0"
---
# Frontend Design

Use bold typography and deliberate motion.
`, 0o644)
	mustWrite(t, filepath.Join(skillDir, "scripts", "check.sh"), "#!/bin/sh\necho ok\n", 0o755)
	mustWrite(t, filepath.Join(skillDir, "references", "guide.md"), "# Guide\n", 0o644)

	// Symlinked into .claude/skills and .opencode/skills (like `npx skills add`)
	mustMkdir(t, filepath.Join(root, ".claude", "skills"))
	mustMkdir(t, filepath.Join(root, ".opencode", "skills"))
	if err := os.Symlink("../../.agents/skills/frontend-design", filepath.Join(root, ".claude", "skills", "frontend-design")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../.agents/skills/frontend-design", filepath.Join(root, ".opencode", "skills", "frontend-design")); err != nil {
		t.Fatal(err)
	}

	// Second independent skill with missing description & forbidden .env file
	secDir := filepath.Join(root, "skills", "My_Helper")
	mustMkdir(t, secDir)
	mustWrite(t, filepath.Join(secDir, "SKILL.md"), "# Helper\nNo frontmatter here.\n", 0o644)
	mustWrite(t, filepath.Join(secDir, ".env"), "SECRET=123\n", 0o600)

	// Ignored node_modules skill + broken symlink
	nmDir := filepath.Join(root, "node_modules", "ignored-skill")
	mustMkdir(t, nmDir)
	mustWrite(t, filepath.Join(nmDir, "SKILL.md"), "---\nname: ignored\ndescription: nope\n---\n", 0o644)
	if err := os.Symlink("/nonexistent/path/broken", filepath.Join(root, ".agents", "skills", "broken-skill")); err != nil {
		t.Fatal(err)
	}

	res, err := Scan(context.Background(), root)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	if len(res.Skills) != 2 {
		t.Fatalf("expected 2 skills, got %d: %+v", len(res.Skills), res.Skills)
	}

	first := res.Skills[0]
	if first.ID != "frontend-design" {
		t.Fatalf("expected first skill frontend-design, got %q", first.ID)
	}
	if len(first.Locations) != 3 {
		t.Fatalf("expected 3 deduplicated locations, got %v", first.Locations)
	}
	if len(first.Sources) != 3 {
		t.Fatalf("expected 3 sources (agents, claude, opencode), got %v", first.Sources)
	}
	if !first.HasScripts || !first.HasReferences {
		t.Fatalf("expected HasScripts=true and HasReferences=true, got scripts=%v refs=%v", first.HasScripts, first.HasReferences)
	}
	if first.Author != "anthropic" || first.Version != "1.2.0" || first.License != "MIT" {
		t.Fatalf("unexpected metadata: author=%q version=%q license=%q", first.Author, first.Version, first.License)
	}
	if len(first.Files) != 3 {
		t.Fatalf("expected 3 files, got %d", len(first.Files))
	}

	second := res.Skills[1]
	if second.ID != "my-helper" {
		t.Fatalf("expected normalized ID my-helper, got %q", second.ID)
	}
	if len(second.Warnings) < 2 {
		t.Fatalf("expected warnings for My_Helper (ID normalization, missing frontmatter, .env), got %v", second.Warnings)
	}
	if len(res.Skipped) == 0 {
		t.Fatalf("expected broken symlink recorded in Skipped")
	}
}

func TestScanDirectSingleSkillFolderAndEmptyFolder(t *testing.T) {
	single := t.TempDir()
	mustWrite(t, filepath.Join(single, "SKILL.md"), "---\nname: solo-skill\ndescription: Solo\n---\nHello\n", 0o644)

	res, err := Scan(context.Background(), single)
	if err != nil {
		t.Fatalf("Scan single failed: %v", err)
	}
	if len(res.Skills) != 1 || res.Skills[0].ID != "solo-skill" {
		t.Fatalf("expected 1 solo-skill, got %+v", res.Skills)
	}

	empty := t.TempDir()
	emptyRes, err := Scan(context.Background(), empty)
	if err != nil {
		t.Fatalf("Scan empty failed: %v", err)
	}
	if len(emptyRes.Skills) != 0 {
		t.Fatalf("expected 0 skills in empty dir, got %d", len(emptyRes.Skills))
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
