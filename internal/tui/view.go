package tui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/theroich/mosr/internal/skills"
)

// View renders the entire TUI screen.
func (m Model) View() string {
	if m.width > 0 && m.height > 0 && (m.width < 48 || m.height < 14) {
		boxW := clampInt(m.width-2, 16, 42)
		innerW := clampInt(boxW-4, 12, 38)
		msg := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorPrimary).
			Width(boxW).
			Padding(0, 1).
			Align(lipgloss.Center).
			Render(
				m.styles.modalTitle.Render(truncateWidth("✦ MOSR", innerW)) + "\n" +
					lipgloss.NewStyle().Foreground(colorText).Render(truncateWidth("Resize terminal", innerW)) + "\n" +
					lipgloss.NewStyle().Foreground(colorTextMuted).Render(truncateWidth(fmt.Sprintf("%dx%d (min 48x14)", m.width, m.height), innerW)),
			)
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, msg)
	}

	if m.width <= 0 {
		m.width = 100
	}
	if m.height <= 0 {
		m.height = 30
	}

	switch m.view {
	case viewSaveModal:
		return m.renderSaveModal()
	case viewConfigModal:
		return m.renderConfigModal()
	case viewDirModal:
		return m.renderDirModal()
	case viewHelpModal:
		return m.renderHelpModal()
	case viewCmdModal:
		return m.renderCmdModal()
	case viewAddMarketplaceModal:
		return m.renderAddMarketplaceModal()
	case viewConfirmDeleteModal:
		return m.renderConfirmDeleteModal()
	}

	header := m.renderHeader()
	var body string
	switch m.mode {
	case modeRepo:
		body = m.renderRepoModeBody()
	case modeMarketplace:
		body = m.renderMarketplaceBody()
	default:
		body = m.renderBody()
	}
	footer := m.renderFooter()

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) renderHeader() string {
	brand := m.styles.brandBadge.Render("✦ MOSR")

	localTab := m.styles.tabInactive.Render("📁 Local")
	repoTab := m.styles.tabInactive.Render("⎇ Repo")
	marketTab := m.styles.tabInactive.Render("🏪 Market")
	switch m.mode {
	case modeLocal:
		localTab = m.styles.tabActive.Render("📁 Local")
	case modeRepo:
		repoTab = m.styles.tabActive.Render("⎇ Repo")
	case modeMarketplace:
		marketTab = m.styles.tabActive.Render("🏪 Market")
	}
	tabHint := lipgloss.NewStyle().Foreground(colorTextSubtle).Render(" [tab]")
	modeSwitch := localTab + repoTab + marketTab + tabHint

	var contextPill string
	var countPill string
	switch m.mode {
	case modeRepo:
		if m.activeBranch != "" {
			contextPill = m.styles.headerPill.Render("⎇ " + truncateWidth(m.activeBranch, 18))
		} else {
			contextPill = m.styles.headerPill.Render("⎇ no branch")
		}
		selCount := len(m.remoteSelected[m.activeBranch])
		totalCount := 0
		if snap, ok := m.activeSnapshot(); ok {
			totalCount = len(snap.Scan.Skills)
		}
		if selCount > 0 {
			countPill = m.styles.countPill.Render(fmt.Sprintf("✓ %d/%d", selCount, totalCount))
		} else {
			countPill = m.styles.countPillZero.Render(fmt.Sprintf("○ 0/%d", totalCount))
		}
	case modeMarketplace:
		if snap, ok := m.activeMarketplaceSnapshot(); ok {
			contextPill = m.styles.headerPill.Render("🏪 " + truncateWidth(snap.Repo.Display, 20))
			selCount := len(m.marketSelected[m.activeMarketRepoURL])
			totalCount := len(snap.Scan.Skills)
			if selCount > 0 {
				countPill = m.styles.countPill.Render(fmt.Sprintf("✓ %d/%d", selCount, totalCount))
			} else {
				countPill = m.styles.countPillZero.Render(fmt.Sprintf("○ 0/%d", totalCount))
			}
		} else {
			contextPill = m.styles.headerPill.Render(fmt.Sprintf("🏪 %d repo(s)", len(m.cfg.Marketplaces)))
			countPill = m.styles.countPillZero.Render("○ 0/0")
		}
	default:
		dirBudget := clampInt((m.width-78)/2, 10, 26)
		dirText := shortPathDisplay(m.targetDir, dirBudget)
		contextPill = m.styles.headerPill.Render("📂 " + dirText)
		selCount := len(m.selected)
		totalCount := len(m.scanResult.Skills)
		if selCount > 0 {
			countPill = m.styles.countPill.Render(fmt.Sprintf("✓ %d/%d", selCount, totalCount))
		} else {
			countPill = m.styles.countPillZero.Render(fmt.Sprintf("○ 0/%d", totalCount))
		}
	}

	var repoPill string
	if repo := m.repoDisplay(); repo != "" {
		repoPill = m.styles.repoPillOK.Render("🔗 " + truncateWidth(repo, 20))
	} else {
		repoPill = m.styles.repoPillWarn.Render("⚠ no repo (c)")
	}

	left := lipgloss.JoinHorizontal(lipgloss.Center, brand, " ", modeSwitch, " ", contextPill)
	right := lipgloss.JoinHorizontal(lipgloss.Center, repoPill, " ", countPill)

	space := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if space < 1 {
		row := lipgloss.JoinHorizontal(lipgloss.Center, brand, " ", modeSwitch, " ", countPill)
		row = truncateWidth(row, m.width)
		return lipgloss.NewStyle().
			Width(m.width).
			Border(lipgloss.NormalBorder(), false, false, true, false).
			BorderForeground(colorBorder).
			Render(row)
	}

	topLine := left + strings.Repeat(" ", space) + right
	return lipgloss.NewStyle().
		Width(m.width).
		Border(lipgloss.NormalBorder(), false, false, true, false).
		BorderForeground(colorBorder).
		Render(topLine)
}

