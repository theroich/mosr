package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/theroich/mosr/internal/skills"
)

func (m Model) renderRepoModeBody() string {
	bh := m.repoBodyHeight()

	if strings.TrimSpace(m.cfg.RepoURL) == "" {
		boxW := clampInt(m.width-8, 38, 72)
		card := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorAmber).
			Padding(1, 3).
			Width(boxW).
			Render(
				m.styles.modalTitle.Render("✦ Configure your GitHub repository") + "\n\n" +
					lipgloss.NewStyle().Foreground(colorTextMuted).Render("To browse branches and generate npx skills commands, set your repository first.") + "\n\n" +
					m.styles.keyCap.Render("c") + m.styles.keyDesc.Render(" configure repo   ") +
					m.styles.keyCap.Render("tab") + m.styles.keyDesc.Render(" switch view"),
			)
		return lipgloss.Place(m.width, m.bodyHeight(), lipgloss.Center, lipgloss.Center, card)
	}

	if m.loadingRepoBranches {
		card := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorPrimary).
			Padding(1, 3).
			Render(fmt.Sprintf("%s  Fetching branches from %s...", m.spinner.View(), truncateWidth(m.repoDisplay(), clampInt(m.width-34, 16, 48))))
		return lipgloss.Place(m.width, m.bodyHeight(), lipgloss.Center, lipgloss.Center, card)
	}

	if m.repoBranchesErr != "" {
		boxW := clampInt(m.width-8, 38, 72)
		card := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorRose).
			Padding(1, 3).
			Width(boxW).
			Render(
				lipgloss.NewStyle().Bold(true).Foreground(colorRose).Render("✗ Could not list branches") + "\n\n" +
					lipgloss.NewStyle().Foreground(colorText).Render(m.repoBranchesErr) + "\n\n" +
					m.styles.keyCap.Render("r") + m.styles.keyDesc.Render(" retry   ") +
					m.styles.keyCap.Render("c") + m.styles.keyDesc.Render(" change repo   ") +
					m.styles.keyCap.Render("tab") + m.styles.keyDesc.Render(" switch view"),
			)
		return lipgloss.Place(m.width, m.bodyHeight(), lipgloss.Center, lipgloss.Center, card)
	}

	if len(m.repoBranches) == 0 {
		boxW := clampInt(m.width-8, 38, 72)
		card := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(1, 3).
			Width(boxW).
			Render(
				m.styles.modalTitle.Render("✦ Repository has no branches yet") + "\n\n" +
					lipgloss.NewStyle().Foreground(colorTextMuted).Render("Switch to Local mode with [tab] to select local skills and push them to your first branch.") + "\n\n" +
					m.styles.keyCap.Render("tab") + m.styles.keyDesc.Render(" switch view   ") +
					m.styles.keyCap.Render("r") + m.styles.keyDesc.Render(" refresh"),
			)
		return lipgloss.Place(m.width, m.bodyHeight(), lipgloss.Center, lipgloss.Center, card)
	}

	branchW, skillW, inspW := m.repoColWidths()
	var mainColumns string

	switch {
	case branchW > 0 && skillW > 0 && inspW > 0:
		pBranches := m.renderBranchesPanel(branchW, bh)
		pSkills := m.renderRemoteSkillsPanel(skillW, bh)
		pInsp := m.renderRemoteInspectorPanel(inspW, bh)
		mainColumns = lipgloss.JoinHorizontal(lipgloss.Top, pBranches, pSkills, pInsp)
	case branchW > 0 && skillW > 0:
		pBranches := m.renderBranchesPanel(branchW, bh)
		pSkills := m.renderRemoteSkillsPanel(skillW, bh)
		mainColumns = lipgloss.JoinHorizontal(lipgloss.Top, pBranches, pSkills)
	case skillW > 0 && inspW > 0:
		pSkills := m.renderRemoteSkillsPanel(skillW, bh)
		pInsp := m.renderRemoteInspectorPanel(inspW, bh)
		mainColumns = lipgloss.JoinHorizontal(lipgloss.Top, pSkills, pInsp)
	default:
		switch m.rFocus {
		case repoFocusBranches:
			mainColumns = m.renderBranchesPanel(m.width, bh)
		case repoFocusInspector:
			mainColumns = m.renderRemoteInspectorPanel(m.width, bh)
		default:
			mainColumns = m.renderRemoteSkillsPanel(m.width, bh)
		}
	}

	dock := m.renderNPXCommandDock()
	return lipgloss.JoinVertical(lipgloss.Left, mainColumns, dock)
}

