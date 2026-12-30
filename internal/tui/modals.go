package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/theroich/mosr/internal/git"
	"github.com/theroich/mosr/internal/publisher"
	"github.com/theroich/mosr/internal/skills"
)

func (m Model) renderSaveModal() string {
	boxW := clampInt(m.width-6, 42, 76)
	innerW := boxW - 6

	selected := m.selectedSkills()
	modalHeaderTitle := "✦ SAVING SKILLS TO GITHUB"
	formTitle := "✦ SAVE SKILLS TO GITHUB"
	if m.saveFromMarketplace {
		selected, _ = m.selectedMarketplaceSkills()
		modalHeaderTitle = "✦ IMPORTING SKILLS TO MY REPO"
		formTitle = "✦ IMPORT SKILLS TO MY REPO"
	}
	var totalBytes int64
	var totalFiles int
	var pills []string
	for i, sk := range selected {
		totalBytes += sk.TotalSize
		totalFiles += len(sk.Files)
		if i < 6 {
			pills = append(pills, renderTagBadge(sk.ID, colorEmerald, colorEmeraldBg))
		}
	}
	if len(selected) > 6 {
		pills = append(pills, m.styles.headerPill.Render(fmt.Sprintf("+%d more", len(selected)-6)))
	}

	var body string
	switch m.saveStage {
	case saveStageRunning:
		body = strings.Join([]string{
			m.styles.modalTitle.Render(modalHeaderTitle),
			"",
			fmt.Sprintf("%s  %s", m.spinner.View(), lipgloss.NewStyle().Foreground(colorText).Render(m.saveProgressText)),
			"",
			m.styles.modalHelp.Render("Creating commit and pushing to target branch..."),
		}, "\n")

	case saveStageDone:
		res := m.saveResult
		statusTitle := "✓ Skills published successfully"
		if res.NoChanges {
			statusTitle = "✓ Branch is already up to date (no new changes)"
		} else if res.CreatedBranch {
			statusTitle = "✓ New branch created and pushed to GitHub"
		}
		lines := []string{
			lipgloss.NewStyle().Bold(true).Foreground(colorEmerald).Render(statusTitle),
			"",
			m.styles.modalLabel.Render("Repository:   ") + lipgloss.NewStyle().Foreground(colorCyan).Render(res.RepoDisplay),
			m.styles.modalLabel.Render("Branch:       ") + lipgloss.NewStyle().Foreground(colorPrimarySoft).Bold(true).Render(res.Branch),
			m.styles.modalLabel.Render("Commit SHA:   ") + lipgloss.NewStyle().Foreground(colorText).Render(res.ShortSHA),
			m.styles.modalLabel.Render("Skills:       ") + lipgloss.NewStyle().Foreground(colorText).Render(strings.Join(res.SavedSkills, ", ")),
		}
		if res.WebURL != "" {
			lines = append(lines, m.styles.modalLabel.Render("GitHub URL:   ")+lipgloss.NewStyle().Foreground(colorCyan).Render(truncateWidth(res.WebURL, innerW-14)))
		}
		if len(res.SkippedForbidden) > 0 {
			lines = append(lines, "", lipgloss.NewStyle().Foreground(colorAmber).Render("⚠ Sensitive files skipped: "+strings.Join(res.SkippedForbidden, ", ")))
		}
		lines = append(lines, "", m.styles.keyCap.Render("enter")+" "+m.styles.keyDesc.Render("back to list"))
		body = strings.Join(lines, "\n")
		card := m.styles.modalBox.Copy().BorderForeground(colorEmerald).Width(boxW).Render(body)
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)

	case saveStageError:
		lines := []string{
			lipgloss.NewStyle().Bold(true).Foreground(colorRose).Render("✗ Failed to save to GitHub"),
			"",
			lipgloss.NewStyle().Foreground(colorText).Width(innerW).Render(m.saveErr),
			"",
			m.styles.keyCap.Render("enter") + " " + m.styles.keyDesc.Render("edit and retry   ") +
				m.styles.keyCap.Render("esc") + " " + m.styles.keyDesc.Render("close"),
		}
		body = strings.Join(lines, "\n")
		card := m.styles.modalBox.Copy().BorderForeground(colorRose).Width(boxW).Render(body)
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)

	default:
		branchVal := strings.TrimSpace(m.branchInput.Value())
		var branchStatus string
		if m.loadingBranches {
			branchStatus = m.spinner.View() + " fetching remote branches..."
		} else if branchVal != "" {
			exists := false
			for _, rb := range m.remoteBranches {
				if rb.Name == branchVal {
					exists = true
					break
				}
			}
			if exists {
				branchStatus = lipgloss.NewStyle().Foreground(colorCyan).Bold(true).Render("↻ Existing branch (will update)")
			} else {
				branchStatus = lipgloss.NewStyle().Foreground(colorEmerald).Bold(true).Render("✨ New branch (will be created on push)")
			}
		}

		// Branch picker list (up to 4 rows)
		var pickerLines []string
		if m.branchesErr != "" {
			pickerLines = append(pickerLines, lipgloss.NewStyle().Foreground(colorAmber).Render("⚠ "+truncateWidth(m.branchesErr, innerW-4)))
		} else if !m.loadingBranches && len(m.remoteBranches) == 0 {
			pickerLines = append(pickerLines, m.styles.modalHelp.Render("Empty repository: branch will be created as the initial branch."))
		} else if len(m.remoteBranches) > 0 {
			limit := clampInt(len(m.remoteBranches), 0, 4)
			for i := 0; i < limit; i++ {
				rb := m.remoteBranches[i]
				prefix := "  "
				st := lipgloss.NewStyle().Foreground(colorTextMuted)
				if m.saveFocus == 1 && i == m.branchCursor {
					prefix = lipgloss.NewStyle().Foreground(colorPrimarySoft).Bold(true).Render("▸ ")
					st = lipgloss.NewStyle().Foreground(colorText).Bold(true)
				}
				pickerLines = append(pickerLines, prefix+st.Render(rb.Name)+" "+lipgloss.NewStyle().Foreground(colorTextSubtle).Render("("+rb.ShortSHA+")"))
			}
			if len(m.remoteBranches) > limit {
				pickerLines = append(pickerLines, m.styles.modalHelp.Render(fmt.Sprintf("  ...and %d more branch(es)", len(m.remoteBranches)-limit)))
			}
		}

		mergePill := m.styles.tabInactive.Render(" Add / update ")
		replacePill := m.styles.tabInactive.Render(" Replace skills/ ")
		if m.saveMode == publisher.ModeMerge {
			mergePill = m.styles.tabActive.Render(" ● Add / update ")
		} else {
			replacePill = m.styles.tabActive.Render(" ● Replace skills/ ")
		}

		focusLabel := func(idx int, label string) string {
			if m.saveFocus == idx {
				return lipgloss.NewStyle().Bold(true).Foreground(colorPrimarySoft).Render("▸ " + label)
			}
			return m.styles.modalLabel.Render("  " + label)
		}

		m.branchInput.Width = clampInt(innerW-6, 16, 62)
		m.msgInput.Width = clampInt(innerW-6, 16, 62)

		sections := []string{
			m.styles.modalTitle.Render(formTitle),
			lipgloss.NewStyle().Foreground(colorTextMuted).Render(
				fmt.Sprintf("Target: %s  •  %d skill(s) (%d files, %s)", m.repoDisplay(), len(selected), totalFiles, skills.FormatBytes(totalBytes)),
			),
			strings.Join(pills, " "),
			"",
			focusLabel(0, "Target branch:"),
			"  " + m.branchInput.View(),
			"  " + branchStatus,
			"",
			focusLabel(1, "Existing remote branches (↑/↓ select, enter apply):"),
			strings.Join(pickerLines, "\n"),
			"",
			focusLabel(2, "Save mode (←/→ toggle):"),
			"  " + mergePill + "  " + replacePill,
			"",
			focusLabel(3, "Commit message:"),
			"  " + m.msgInput.View(),
			"",
			m.styles.keyCap.Render("enter") + " " + m.styles.keyDesc.Render("publish   ") +
				m.styles.keyCap.Render("tab") + " " + m.styles.keyDesc.Render("field   ") +
				m.styles.keyCap.Render("ctrl+g") + " " + m.styles.keyDesc.Render("change repo   ") +
				m.styles.keyCap.Render("esc") + " " + m.styles.keyDesc.Render("cancel"),
		}
		body = strings.Join(sections, "\n")
	}

	card := m.styles.modalBox.Copy().Width(boxW).Render(body)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
}