func (m Model) renderBody() string {
	bh := m.bodyHeight()
	if m.scanning {
		card := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorPrimary).
			Padding(1, 3).
			Render(fmt.Sprintf("%s  Scanning skills in %s...", m.spinner.View(), shortPathDisplay(m.targetDir, clampInt(m.width-20, 20, 60))))
		return lipgloss.Place(m.width, bh, lipgloss.Center, lipgloss.Center, card)
	}

	if m.scanErr != "" {
		errBox := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorRose).
			Padding(1, 3).
			Width(clampInt(m.width-8, 36, 72)).
			Render(
				lipgloss.NewStyle().Bold(true).Foreground(colorRose).Render("✗ Could not scan directory") + "\n\n" +
					lipgloss.NewStyle().Foreground(colorText).Render(m.scanErr) + "\n\n" +
					m.styles.modalHelp.Render("Press [d] to choose another directory or [r] to retry."),
			)
		return lipgloss.Place(m.width, bh, lipgloss.Center, lipgloss.Center, errBox)
	}

	if len(m.scanResult.Skills) == 0 {
		return m.renderEmptyState(bh)
	}

	if m.isWide() {
		leftPane := m.renderListPanel(m.listPanelWidth(), bh)
		rightPane := m.renderInspectorPanel(m.inspectorPanelWidth(), bh)
		return lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane)
	}

	// Narrow single-pane mode with quick toggle header
	if m.focus == focusInspector {
		return m.renderInspectorPanel(m.width, bh)
	}
	return m.renderListPanel(m.width, bh)
}

func (m Model) renderEmptyState(bh int) string {
	boxW := clampInt(m.width-8, 40, 74)
	content := strings.Join([]string{
		m.styles.modalTitle.Render("✦ No skills found in this directory"),
		"",
		lipgloss.NewStyle().Foreground(colorText).Render("Scanned path: ") +
			lipgloss.NewStyle().Foreground(colorCyan).Render(shortPathDisplay(m.targetDir, boxW-22)),
		"",
		lipgloss.NewStyle().Foreground(colorTextMuted).Render("MOSR looks for folders containing a SKILL.md file (e.g. .agents/skills/, .opencode/skills/, .claude/skills/, or skills/)."),
		"",
		m.styles.keyCap.Render("d") + m.styles.keyDesc.Render(" change folder   ") +
			m.styles.keyCap.Render("r") + m.styles.keyDesc.Render(" rescan   ") +
			m.styles.keyCap.Render("c") + m.styles.keyDesc.Render(" configure repo"),
	}, "\n")

	card := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBorder).
		Padding(1, 3).
		Width(boxW).
		Render(content)
	return lipgloss.Place(m.width, bh, lipgloss.Center, lipgloss.Center, card)
}