func (m Model) renderBranchesPanel(panelW, panelH int) string {
	borderStyle := m.styles.panelUnfocused
	if m.rFocus == repoFocusBranches {
		borderStyle = m.styles.panelFocused
	}
	innerW := clampInt(panelW-4, 18, 80)
	innerH := clampInt(panelH-2, 4, 120)

	title := m.styles.panelTitle.Render(fmt.Sprintf("BRANCHES (%d)", len(m.repoBranches)))
	sub := lipgloss.NewStyle().Foreground(colorTextSubtle).Render("→ open • [D] delete branch")

	var rows []string
	vis := m.visibleRepoBranches()
	end := clampInt(m.repoBranchOffset+vis, 0, len(m.repoBranches))
	for i := m.repoBranchOffset; i < end; i++ {
		b := m.repoBranches[i]
		isCur := i == m.repoBranchCursor
		isActive := b.Name == m.activeBranch

		pointer := "  "
		if isCur {
			pointer = lipgloss.NewStyle().Foreground(colorPrimarySoft).Bold(true).Render("▸ ")
		}

		nameStyle := lipgloss.NewStyle().Foreground(colorText)
		if isCur || isActive {
			nameStyle = nameStyle.Bold(true).Foreground(colorPrimarySoft)
		}

		var badge string
		if snap, cached := m.branchCache[branchCacheKey(b.Name, b.SHA)]; cached {
			badge = lipgloss.NewStyle().Foreground(colorEmerald).Render(fmt.Sprintf("%d sk", len(snap.Scan.Skills)))
		} else {
			badge = lipgloss.NewStyle().Foreground(colorTextSubtle).Render(b.ShortSHA)
		}

		selCount := len(m.remoteSelected[b.Name])
		selTag := ""
		if selCount > 0 {
			selTag = lipgloss.NewStyle().Foreground(colorEmerald).Bold(true).Render(fmt.Sprintf(" ✓%d", selCount))
		}

		rightPart := selTag + " " + badge
		nameBudget := clampInt(innerW-lipgloss.Width(pointer)-lipgloss.Width(rightPart)-1, 6, innerW)
		line1Left := pointer + nameStyle.Render(truncateWidth("⎇ "+b.Name, nameBudget))
		gap := innerW - lipgloss.Width(line1Left) - lipgloss.Width(rightPart)
		if gap < 1 {
			gap = 1
		}
		line1 := line1Left + strings.Repeat(" ", gap) + rightPart

		var line2 string
		if snap, cached := m.branchCache[branchCacheKey(b.Name, b.SHA)]; cached && snap.CommitSubject != "" {
			line2 = "  " + lipgloss.NewStyle().Foreground(colorTextMuted).Render(truncateWidth(snap.CommitSubject, innerW-3))
		} else {
			line2 = "  " + lipgloss.NewStyle().Foreground(colorTextSubtle).Render(b.ShortSHA)
		}

		rowStyle := lipgloss.NewStyle().Width(innerW)
		if isCur {
			rowStyle = rowStyle.Background(colorRowActive)
		}
		rows = append(rows, rowStyle.Render(line1+"\n"+line2))
	}

	footer := ""
	if len(m.repoBranches) > vis {
		footer = lipgloss.NewStyle().Foreground(colorTextSubtle).Render(fmt.Sprintf("%d-%d of %d branches", m.repoBranchOffset+1, end, len(m.repoBranches)))
	}

	content := strings.Join([]string{title, sub, "", strings.Join(rows, "\n")}, "\n")
	curLines := strings.Count(content, "\n") + 1
	pad := innerH - curLines - 1
	if pad > 0 {
		content += strings.Repeat("\n", pad)
	}
	if footer != "" {
		content += "\n" + footer
	}

	return borderStyle.Width(panelW - 2).Height(panelH - 2).Render(content)
}

