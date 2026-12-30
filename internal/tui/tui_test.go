package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/theroich/mosr/internal/git"
	"github.com/theroich/mosr/internal/remote"
	"github.com/theroich/mosr/internal/skills"
)

func TestTUIWorkflowAndResponsiveRendering(t *testing.T) {
	home := filepath.Join(t.TempDir(), "mosr-home")
	skillsRoot := t.TempDir()

	writeSampleSkill(t, filepath.Join(skillsRoot, ".agents", "skills", "frontend-design"), "frontend-design", "Create bold frontend UI")
	writeSampleSkill(t, filepath.Join(skillsRoot, ".agents", "skills", "find-skills"), "find-skills", "Discover and install skills")
	writeSampleSkill(t, filepath.Join(skillsRoot, ".claude", "skills", "code-review"), "code-review", "Review pull requests carefully")

	scanRes, err := skills.Scan(context.Background(), skillsRoot)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	m, err := NewModel(Options{
		HomeDir:    home,
		InitialDir: skillsRoot,
	})
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}

	// Simulate window size 120x36 and scan finished
	m = applyMsg(t, m, tea.WindowSizeMsg{Width: 120, Height: 36})
	m = applyMsg(t, m, scanFinishedMsg{dir: m.targetDir, res: scanRes})

	if len(m.filteredIdx) != 3 {
		t.Fatalf("expected 3 filtered skills, got %d", len(m.filteredIdx))
	}

	// Navigate down and toggle selection
	m = applyKey(t, m, " ")
	if len(m.selected) != 1 {
		t.Fatalf("expected 1 selected skill, got %d", len(m.selected))
	}
	m = applyKey(t, m, "j")
	m = applyKey(t, m, " ")
	if len(m.selected) != 2 {
		t.Fatalf("expected 2 selected skills, got %d", len(m.selected))
	}

	// Invert selection -> 1 selected (the 3rd skill)
	m = applyKey(t, m, "i")
	if len(m.selected) != 1 {
		t.Fatalf("expected 1 selected skill after invert, got %d", len(m.selected))
	}

	// Select all -> 3 selected, then toggle all -> 0 selected
	m = applyKey(t, m, "a")
	if len(m.selected) != 3 {
		t.Fatalf("expected 3 selected skills after 'a', got %d", len(m.selected))
	}
	m = applyKey(t, m, "a")
	if len(m.selected) != 0 {
		t.Fatalf("expected 0 selected skills after second 'a', got %d", len(m.selected))
	}

	// Select partial, then deselect all with 'u' and 'A'
	m = applyKey(t, m, " ")
	if len(m.selected) != 1 {
		t.Fatalf("expected 1 selected skill, got %d", len(m.selected))
	}
	m = applyKey(t, m, "u")
	if len(m.selected) != 0 {
		t.Fatalf("expected 0 selected skills after 'u', got %d", len(m.selected))
	}
	m = applyKey(t, m, "a")
	if len(m.selected) != 3 {
		t.Fatalf("expected 3 selected skills after 'a', got %d", len(m.selected))
	}
	m = applyKey(t, m, "A")
	if len(m.selected) != 0 {
		t.Fatalf("expected 0 selected skills after 'A', got %d", len(m.selected))
	}

	// Switch panels in Local mode with right/left
	m = applyKey(t, m, "right")
	if m.focus != focusInspector {
		t.Fatalf("expected focusInspector after 'right', got %v", m.focus)
	}
	m = applyKey(t, m, "left")
	if m.focus != focusList {
		t.Fatalf("expected focusList after 'left', got %v", m.focus)
	}

	// Filter by "frontend"
	m = applyKey(t, m, "/")
	for _, r := range "frontend" {
		m = applyKey(t, m, string(r))
	}
	m = applyKey(t, m, "enter")
	if len(m.filteredIdx) != 1 {
		t.Fatalf("expected 1 filtered skill for 'frontend', got %d", len(m.filteredIdx))
	}
	m = applyKey(t, m, "esc")
	if len(m.filteredIdx) != 3 {
		t.Fatalf("expected 3 skills after clearing filter, got %d", len(m.filteredIdx))
	}

	// Switch Inspector tabs (1 -> Overview, 2 -> Files)
	m = applyKey(t, m, "2")
	if m.inspTab != tabFiles {
		t.Fatalf("expected tabFiles")
	}
	viewFiles := ansi.Strip(m.View())
	if !strings.Contains(viewFiles, "SKILL.md") {
		t.Fatalf("expected Files tab to show SKILL.md")
	}
	m = applyKey(t, m, "1")
	if m.inspTab != tabOverview {
		t.Fatalf("expected tabOverview")
	}

	// Pressing 's' without configured repo opens Config modal with returnToSaveAfter=true
	m = applyKey(t, m, "s")
	if m.view != viewConfigModal || !m.returnToSaveAfter {
		t.Fatalf("expected viewConfigModal with returnToSaveAfter=true, got view=%v return=%v", m.view, m.returnToSaveAfter)
	}

	// Enter repo "theroich/mosr-repo" and press enter -> flows straight into Save modal!
	for _, r := range "theroich/mosr-repo" {
		m = applyKey(t, m, string(r))
	}
	m = applyKey(t, m, "enter")
	if m.view != viewSaveModal {
		t.Fatalf("expected transition to viewSaveModal after saving config, got view=%v", m.view)
	}
	if m.cfg.RepoURL != "https://github.com/theroich/mosr-repo.git" {
		t.Fatalf("unexpected normalized RepoURL: %q", m.cfg.RepoURL)
	}

	// Close Save modal, test Dir modal and Help modal
	m = applyKey(t, m, "esc")
	if m.view != viewMain {
		t.Fatalf("expected viewMain after esc")
	}
	m = applyKey(t, m, "d")
	if m.view != viewDirModal {
		t.Fatalf("expected viewDirModal")
	}
	m = applyKey(t, m, "esc")
	m = applyKey(t, m, "?")
	if m.view != viewHelpModal {
		t.Fatalf("expected viewHelpModal")
	}
	m = applyKey(t, m, "esc")

	// Render check across multiple terminal sizes without panics or line width overflow
	for _, sz := range []struct{ w, h int }{
		{120, 36},
		{80, 24},
		{60, 20},
		{30, 10},
	} {
		m = applyMsg(t, m, tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
		out := m.View()
		if strings.TrimSpace(out) == "" {
			t.Fatalf("empty View at %dx%d", sz.w, sz.h)
		}
		for i, line := range strings.Split(out, "\n") {
			if w := lipgloss.Width(line); w > sz.w+1 {
				t.Fatalf("line %d exceeds width %d at %dx%d (got %d): %q", i, sz.w, sz.w, sz.h, w, ansi.Strip(line))
			}
		}
	}
}