func (m Model) renderListPanel(panelW, panelH int) string {
	borderStyle := m.styles.panelUnfocused
	if m.focus == focusList || m.focus == focusFilter {
		borderStyle = m.styles.panelFocused
	}

	// Account for border (2) + horizontal padding (2)
	innerW := clampInt(panelW-4, 20, 120)
	innerH := clampInt(panelH-2, 6, 120)

	titleLeft := m.styles.panelTitle.Render(fmt.Sprintf("SKILLS (%d)", len(m.filteredIdx)))
	if len(m.filteredIdx) != len(m.scanResult.Skills) {
		titleLeft = m.styles.panelTitle.Render(fmt.Sprintf("SKILLS (%d/%d)", len(m.filteredIdx), len(m.scanResult.Skills)))
	}
	var titleRight string
	if !m.isWide() {
		titleRight = m.styles.panelSubtle.Render("[→: Inspector]")
	} else if len(m.selected) > 0 {
		titleRight = lipgloss.NewStyle().Foreground(colorEmerald).Bold(true).Render(fmt.Sprintf("%d sel.", len(m.selected)))
	}
	gap := innerW - lipgloss.Width(titleLeft) - lipgloss.Width(titleRight)
	if gap < 1 {
		gap = 1
	}
	titleLine := titleLeft + strings.Repeat(" ", gap) + titleRight

	// Filter bar
	var filterBox string
	if m.focus == focusFilter {
		filterBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorCyan).
			Width(innerW - 2).
			Render(m.filterInput.View())
	} else if q := strings.TrimSpace(m.filterInput.Value()); q != "" {
		filterBox = lipgloss.NewStyle().
			Foreground(colorCyan).
			Render("🔍 Filter: " + truncateWidth(q, innerW-16) + "  (esc clears)")
	} else {
		hint := "[/] filter • [space] select • [a] all • [u] none"
		if innerW < lipgloss.Width(hint) {
			hint = "[/] filter • [a] all • [u] none"
		}
		filterBox = lipgloss.NewStyle().
			Foreground(colorTextSubtle).
			Render(truncateWidth(hint, innerW))
	}

	var itemBlocks []string
	if len(m.filteredIdx) == 0 {
		itemBlocks = append(itemBlocks, "", lipgloss.NewStyle().Foreground(colorTextMuted).Italic(true).Render("  No skills match the filter."))
	} else {
		vis := m.visibleListItems()
		end := clampInt(m.listOffset+vis, 0, len(m.filteredIdx))
		for rowIdx := m.listOffset; rowIdx < end; rowIdx++ {
			sk := m.scanResult.Skills[m.filteredIdx[rowIdx]]
			isActive := rowIdx == m.cursor
			isSelected := m.selected[sk.ID]
			itemBlocks = append(itemBlocks, renderSkillRow(sk, innerW, isActive, isSelected))
		}
	}

	var scrollFooter string
	if len(m.filteredIdx) > 0 {
		vis := m.visibleListItems()
		if len(m.filteredIdx) > vis {
			scrollFooter = lipgloss.NewStyle().Foreground(colorTextSubtle).Render(
				fmt.Sprintf("Showing %d-%d of %d", m.listOffset+1, clampInt(m.listOffset+vis, 1, len(m.filteredIdx)), len(m.filteredIdx)),
			)
		} else {
			scrollFooter = lipgloss.NewStyle().Foreground(colorTextSubtle).Render(
				fmt.Sprintf("↑/↓ navigate • %d selected", len(m.selected)),
			)
		}
	}

	bodyParts := []string{titleLine, filterBox, strings.Join(itemBlocks, "\n")}
	content := strings.Join(bodyParts, "\n")

	// Pad to keep footer anchored at bottom of panel
	curLines := strings.Count(content, "\n") + 1
	padLines := innerH - curLines - 1
	if padLines > 0 {
		content += strings.Repeat("\n", padLines)
	}
	if scrollFooter != "" {
		content += "\n" + scrollFooter
	}

	return borderStyle.
		Width(panelW - 2).
		Height(panelH - 2).
		Render(content)
}