func (m Model) renderRemoteSkillsPanel(panelW, panelH int) string {
	borderStyle := m.styles.panelUnfocused
	if m.rFocus == repoFocusSkills || m.rFocus == repoFocusFilter {
		borderStyle = m.styles.panelFocused
	}
	innerW := clampInt(panelW-4, 20, 120)
	innerH := clampInt(panelH-2, 4, 120)

	snap, hasSnap := m.activeSnapshot()
	titleText := "BRANCH SKILLS"
	if m.activeBranch != "" {
		if hasSnap {
			titleText = fmt.Sprintf("%s (%d)", truncateWidth(m.activeBranch, 18), len(m.remoteFilteredIdx))
		} else {
			titleText = truncateWidth(m.activeBranch, 22)
		}
	}
	titleLeft := m.styles.panelTitle.Render(titleText)

	selCount := len(m.remoteSelected[m.activeBranch])
	var titleRight string
	if selCount > 0 {
		titleRight = lipgloss.NewStyle().Foreground(colorEmerald).Bold(true).Render(fmt.Sprintf("%d sel.", selCount))
	}
	gap := innerW - lipgloss.Width(titleLeft) - lipgloss.Width(titleRight)
	if gap < 1 {
		gap = 1
	}
	titleLine := titleLeft + strings.Repeat(" ", gap) + titleRight

	var filterLine string
	if m.rFocus == repoFocusFilter {
		filterLine = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorCyan).
			Width(innerW - 2).
			Render(m.remoteFilterInput.View())
	} else if q := strings.TrimSpace(m.remoteFilterInput.Value()); q != "" {
		filterLine = lipgloss.NewStyle().Foreground(colorCyan).Render("🔍 " + truncateWidth(q, innerW-6) + " (esc)")
	} else {
		hint := "[/] filter • [space] sel • [a] all • [u] none"
		if innerW < lipgloss.Width(hint) {
			hint = "[/] filter • [a] all • [u] none"
		}
		filterLine = lipgloss.NewStyle().Foreground(colorTextSubtle).Render(truncateWidth(hint, innerW))
	}

	var body string
	switch {
	case m.loadingBranchSkills:
		body = fmt.Sprintf("\n  %s Loading skills from %s...", m.spinner.View(), truncateWidth(m.activeBranch, innerW-24))
	case m.branchSkillsErr != "":
		body = "\n" + lipgloss.NewStyle().Foreground(colorRose).Width(innerW).Render("✗ "+m.branchSkillsErr)
	case !hasSnap || len(snap.Scan.Skills) == 0:
		body = "\n" + lipgloss.NewStyle().Foreground(colorTextMuted).Width(innerW).Render("This branch contains no SKILL.md files.")
	case len(m.remoteFilteredIdx) == 0:
		body = "\n" + lipgloss.NewStyle().Foreground(colorTextMuted).Italic(true).Render("No skills match the filter.")
	default:
		selMap := m.remoteSelected[m.activeBranch]
		vis := m.visibleRepoSkills()
		end := clampInt(m.remoteSkillOffset+vis, 0, len(m.remoteFilteredIdx))
		var blocks []string
		for rowIdx := m.remoteSkillOffset; rowIdx < end; rowIdx++ {
			sk := snap.Scan.Skills[m.remoteFilteredIdx[rowIdx]]
			isActive := rowIdx == m.remoteSkillCursor
			isSelected := selMap[sk.ID]
			blocks = append(blocks, renderSkillRow(sk, innerW, isActive, isSelected))
		}
		body = strings.Join(blocks, "\n")
	}

	content := strings.Join([]string{titleLine, filterLine, body}, "\n")
	curLines := strings.Count(content, "\n") + 1
	if pad := innerH - curLines; pad > 0 {
		content += strings.Repeat("\n", pad)
	}

	return borderStyle.Width(panelW - 2).Height(panelH - 2).Render(content)
}

func (m Model) renderRemoteInspectorPanel(panelW, panelH int) string {
	borderStyle := m.styles.panelUnfocused
	if m.rFocus == repoFocusInspector {
		borderStyle = m.styles.panelFocused
	}
	innerW := clampInt(panelW-4, 22, 120)
	innerH := clampInt(panelH-2, 4, 120)

	sk, ok := m.currentRemoteSkill()
	if !ok {
		msg := "Select a branch and a skill to inspect its details."
		if m.loadingBranchSkills {
			msg = fmt.Sprintf("%s Scanning branch %s...", m.spinner.View(), m.activeBranch)
		}
		return borderStyle.Width(panelW - 2).Height(panelH - 2).Render(
			lipgloss.NewStyle().Foreground(colorTextMuted).Render(truncateWidth(msg, innerW)),
		)
	}

	selMap := m.remoteSelected[m.activeBranch]
	selBadge := renderTagBadge("UNSELECTED", colorTextMuted, colorPillBg)
	if selMap[sk.ID] {
		selBadge = renderTagBadge("✓ TO INSTALL", colorEmerald, colorEmeraldBg)
	}

	titleStr := lipgloss.NewStyle().Bold(true).Foreground(colorText).Render("✦ " + truncateWidth(sk.ID, clampInt(innerW-lipgloss.Width(selBadge)-4, 8, innerW)))
	gap := innerW - lipgloss.Width(titleStr) - lipgloss.Width(selBadge)
	if gap < 1 {
		gap = 1
	}
	heroLine := titleStr + strings.Repeat(" ", gap) + selBadge

	var pills []string
	if m.activeBranch != "" {
		pills = append(pills, renderTagBadge("⎇ "+m.activeBranch, colorCyan, colorCyanBg))
	}
	pills = append(pills, m.styles.headerPill.Render(fmt.Sprintf("%d files · %s", len(sk.Files), skills.FormatBytes(sk.TotalSize))))
	if sk.HasScripts {
		pills = append(pills, renderTagBadge("scripts", colorAmber, colorAmberBg))
	}
	badgesLine := truncateWidth(strings.Join(pills, " "), innerW)

	tab1 := m.styles.tabInactive.Render(" 1 Overview & SKILL.md ")
	tab2 := m.styles.tabInactive.Render(" 2 Files ")
	if m.inspTab == tabOverview {
		tab1 = m.styles.tabActive.Render(" 1 Overview & SKILL.md ")
	} else {
		tab2 = m.styles.tabActive.Render(" 2 Files ")
	}
	scrollPct := fmt.Sprintf("%3.f%%", m.remoteViewport.ScrollPercent()*100)
	tabRight := lipgloss.NewStyle().Foreground(colorTextSubtle).Render(scrollPct)
	tabLeft := tab1 + " " + tab2
	tabGap := innerW - lipgloss.Width(tabLeft) - lipgloss.Width(tabRight)
	if tabGap < 1 {
		tabGap = 1
	}
	tabsLine := tabLeft + strings.Repeat(" ", tabGap) + tabRight
	divider := lipgloss.NewStyle().Foreground(colorBorder).Render(strings.Repeat("─", innerW))

	content := strings.Join([]string{
		heroLine,
		badgesLine,
		"",
		tabsLine,
		divider,
		m.remoteViewport.View(),
	}, "\n")

	curLines := strings.Count(content, "\n") + 1
	if pad := innerH - curLines; pad > 0 {
		content += strings.Repeat("\n", pad)
	}

	return borderStyle.Width(panelW - 2).Height(panelH - 2).Render(content)
}