func TestTUIRepoBranchExplorerAndNPXCommand(t *testing.T) {
	home := filepath.Join(t.TempDir(), "mosr-home")
	repoRef, err := git.NormalizeRepoURL("https://github.com/theroich/mosr-repo.git")
	if err != nil {
		t.Fatal(err)
	}

	m, err := NewModel(Options{
		HomeDir:      home,
		InitialDir:   t.TempDir(),
		RepoOverride: "theroich/mosr-repo",
	})
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}
	m = applyMsg(t, m, tea.WindowSizeMsg{Width: 120, Height: 36})

	// Switch to Repo mode with 'tab' (Local -> Repo)
	m = applyKey(t, m, "tab")
	if m.mode != modeRepo {
		t.Fatalf("expected modeRepo after pressing 'tab', got %v", m.mode)
	}
	// Verify full mode cycle with tab and shift+tab
	m = applyKey(t, m, "tab")
	if m.mode != modeMarketplace {
		t.Fatalf("expected modeMarketplace after second 'tab', got %v", m.mode)
	}
	m = applyKey(t, m, "tab")
	if m.mode != modeLocal {
		t.Fatalf("expected modeLocal after third 'tab', got %v", m.mode)
	}
	m = applyKey(t, m, "shift+tab")
	if m.mode != modeMarketplace {
		t.Fatalf("expected modeMarketplace after 'shift+tab' from Local, got %v", m.mode)
	}
	m = applyKey(t, m, "shift+tab")
	if m.mode != modeRepo {
		t.Fatalf("expected modeRepo after 'shift+tab' from Market, got %v", m.mode)
	}

	branches := []git.RemoteBranch{
		{Name: "main", SHA: "1111111111111111111111111111111111111111", ShortSHA: "1111111"},
		{Name: "feature/ui", SHA: "2222222222222222222222222222222222222222", ShortSHA: "2222222"},
	}
	m = applyMsg(t, m, repoBranchesLoadedMsg{
		repoURL:  m.cfg.RepoURL,
		repoRef:  repoRef,
		branches: branches,
	})

	snapMain := remote.BranchSnapshot{
		Repo:          repoRef,
		Branch:        "main",
		CommitSHA:     branches[0].SHA,
		ShortSHA:      branches[0].ShortSHA,
		CommitSubject: "Add core skills",
		Scan: skills.ScanResult{
			RootDir: "theroich/mosr-repo#main",
			Skills: []skills.Skill{
				{ID: "find-skills", Name: "find-skills", Description: "Find skills", RelPath: "skills/find-skills", Locations: []string{"skills/find-skills"}, Sources: []string{"skills"}},
				{ID: "frontend-design", Name: "frontend-design", Description: "Frontend UI", RelPath: "skills/frontend-design", Locations: []string{"skills/frontend-design"}, Sources: []string{"skills"}},
			},
		},
	}
	m = applyMsg(t, m, branchSkillsLoadedMsg{
		repoURL:  m.cfg.RepoURL,
		branch:   "main",
		sha:      branches[0].SHA,
		snapshot: snapMain,
	})

	// Move into Skills panel with 'right', test select all / deselect all, then select both skills
	m = applyKey(t, m, "right")
	if m.rFocus != repoFocusSkills {
		t.Fatalf("expected repoFocusSkills, got %v", m.rFocus)
	}
	m = applyKey(t, m, "a")
	if len(m.remoteSelected["main"]) != 2 {
		t.Fatalf("expected 2 selected remote skills after 'a', got %d", len(m.remoteSelected["main"]))
	}
	m = applyKey(t, m, "u")
	if len(m.remoteSelected["main"]) != 0 {
		t.Fatalf("expected 0 selected remote skills after 'u', got %d", len(m.remoteSelected["main"]))
	}
	m = applyKey(t, m, " ")
	m = applyKey(t, m, "j")
	m = applyKey(t, m, " ")

	// Pressing 'e' without -y must warn and NOT start execution
	m = applyKey(t, m, "e")
	if m.cmdRunning || m.view != viewMain || !strings.Contains(m.toastMsg, "-y") {
		t.Fatalf("expected -y warning when pressing 'e' without -y, got running=%v view=%v toast=%q", m.cmdRunning, m.view, m.toastMsg)
	}

	// Toggle -g and -y ON; dock must show 'e run'
	m = applyKey(t, m, "g")
	m = applyKey(t, m, "y")
	dockView := ansi.Strip(m.View())
	if !strings.Contains(dockView, "e run") {
		t.Fatalf("expected 'e run' action in dock when -y is enabled:\n%s", dockView)
	}

	cmdStr := m.currentInstallCommand()
	wantCmd := "npx skills add theroich/mosr-repo#main --skill find-skills --skill frontend-design -g -y"
	if cmdStr != wantCmd {
		t.Fatalf("unexpected command:\n  got:  %s\n  want: %s", cmdStr, wantCmd)
	}

	// Pressing 'e' with -y ON opens viewCmdModal in running state, and completion shows success
	m = applyKey(t, m, "e")
	if m.view != viewCmdModal || !m.cmdRunning {
		t.Fatalf("expected viewCmdModal with cmdRunning=true, got view=%v running=%v", m.view, m.cmdRunning)
	}
	m = applyMsg(t, m, cmdRunCompletedMsg{
		res: remote.InstallRunResult{
			Command: cmdStr,
			WorkDir: m.targetDir,
			Output:  "Installed find-skills, frontend-design",
		},
	})
	if m.cmdRunning || m.cmdRunResult == nil {
		t.Fatalf("expected cmdRunResult after completion")
	}
	doneModalView := ansi.Strip(m.View())
	if !strings.Contains(doneModalView, "Skills installed successfully") {
		t.Fatalf("expected success modal view:\n%s", doneModalView)
	}
	m = applyKey(t, m, "esc")

	// Open full Command Modal with 'p', toggle '--copy' with 'o', verify view
	m = applyKey(t, m, "p")
	if m.view != viewCmdModal {
		t.Fatalf("expected viewCmdModal")
	}
	m = applyKey(t, m, "o")
	cmdModalView := ansi.Strip(m.View())
	if !strings.Contains(cmdModalView, "--copy") || !strings.Contains(cmdModalView, "theroich/mosr-repo#main") {
		t.Fatalf("command modal missing expected command text:\n%s", cmdModalView)
	}
	m = applyKey(t, m, "esc")

	// Test Delete Skills confirmation modal ('D' when focused on Skills)
	m = applyKey(t, m, "D")
	if m.view != viewConfirmDeleteModal || m.deleteTargetKind != deleteKindSkills {
		t.Fatalf("expected viewConfirmDeleteModal (deleteKindSkills), got view=%v kind=%v", m.view, m.deleteTargetKind)
	}
	delSkillsView := ansi.Strip(m.View())
	if !strings.Contains(delSkillsView, "DELETE SKILLS FROM BRANCH") {
		t.Fatalf("delete skills modal missing title:\n%s", delSkillsView)
	}
	m = applyKey(t, m, "esc")

	// Test Delete Branch confirmation modal ('D' when focused on Branches)
	m = applyKey(t, m, "left")
	m = applyKey(t, m, "D")
	if m.view != viewConfirmDeleteModal || m.deleteTargetKind != deleteKindBranch {
		t.Fatalf("expected viewConfirmDeleteModal (deleteKindBranch), got view=%v kind=%v", m.view, m.deleteTargetKind)
	}
	delBranchView := ansi.Strip(m.View())
	if !strings.Contains(delBranchView, "DELETE ENTIRE BRANCH") {
		t.Fatalf("delete branch modal missing title:\n%s", delBranchView)
	}
	m = applyKey(t, m, "esc")

	// Render across all breakpoints without overflow
	for _, sz := range []struct{ w, h int }{
		{120, 36},
		{100, 30},
		{80, 24},
		{60, 20},
		{30, 10},
	} {
		m = applyMsg(t, m, tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
		out := m.View()
		for i, line := range strings.Split(out, "\n") {
			if w := lipgloss.Width(line); w > sz.w+1 {
				t.Fatalf("repo mode line %d exceeds width %d at %dx%d (got %d): %q", i, sz.w, sz.w, sz.h, w, ansi.Strip(line))
			}
		}
	}
}