func (m Model) renderConfigModal() string {
	boxW := clampInt(m.width-6, 42, 74)
	innerW := boxW - 6
	m.repoInput.Width = clampInt(innerW-6, 16, 60)
	m.defBranchInput.Width = clampInt(innerW-6, 16, 60)

	preview := ""
	if raw := strings.TrimSpace(m.repoInput.Value()); raw != "" {
		if norm, err := git.NormalizeRepoURL(raw); err == nil {
			preview = lipgloss.NewStyle().Foreground(colorCyan).Render("→ " + norm.CloneURL)
		} else {
			preview = lipgloss.NewStyle().Foreground(colorAmber).Render("⚠ " + err.Error())
		}
	}

	var testLine string
	if m.testingRepo {
		testLine = m.spinner.View() + " Testing repository access..."
	} else if m.testRepoMsg != "" {
		if m.testRepoOK {
			testLine = lipgloss.NewStyle().Foreground(colorEmerald).Render("✓ " + m.testRepoMsg)
		} else {
			testLine = lipgloss.NewStyle().Foreground(colorRose).Render("✗ " + truncateWidth(m.testRepoMsg, innerW-4))
		}
	}

	var errLine string
	if m.configErr != "" {
		errLine = lipgloss.NewStyle().Foreground(colorRose).Render("✗ " + truncateWidth(m.configErr, innerW-4))
	}

	focusLabel := func(idx int, label string) string {
		if m.configFocus == idx {
			return lipgloss.NewStyle().Bold(true).Foreground(colorPrimarySoft).Render("▸ " + label)
		}
		return m.styles.modalLabel.Render("  " + label)
	}

	lines := []string{
		m.styles.modalTitle.Render("✦ CONFIGURE GITHUB REPOSITORY"),
		m.styles.modalHelp.Render("Accepts owner/repo, HTTPS URL, SSH (git@github.com:...), or local path."),
		"",
		focusLabel(0, "GitHub repository:"),
		"  " + m.repoInput.View(),
	}
	if preview != "" {
		lines = append(lines, "  "+preview)
	}
	lines = append(lines,
		"",
		focusLabel(1, "Default branch (optional):"),
		"  "+m.defBranchInput.View(),
	)
	if testLine != "" {
		lines = append(lines, "", testLine)
	}
	if errLine != "" {
		lines = append(lines, "", errLine)
	}
	lines = append(lines,
		"",
		m.styles.keyCap.Render("enter")+" "+m.styles.keyDesc.Render("save   ")+
			m.styles.keyCap.Render("ctrl+t")+" "+m.styles.keyDesc.Render("test connection   ")+
			m.styles.keyCap.Render("tab")+" "+m.styles.keyDesc.Render("field   ")+
			m.styles.keyCap.Render("esc")+" "+m.styles.keyDesc.Render("close"),
	)

	card := m.styles.modalBox.Copy().Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
}