func (m Model) renderNPXCommandDock() string {
	innerW := clampInt(m.width-4, 24, 160)
	cmdStr := m.currentInstallCommand()
	_, isPreview := m.selectedRemoteSkills()

	flagPill := func(key, label string, active bool) string {
		if active {
			return lipgloss.NewStyle().Bold(true).Foreground(colorEmerald).Background(colorEmeraldBg).Padding(0, 1).Render("✓ " + key + " " + label)
		}
		return lipgloss.NewStyle().Foreground(colorTextMuted).Background(colorPillBg).Padding(0, 1).Render(key + " " + label)
	}

	title := lipgloss.NewStyle().Bold(true).Foreground(colorCyan).Render("⚡ NPX SKILLS COMMAND")
	if cmdStr != "" && isPreview {
		title += " " + lipgloss.NewStyle().Foreground(colorTextSubtle).Render("(preview · space to select)")
	} else if cmdStr != "" {
		selN := len(m.remoteSelected[m.activeBranch])
		title += " " + lipgloss.NewStyle().Foreground(colorEmerald).Bold(true).Render(fmt.Sprintf("(%d selected)", selN))
	}

	controls := strings.Join([]string{
		flagPill("[g]", "-g", m.cmdOpts.Global),
		flagPill("[y]", "-y", m.cmdOpts.Yes),
		flagPill("[o]", "--copy", m.cmdOpts.Copy),
	}, " ")

	gap := innerW - lipgloss.Width(title) - lipgloss.Width(controls)
	if gap < 1 {
		gap = 1
	}
	topLine := truncateWidth(title+strings.Repeat(" ", gap)+controls, innerW)

	var cmdLine string
	if cmdStr == "" {
		cmdLine = lipgloss.NewStyle().Foreground(colorTextSubtle).Italic(true).Render("  Select a branch with skills to build the `npx skills add` command...")
	} else {
		cmdStyled := lipgloss.NewStyle().Bold(true).Foreground(colorEmerald).Render("$ " + cmdStr)
		var actionParts []string
		if m.cmdOpts.Yes {
			actionParts = append(actionParts,
				lipgloss.NewStyle().Bold(true).Foreground(colorEmerald).Background(colorEmeraldBg).Padding(0, 1).Render("e run"),
			)
		}
		actionParts = append(actionParts,
			m.styles.keyCap.Render("w")+" "+m.styles.keyDesc.Render("copy"),
			m.styles.keyCap.Render("p")+" "+m.styles.keyDesc.Render("expand"),
		)
		actions := strings.Join(actionParts, "  ")
		cmdBudget := clampInt(innerW-lipgloss.Width(actions)-2, 16, innerW)
		cmdShown := truncateWidth(cmdStyled, cmdBudget)
		cmdGap := innerW - lipgloss.Width(cmdShown) - lipgloss.Width(actions)
		if cmdGap < 1 {
			cmdGap = 1
		}
		cmdLine = truncateWidth(cmdShown+strings.Repeat(" ", cmdGap)+actions, innerW)
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorCyan).
		Padding(0, 1).
		Width(m.width - 2).
		Render(topLine + "\n" + cmdLine)
}