func TestTUIMarketplaceBrowseImportAndResponsive(t *testing.T) {
	home := filepath.Join(t.TempDir(), "mosr-home")
	marketRef, err := git.NormalizeRepoURL("https://github.com/vercel-labs/agent-skills.git")
	if err != nil {
		t.Fatal(err)
	}

	m, err := NewModel(Options{
		HomeDir:      home,
		InitialDir:   t.TempDir(),
		RepoOverride: "theroich/mosr-repo",
	})
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}
	m = applyMsg(t, m, tea.WindowSizeMsg{Width: 120, Height: 36})

	// Switch to Marketplaces mode (Local -> Repo -> Market via 'tab', or Local -> Market via 'shift+tab')
	m = applyKey(t, m, "shift+tab")
	if m.mode != modeMarketplace {
		t.Fatalf("expected modeMarketplace after 'shift+tab' from Local, got %v", m.mode)
	}

	// Open Add Marketplace modal ('+'), type "vercel-labs/agent-skills", submit
	m = applyKey(t, m, "+")
	if m.view != viewAddMarketplaceModal {
		t.Fatalf("expected viewAddMarketplaceModal")
	}
	for _, r := range "vercel-labs/agent-skills" {
		m = applyKey(t, m, string(r))
	}
	m = applyKey(t, m, "enter")
	if m.view != viewMain || len(m.cfg.Marketplaces) != 1 {
		t.Fatalf("expected marketplace added and back to viewMain, got view=%v count=%d", m.view, len(m.cfg.Marketplaces))
	}

	snap := remote.BranchSnapshot{
		Repo:      marketRef,
		Branch:    "main",
		CommitSHA: "abcdef1234567",
		ShortSHA:  "abcdef1",
		Scan: skills.ScanResult{
			RootDir: "vercel-labs/agent-skills#main",
			Skills: []skills.Skill{
				{ID: "react-best-practices", Name: "react-best-practices", Description: "React performance rules", RelPath: "skills/react-best-practices", Locations: []string{"skills/react-best-practices"}, Sources: []string{"skills"}},
				{ID: "web-design-guidelines", Name: "web-design-guidelines", Description: "UI accessibility checks", RelPath: "skills/web-design-guidelines", Locations: []string{"skills/web-design-guidelines"}, Sources: []string{"skills"}},
			},
		},
	}
	m = applyMsg(t, m, marketplaceLoadedMsg{
		repoURL:  m.cfg.Marketplaces[0].RepoURL,
		branch:   "main",
		snapshot: snap,
	})

	// Move to Skills panel, test select all / deselect all, select first skill, open Import modal ('s')
	m = applyKey(t, m, "right")
	m = applyKey(t, m, "a")
	if len(m.marketSelected[m.activeMarketRepoURL]) != 2 {
		t.Fatalf("expected 2 selected marketplace skills after 'a', got %d", len(m.marketSelected[m.activeMarketRepoURL]))
	}
	m = applyKey(t, m, "u")
	if len(m.marketSelected[m.activeMarketRepoURL]) != 0 {
		t.Fatalf("expected 0 selected marketplace skills after 'u', got %d", len(m.marketSelected[m.activeMarketRepoURL]))
	}
	m = applyKey(t, m, " ")
	m = applyKey(t, m, "s")
	if m.view != viewSaveModal || !m.saveFromMarketplace {
		t.Fatalf("expected viewSaveModal with saveFromMarketplace=true, got view=%v fromMarket=%v", m.view, m.saveFromMarketplace)
	}
	importView := ansi.Strip(m.View())
	if !strings.Contains(importView, "IMPORT SKILLS TO MY REPO") {
		t.Fatalf("import modal missing expected title:\n%s", importView)
	}
	m = applyKey(t, m, "esc")

	// Render Marketplace mode across all breakpoints without overflow
	for _, sz := range []struct{ w, h int }{
		{120, 36},
		{100, 30},
		{80, 24},
		{60, 20},
		{30, 10},
	} {
		m = applyMsg(t, m, tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
		out := m.View()
		for i, line := range strings.Split(out, "\n") {
			if w := lipgloss.Width(line); w > sz.w+1 {
				t.Fatalf("marketplace mode line %d exceeds width %d at %dx%d (got %d): %q", i, sz.w, sz.w, sz.h, w, ansi.Strip(line))
			}
		}
	}
}

func applyMsg(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	next, _ := m.Update(msg)
	res, ok := next.(Model)
	if !ok {
		t.Fatalf("unexpected model type %T", next)
	}
	return res
}

func applyKey(t *testing.T, m Model, k string) Model {
	t.Helper()
	var km tea.KeyMsg
	switch k {
	case "enter":
		km = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		km = tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		km = tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		km = tea.KeyMsg{Type: tea.KeyShiftTab}
	case "right":
		km = tea.KeyMsg{Type: tea.KeyRight}
	case "left":
		km = tea.KeyMsg{Type: tea.KeyLeft}
	case " ":
		km = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	default:
		km = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	return applyMsg(t, m, km)
}

func writeSampleSkill(t *testing.T, dir, name, desc string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: " + name + "\ndescription: " + desc + "\n---\n# " + name + "\n\nUse `mosr` to manage skills.\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scripts", "run.sh"), []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}