func renderSkillRow(sk skills.Skill, width int, isActive, isSelected bool) string {
	check := "○"
	checkStyle := lipgloss.NewStyle().Foreground(colorTextSubtle)
	if isSelected {
		check = "◉"
		checkStyle = lipgloss.NewStyle().Foreground(colorEmerald).Bold(true)
	}

	pointer := "  "
	if isActive {
		pointer = lipgloss.NewStyle().Foreground(colorPrimarySoft).Bold(true).Render("▸ ")
	}

	warnIcon := ""
	if len(sk.Warnings) > 0 {
		warnIcon = lipgloss.NewStyle().Foreground(colorAmber).Render(" ⚠")
	}
	metaRight := lipgloss.NewStyle().Foreground(colorTextMuted).Render(
		fmt.Sprintf("%d f · %s", len(sk.Files), skills.FormatBytes(sk.TotalSize)),
	)

	leftPrefix := pointer + checkStyle.Render(check) + " "
	rightWidth := lipgloss.Width(metaRight) + lipgloss.Width(warnIcon) + 1
	nameMaxW := clampInt(width-lipgloss.Width(leftPrefix)-rightWidth, 8, width)

	nameStyle := lipgloss.NewStyle().Bold(true).Foreground(colorText)
	if isActive {
		nameStyle = nameStyle.Foreground(colorPrimarySoft)
	}
	if isSelected && !isActive {
		nameStyle = nameStyle.Foreground(colorEmerald)
	}
	titleText := nameStyle.Render(truncateWidth(sk.ID, nameMaxW))

	line1Left := leftPrefix + titleText + warnIcon
	gap := width - lipgloss.Width(line1Left) - lipgloss.Width(metaRight) - 1
	if gap < 1 {
		gap = 1
	}
	line1 := line1Left + strings.Repeat(" ", gap) + metaRight

	// Line 2: source tag(s) + muted description
	srcText := strings.Join(sk.Sources, ",")
	srcBadge := lipgloss.NewStyle().Foreground(colorCyan).Render("[" + truncateWidth(srcText, 16) + "]")
	desc := strings.TrimSpace(sk.Description)
	if desc == "" {
		desc = "No description"
	}
	descBudget := clampInt(width-5-lipgloss.Width(srcBadge)-2, 8, width)
	line2 := "    " + srcBadge + " " + lipgloss.NewStyle().Foreground(colorTextMuted).Render(truncateWidth(desc, descBudget))

	rowStyle := lipgloss.NewStyle().Width(width)
	if isActive {
		rowStyle = rowStyle.Background(colorRowActive)
	} else if isSelected {
		rowStyle = rowStyle.Background(colorRowSelected)
	}

	return rowStyle.Render(line1 + "\n" + line2) + "\n"
}

func (m Model) renderInspectorPanel(panelW, panelH int) string {
	borderStyle := m.styles.panelUnfocused
	if m.focus == focusInspector {
		borderStyle = m.styles.panelFocused
	}
	innerW := clampInt(panelW-4, 24, 140)
	innerH := clampInt(panelH-2, 6, 120)

	sk, ok := m.currentSkill()
	if !ok {
		return borderStyle.Width(panelW - 2).Height(panelH - 2).Render(
			lipgloss.NewStyle().Foreground(colorTextMuted).Render("Select a skill to inspect its details."),
		)
	}

	// Hero Header
	selBadge := renderTagBadge("UNSELECTED", colorTextMuted, colorPillBg)
	if m.selected[sk.ID] {
		selBadge = renderTagBadge("✓ SELECTED", colorEmerald, colorEmeraldBg)
	}
	titleStr := lipgloss.NewStyle().Bold(true).Foreground(colorText).Render("✦ " + truncateWidth(sk.ID, clampInt(innerW-lipgloss.Width(selBadge)-4, 10, innerW)))
	gap := innerW - lipgloss.Width(titleStr) - lipgloss.Width(selBadge)
	if gap < 1 {
		gap = 1
	}
	heroLine := titleStr + strings.Repeat(" ", gap) + selBadge

	var badgePills []string
	for _, src := range sk.Sources {
		badgePills = append(badgePills, renderSourceBadge(src))
	}
	badgePills = append(badgePills, m.styles.headerPill.Render(fmt.Sprintf("%d files · %s", len(sk.Files), skills.FormatBytes(sk.TotalSize))))
	if sk.HasScripts {
		badgePills = append(badgePills, renderTagBadge("scripts", colorAmber, colorAmberBg))
	}
	if sk.HasReferences {
		badgePills = append(badgePills, renderTagBadge("refs", colorCyan, colorCyanBg))
	}
	if len(sk.Warnings) > 0 {
		badgePills = append(badgePills, renderTagBadge(fmt.Sprintf("⚠ %d warning(s)", len(sk.Warnings)), colorAmber, colorAmberBg))
	}
	badgesLine := truncateWidth(strings.Join(badgePills, " "), innerW)

	// Tabs bar
	tab1 := m.styles.tabInactive.Render(" 1 Overview & SKILL.md ")
	tab2 := m.styles.tabInactive.Render(" 2 Files ")
	if m.inspTab == tabOverview {
		tab1 = m.styles.tabActive.Render(" 1 Overview & SKILL.md ")
	} else {
		tab2 = m.styles.tabActive.Render(" 2 Files ")
	}
	scrollPct := fmt.Sprintf("%3.f%%", m.viewport.ScrollPercent()*100)
	tabRight := lipgloss.NewStyle().Foreground(colorTextSubtle).Render(scrollPct)
	if !m.isWide() {
		tabRight = lipgloss.NewStyle().Foreground(colorTextSubtle).Render("[←: List] " + scrollPct)
	}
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
		m.viewport.View(),
	}, "\n")

	curLines := strings.Count(content, "\n") + 1
	if pad := innerH - curLines; pad > 0 {
		content += strings.Repeat("\n", pad)
	}

	return borderStyle.
		Width(panelW - 2).
		Height(panelH - 2).
		Render(content)
}