func (m Model) renderDirModal() string {
	boxW := clampInt(m.width-6, 42, 74)
	innerW := boxW - 6
	m.dirInput.Width = clampInt(innerW-6, 16, 60)

	lines := []string{
		m.styles.modalTitle.Render("✦ CHANGE DIRECTORY TO SCAN"),
		m.styles.modalHelp.Render("Enter any path (supports ~) or pick a detected location:"),
		"",
		m.styles.modalLabel.Render("  Path:"),
		"  " + m.dirInput.View(),
	}
	if len(m.dirPresets) > 0 {
		lines = append(lines, "", m.styles.modalLabel.Render("  Common directories:"))
		for i, p := range m.dirPresets {
			prefix := "  "
			st := lipgloss.NewStyle().Foreground(colorTextMuted)
			if m.dirFocus == 1 && i == m.dirCursor {
				prefix = lipgloss.NewStyle().Foreground(colorPrimarySoft).Bold(true).Render("▸ ")
				st = lipgloss.NewStyle().Foreground(colorText).Bold(true)
			}
			lines = append(lines, prefix+st.Render(p))
		}
	}
	if m.dirErr != "" {
		lines = append(lines, "", lipgloss.NewStyle().Foreground(colorRose).Render("✗ "+truncateWidth(m.dirErr, innerW-4)))
	}
	lines = append(lines,
		"",
		m.styles.keyCap.Render("enter")+" "+m.styles.keyDesc.Render("scan   ")+
			m.styles.keyCap.Render("tab")+" "+m.styles.keyDesc.Render("presets   ")+
			m.styles.keyCap.Render("esc")+" "+m.styles.keyDesc.Render("cancel"),
	)

	card := m.styles.modalBox.Copy().Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
}