func renderOverviewTab(sk skills.Skill, width int) string {
	var sections []string

	labelStyle := lipgloss.NewStyle().Bold(true).Foreground(colorTextMuted)
	valStyle := lipgloss.NewStyle().Foreground(colorText)

	if strings.TrimSpace(sk.Description) != "" {
		sections = append(sections,
			lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorBorder).
				Background(colorSurfaceCard).
				Padding(0, 1).
				Width(clampInt(width-2, 20, width)).
				Render(valStyle.Render(sk.Description)),
		)
	}

	var metaRows []string
	metaRows = append(metaRows, labelStyle.Render("Path:       ")+valStyle.Render(strings.Join(sk.Locations, "  •  ")))
	if sk.Author != "" {
		metaRows = append(metaRows, labelStyle.Render("Author:     ")+valStyle.Render(sk.Author))
	}
	if sk.Version != "" {
		metaRows = append(metaRows, labelStyle.Render("Version:    ")+valStyle.Render(sk.Version))
	}
	if sk.License != "" {
		metaRows = append(metaRows, labelStyle.Render("License:    ")+valStyle.Render(sk.License))
	}
	if sk.Compatibility != "" {
		metaRows = append(metaRows, labelStyle.Render("Compat.:    ")+valStyle.Render(sk.Compatibility))
	}
	if len(sk.Tags) > 0 {
		metaRows = append(metaRows, labelStyle.Render("Tags:       ")+lipgloss.NewStyle().Foreground(colorCyan).Render(strings.Join(sk.Tags, ", ")))
	}
	if len(sk.ExtraMeta) > 0 {
		keys := make([]string, 0, len(sk.ExtraMeta))
		for k := range sk.ExtraMeta {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var extras []string
		for _, k := range keys {
			extras = append(extras, fmt.Sprintf("%s=%s", k, sk.ExtraMeta[k]))
		}
		metaRows = append(metaRows, labelStyle.Render("Metadata:   ")+valStyle.Render(strings.Join(extras, " · ")))
	}
	metaRows = append(metaRows, labelStyle.Render("SHA Hash:   ")+lipgloss.NewStyle().Foreground(colorTextSubtle).Render(sk.ContentHash))

	sections = append(sections, strings.Join(metaRows, "\n"))

	if len(sk.Warnings) > 0 {
		var warnLines []string
		warnTitle := lipgloss.NewStyle().Bold(true).Foreground(colorAmber).Render("⚠ Warnings:")
		warnLines = append(warnLines, warnTitle)
		for _, w := range sk.Warnings {
			warnLines = append(warnLines, lipgloss.NewStyle().Foreground(colorAmber).Render("  • "+w))
		}
		sections = append(sections, strings.Join(warnLines, "\n"))
	}

	sections = append(sections,
		lipgloss.NewStyle().Bold(true).Foreground(colorPrimarySoft).Render("── SKILL.md Content ──"),
		renderMarkdown(sk.Body, width-2),
	)

	return strings.Join(sections, "\n\n")
}