func (m Model) renderHelpModal() string {
	boxW := clampInt(m.width-6, 46, 74)
	row := func(k, d string) string {
		return fmt.Sprintf("  %-18s %s", m.styles.keyCap.Render(k), lipgloss.NewStyle().Foreground(colorText).Render(d))
	}

	lines := []string{
		m.styles.modalTitle.Render("✦ KEYBOARD & MOUSE SHORTCUTS"),
		"",
		lipgloss.NewStyle().Bold(true).Foreground(colorCyan).Render("Navigation & selection"),
		row("tab / shift+tab", "Switch view (Local ↔ My Repo ↔ Marketplaces)"),
		row("← / → / h / l", "Switch panel (Branches/Market, Skills, Inspector)"),
		row("↑ / ↓ / j / k", "Move cursor or scroll inspector"),
		row("space / x", "Select or unselect skill"),
		row("a / u / i", "Select all / Deselect all (u, A) / Invert"),
		row("/", "Filter by name, description, tag, or source"),
		row("1 / 2", "Switch Inspector tab (Overview / Files)"),
		row("pgup / pgdn", "Scroll SKILL.md document"),
		"",
		lipgloss.NewStyle().Bold(true).Foreground(colorCyan).Render("Actions"),
		row("s / enter", "Save local skills or import from Marketplace to branch"),
		row("+", "Add Marketplace repository (in Market mode)"),
		row("D / del", "Delete skills or branch (Repo) / remove Marketplace"),
		row("w / p", "Copy / expand npx skills add command (Repo mode)"),
		row("g / y / o", "Toggle -g / -y / --copy flags for npx skills add"),
		row("e", "Run npx skills add in current directory (requires -y)"),
		row("c / d / r", "Configure repo / Change directory / Refresh"),
		row("? / q", "Help / Quit"),
		"",
		m.styles.keyCap.Render("esc") + " " + m.styles.keyDesc.Render("close help"),
	}

	card := m.styles.modalBox.Copy().Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
}

func (m Model) renderCmdModal() string {
	boxW := clampInt(m.width-6, 46, 82)
	innerW := boxW - 6

	chosen, isPreview := m.selectedRemoteSkills()
	cmdStr := m.currentInstallCommand()

	var pills []string
	for i, sk := range chosen {
		if i < 6 {
			pills = append(pills, renderTagBadge(sk.ID, colorEmerald, colorEmeraldBg))
		}
	}
	if len(chosen) > 6 {
		pills = append(pills, m.styles.headerPill.Render(fmt.Sprintf("+%d more", len(chosen)-6)))
	}

	flagPill := func(key, label string, active bool) string {
		if active {
			return lipgloss.NewStyle().Bold(true).Foreground(colorEmerald).Background(colorEmeraldBg).Padding(0, 1).Render("✓ " + key + " " + label)
		}
		return lipgloss.NewStyle().Foreground(colorTextMuted).Background(colorPillBg).Padding(0, 1).Render(key + " " + label)
	}

	wrappedCmd := ansi.Wordwrap(cmdStr, clampInt(innerW-4, 20, innerW), "")
	cmdBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorEmerald).
		Background(colorSurfaceCard).
		Foreground(colorEmerald).
		Bold(true).
		Padding(1, 2).
		Width(innerW).
		Render(wrappedCmd)

	dirLine := m.styles.modalLabel.Render("Directory: ") + lipgloss.NewStyle().Foreground(colorCyan).Render(shortPathDisplay(m.targetDir, clampInt(innerW-12, 16, innerW)))

	if m.cmdRunning {
		lines := []string{
			m.styles.modalTitle.Render("⚡ RUNNING NPX SKILLS"),
			dirLine,
			"",
			fmt.Sprintf("%s  %s", m.spinner.View(), lipgloss.NewStyle().Foreground(colorText).Render("Installing selected skills in current directory...")),
			"",
			cmdBox,
		}
		card := m.styles.modalBox.Copy().BorderForeground(colorCyan).Width(boxW).Render(strings.Join(lines, "\n"))
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
	}

	if m.cmdRunResult != nil {
		res := m.cmdRunResult
		lines := []string{
			lipgloss.NewStyle().Bold(true).Foreground(colorEmerald).Render("✓ Skills installed successfully"),
			m.styles.modalLabel.Render("Directory: ") + lipgloss.NewStyle().Foreground(colorCyan).Render(shortPathDisplay(res.WorkDir, clampInt(innerW-12, 16, innerW))),
			m.styles.modalLabel.Render("Duration:  ") + lipgloss.NewStyle().Foreground(colorTextMuted).Render(res.Duration.Round(10_000_000).String()),
			"",
			cmdBox,
		}
		if out := formatCommandOutputSnippet(res.Output, innerW-2, 8); out != "" {
			lines = append(lines,
				"",
				lipgloss.NewStyle().Foreground(colorTextMuted).Render(out),
			)
		}
		lines = append(lines,
			"",
			m.styles.keyCap.Render("enter / esc")+" "+m.styles.keyDesc.Render("close"),
		)
		card := m.styles.modalBox.Copy().BorderForeground(colorEmerald).Width(boxW).Render(strings.Join(lines, "\n"))
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
	}

	if m.cmdRunErr != "" {
		lines := []string{
			lipgloss.NewStyle().Bold(true).Foreground(colorRose).Render("✗ Failed to run npx skills"),
			dirLine,
			"",
			cmdBox,
			"",
			lipgloss.NewStyle().Foreground(colorRose).Width(innerW).Render(truncateWidth(m.cmdRunErr, innerW*3)),
			"",
			m.styles.keyCap.Render("e") + " " + m.styles.keyDesc.Render("retry   ") +
				m.styles.keyCap.Render("esc") + " " + m.styles.keyDesc.Render("close"),
		}
		card := m.styles.modalBox.Copy().BorderForeground(colorRose).Width(boxW).Render(strings.Join(lines, "\n"))
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
	}

	subtitle := fmt.Sprintf("Branch %s • %d skill(s) selected", m.activeBranch, len(chosen))
	if isPreview {
		subtitle = fmt.Sprintf("Branch %s • preview (press space to select multiple)", m.activeBranch)
	}

	runHint := m.styles.keyCap.Render("e") + " " + lipgloss.NewStyle().Foreground(colorTextSubtle).Render("run (enable -y)")
	if m.cmdOpts.Yes {
		runHint = m.styles.keyCap.Render("e") + " " + lipgloss.NewStyle().Foreground(colorEmerald).Bold(true).Render("run here")
	}

	lines := []string{
		m.styles.modalTitle.Render("⚡ NPX SKILLS INSTALL COMMAND"),
		lipgloss.NewStyle().Foreground(colorTextMuted).Render(subtitle),
		dirLine,
		strings.Join(pills, " "),
		"",
		cmdBox,
		"",
		strings.Join([]string{
			flagPill("[g]", "Global (-g)", m.cmdOpts.Global),
			flagPill("[y]", "Auto-confirm (-y)", m.cmdOpts.Yes),
			flagPill("[o]", "Copy files (--copy)", m.cmdOpts.Copy),
		}, " "),
		"",
		runHint + "   " +
			m.styles.keyCap.Render("enter / w") + " " + m.styles.keyDesc.Render("copy   ") +
			m.styles.keyCap.Render("esc") + " " + m.styles.keyDesc.Render("close"),
	}

	card := m.styles.modalBox.Copy().BorderForeground(colorCyan).Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
}

func formatCommandOutputSnippet(raw string, maxWidth, maxLines int) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	rawLines := strings.Split(trimmed, "\n")
	if len(rawLines) > maxLines {
		rawLines = rawLines[len(rawLines)-maxLines:]
	}
	out := make([]string, 0, len(rawLines))
	for _, l := range rawLines {
		out = append(out, truncateWidth(strings.TrimRight(l, "\r"), maxWidth))
	}
	return strings.Join(out, "\n")
}