func renderFilesTab(sk skills.Skill, width int) string {
	var lines []string
	lines = append(lines,
		lipgloss.NewStyle().Bold(true).Foreground(colorPrimarySoft).Render(
			fmt.Sprintf("%s files (%d total · %s)", sk.ID, len(sk.Files), skills.FormatBytes(sk.TotalSize)),
		),
		"",
	)

	for _, f := range sk.Files {
		icon := "📄"
		nameStyle := lipgloss.NewStyle().Foreground(colorText)
		note := ""
		if f.RelPath == "SKILL.md" {
			icon = "📘"
			nameStyle = lipgloss.NewStyle().Bold(true).Foreground(colorPrimarySoft)
		} else if f.Forbidden {
			icon = "🚫"
			nameStyle = lipgloss.NewStyle().Foreground(colorRose)
			note = lipgloss.NewStyle().Foreground(colorRose).Render(" [skipped on save]")
		} else if f.Executable {
			icon = "⚙ "
			nameStyle = lipgloss.NewStyle().Foreground(colorAmber)
			note = lipgloss.NewStyle().Foreground(colorAmber).Render(" [+x]")
		} else if strings.HasPrefix(f.RelPath, "references/") || strings.HasPrefix(f.RelPath, "docs/") {
			icon = "📚"
			nameStyle = lipgloss.NewStyle().Foreground(colorCyan)
		}

		sizeStr := lipgloss.NewStyle().Foreground(colorTextMuted).Render(skills.FormatBytes(f.Size))
		left := fmt.Sprintf(" %s %s%s", icon, nameStyle.Render(truncateWidth(f.RelPath, clampInt(width-18, 12, width))), note)
		gap := width - lipgloss.Width(left) - lipgloss.Width(sizeStr) - 2
		if gap < 1 {
			gap = 1
		}
		lines = append(lines, left+strings.Repeat(" ", gap)+sizeStr)
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderFooter() string {
	var hints []string
	addHint := func(k, d string) {
		hints = append(hints, m.styles.keyCap.Render(k)+" "+m.styles.keyDesc.Render(d))
	}

	if (m.mode == modeLocal && m.focus == focusFilter) || (m.mode == modeRepo && m.rFocus == repoFocusFilter) || (m.mode == modeMarketplace && m.mFocus == marketFocusFilter) {
		addHint("enter", "apply")
		addHint("esc", "clear")
	} else if m.mode == modeMarketplace {
		addHint("tab", "view")
		addHint("←/→", "panel")
		addHint("+", "add")
		addHint("space", "select")
		addHint("a/u", "all/none")
		addHint("s", "import")
		addHint("D", "remove")
		addHint("?", "help")
		addHint("q", "quit")
	} else if m.mode == modeRepo {
		addHint("tab", "view")
		addHint("←/→", "panel")
		addHint("space", "select")
		addHint("a/u", "all/none")
		if m.cmdOpts.Yes {
			addHint("e", "run npx")
		}
		addHint("w", "copy npx")
		addHint("D", "delete")
		addHint("?", "help")
		addHint("q", "quit")
	} else {
		addHint("tab", "view")
		addHint("←/→", "panel")
		addHint("space", "select")
		addHint("a/u", "all/none")
		addHint("/", "filter")
		addHint("s", "save")
		addHint("c", "repo")
		addHint("d", "folder")
		addHint("?", "help")
		addHint("q", "quit")
	}

	hintBar := strings.Join(hints, "  ")
	if m.toastMsg != "" {
		var toastStyled string
		switch m.toastType {
		case toastSuccess:
			toastStyled = m.styles.toastOK.Render("✓ " + m.toastMsg)
		case toastWarning:
			toastStyled = m.styles.toastWarn.Render("⚠ " + m.toastMsg)
		case toastDanger:
			toastStyled = m.styles.toastErr.Render("✗ " + m.toastMsg)
		default:
			toastStyled = lipgloss.NewStyle().Foreground(colorCyan).Render("ℹ " + m.toastMsg)
		}
		space := m.width - lipgloss.Width(hintBar) - lipgloss.Width(toastStyled)
		if space >= 2 {
			return truncateWidth(hintBar+strings.Repeat(" ", space)+toastStyled, m.width)
		}
		return truncateWidth(toastStyled+"  │  "+hintBar, m.width)
	}

	return truncateWidth(hintBar, m.width)
}
