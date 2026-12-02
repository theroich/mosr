package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/mosr-cli/mosr/internal/git"
	"github.com/mosr-cli/mosr/internal/publisher"
	"github.com/mosr-cli/mosr/internal/remote"
	"github.com/mosr-cli/mosr/internal/skills"
	"github.com/mosr-cli/mosr/internal/state"
)

type marketFocus int

const (
	marketFocusRepos marketFocus = iota
	marketFocusSkills
	marketFocusInspector
	marketFocusFilter
)

type marketplaceLoadedMsg struct {
	repoURL  string
	branch   string
	snapshot remote.BranchSnapshot
	err      error
}

var suggestedMarketplaces = []state.Marketplace{
	{Name: "vercel-skills", RepoURL: "https://github.com/vercel-labs/skills.git"},
	{Name: "vercel-agent-skills", RepoURL: "https://github.com/vercel-labs/agent-skills.git"},
	{Name: "anthropics-skills", RepoURL: "https://github.com/anthropics/skills.git"},
}

func loadMarketplaceSkillsCmd(homeDir string, mp state.Marketplace) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		norm, err := git.NormalizeRepoURL(mp.RepoURL)
		if err != nil {
			return marketplaceLoadedMsg{repoURL: mp.RepoURL, branch: mp.Branch, err: err}
		}
		branch := strings.TrimSpace(mp.Branch)
		if branch == "" {
			branch, err = git.DefaultBranch(ctx, norm.CloneURL)
			if err != nil {
				return marketplaceLoadedMsg{repoURL: mp.RepoURL, branch: "", err: err}
			}
		}
		snap, err := remote.FetchBranchSkills(ctx, homeDir, norm.CloneURL, branch)
		return marketplaceLoadedMsg{
			repoURL:  mp.RepoURL,
			branch:   branch,
			snapshot: snap,
			err:      err,
		}
	}
}

func importFromMarketplaceCmd(opts publisher.ImportOptions) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		res, err := publisher.ImportFromMarketplace(ctx, opts)
		return saveCompletedMsg{res: res, err: err}
	}
}

func (m Model) switchToMarketplaceMode() (Model, tea.Cmd) {
	m.mode = modeMarketplace
	m.syncLayoutSizes()
	if len(m.cfg.Marketplaces) == 0 {
		return m, m.setToast("Press [+] to add a skill marketplace repo", toastInfo)
	}
	m.marketRepoCursor = clampInt(m.marketRepoCursor, 0, len(m.cfg.Marketplaces)-1)
	return m.selectOrFetchMarketplace(m.cfg.Marketplaces[m.marketRepoCursor])
}

func (m Model) selectOrFetchMarketplace(mp state.Marketplace) (Model, tea.Cmd) {
	m.activeMarketRepoURL = mp.RepoURL
	m.marketSkillsErr = ""
	if _, ok := m.marketCache[mp.RepoURL]; ok {
		m.loadingMarketSkills = false
		m.rebuildMarketFilter()
		m.refreshMarketViewportContent(true)
		return m, nil
	}
	m.loadingMarketSkills = true
	m.marketFilteredIdx = nil
	m.marketSkillCursor = 0
	m.marketSkillOffset = 0
	m.refreshMarketViewportContent(true)
	return m, tea.Batch(m.spinner.Tick, loadMarketplaceSkillsCmd(m.homeDir, mp))
}

func (m Model) updateMarketplaceMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if m.mFocus == marketFocusFilter {
		switch key {
		case "esc":
			m.marketFilterInput.SetValue("")
			m.marketFilterInput.Blur()
			m.mFocus = marketFocusSkills
			m.rebuildMarketFilter()
			m.refreshMarketViewportContent(true)
			return m, nil
		case "enter":
			m.marketFilterInput.Blur()
			m.mFocus = marketFocusSkills
			return m, nil
		}
		var cmd tea.Cmd
		m.marketFilterInput, cmd = m.marketFilterInput.Update(msg)
		m.rebuildMarketFilter()
		m.refreshMarketViewportContent(true)
		return m, cmd
	}

	switch key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "b":
		return m.switchToRepoMode()
	case "m":
		return m.switchToLocalMode()
	case "?":
		m.view = viewHelpModal
		return m, nil
	case "c":
		return m.openConfigModal(false)
	case "+", "n":
		return m.openAddMarketplaceModal()
	case "r":
		if len(m.cfg.Marketplaces) == 0 {
			return m, m.setToast("Add a marketplace first with [+]", toastInfo)
		}
		mp := m.cfg.Marketplaces[m.marketRepoCursor]
		delete(m.marketCache, mp.RepoURL)
		return m.selectOrFetchMarketplace(mp)
	case "D", "delete", "backspace":
		if m.mFocus == marketFocusRepos && len(m.cfg.Marketplaces) > 0 {
			return m.openDeleteMarketplaceModal()
		}
		return m, nil
	case "/":
		m.mFocus = marketFocusFilter
		m.marketFilterInput.Focus()
		return m, textinput.Blink
	case "tab":
		switch m.mFocus {
		case marketFocusRepos:
			m.mFocus = marketFocusSkills
		case marketFocusSkills:
			m.mFocus = marketFocusInspector
		default:
			m.mFocus = marketFocusRepos
		}
		return m, nil
	case "shift+tab":
		switch m.mFocus {
		case marketFocusRepos:
			m.mFocus = marketFocusInspector
		case marketFocusSkills:
			m.mFocus = marketFocusRepos
		default:
			m.mFocus = marketFocusSkills
		}
		return m, nil
	case "left", "h":
		switch m.mFocus {
		case marketFocusSkills:
			m.mFocus = marketFocusRepos
		case marketFocusInspector:
			m.mFocus = marketFocusSkills
		}
		return m, nil
	case "right", "l":
		switch m.mFocus {
		case marketFocusRepos:
			if len(m.cfg.Marketplaces) > 0 {
				mp := m.cfg.Marketplaces[m.marketRepoCursor]
				m2, cmd := m.selectOrFetchMarketplace(mp)
				m2.mFocus = marketFocusSkills
				return m2, cmd
			}
			m.mFocus = marketFocusSkills
		case marketFocusSkills:
			m.mFocus = marketFocusInspector
		}
		return m, nil
	case "1":
		m.inspTab = tabOverview
		m.refreshMarketViewportContent(true)
		return m, nil
	case "2":
		m.inspTab = tabFiles
		m.refreshMarketViewportContent(true)
		return m, nil
	case "pgup", "ctrl+u":
		m.marketViewport.HalfPageUp()
		return m, nil
	case "pgdown", "ctrl+d":
		m.marketViewport.HalfPageDown()
		return m, nil
	case "s":
		return m.openImportModal()
	case "enter":
		if m.mFocus == marketFocusRepos && len(m.cfg.Marketplaces) > 0 {
			mp := m.cfg.Marketplaces[m.marketRepoCursor]
			m2, cmd := m.selectOrFetchMarketplace(mp)
			m2.mFocus = marketFocusSkills
			return m2, cmd
		}
		return m.openImportModal()
	case " ", "x":
		if m.mFocus == marketFocusRepos && len(m.cfg.Marketplaces) > 0 {
			return m.selectOrFetchMarketplace(m.cfg.Marketplaces[m.marketRepoCursor])
		}
		m.toggleMarketCurrentSelection()
		return m, nil
	case "a":
		m.toggleMarketSelectAllFiltered()
		return m, nil
	case "i":
		m.invertMarketSelectionFiltered()
		return m, nil
	case "up", "k":
		switch m.mFocus {
		case marketFocusRepos:
			return m.moveMarketplaceCursor(-1)
		case marketFocusInspector:
			m.marketViewport.ScrollUp(2)
			return m, nil
		default:
			m.moveMarketSkillCursor(-1)
			return m, nil
		}
	case "down", "j":
		switch m.mFocus {
		case marketFocusRepos:
			return m.moveMarketplaceCursor(1)
		case marketFocusInspector:
			m.marketViewport.ScrollDown(2)
			return m, nil
		default:
			m.moveMarketSkillCursor(1)
			return m, nil
		}
	case "esc":
		if m.marketFilterInput.Value() != "" {
			m.marketFilterInput.SetValue("")
			m.rebuildMarketFilter()
			m.refreshMarketViewportContent(true)
			return m, nil
		}
	}

	return m, nil
}

func (m Model) handleMarketplaceMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		switch m.mFocus {
		case marketFocusRepos:
			return m.moveMarketplaceCursor(-1)
		case marketFocusInspector:
			m.marketViewport.ScrollUp(3)
		default:
			m.moveMarketSkillCursor(-1)
		}
		return m, nil
	case tea.MouseButtonWheelDown:
		switch m.mFocus {
		case marketFocusRepos:
			return m.moveMarketplaceCursor(1)
		case marketFocusInspector:
			m.marketViewport.ScrollDown(3)
		default:
			m.moveMarketSkillCursor(1)
		}
		return m, nil
	}
	return m, nil
}

func (m Model) moveMarketplaceCursor(delta int) (Model, tea.Cmd) {
	if len(m.cfg.Marketplaces) == 0 {
		return m, nil
	}
	next := clampInt(m.marketRepoCursor+delta, 0, len(m.cfg.Marketplaces)-1)
	if next == m.marketRepoCursor {
		return m, nil
	}
	m.marketRepoCursor = next
	m.ensureMarketRepoVisible()
	return m.selectOrFetchMarketplace(m.cfg.Marketplaces[m.marketRepoCursor])
}

func (m Model) openAddMarketplaceModal() (Model, tea.Cmd) {
	m.view = viewAddMarketplaceModal
	m.addMarketFocus = 0
	m.addMarketErr = ""
	m.addMarketSuggestIdx = 0
	m.marketRepoInput.SetValue("")
	m.marketNameInput.SetValue("")
	m.marketBranchInput.SetValue("")
	m.marketRepoInput.Focus()
	m.marketNameInput.Blur()
	m.marketBranchInput.Blur()
	return m, textinput.Blink
}

func (m Model) updateAddMarketplaceModal(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		m.view = viewMain
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	case "tab", "shift+tab":
		delta := 1
		if key == "shift+tab" {
			delta = -1
		}
		// 0=repo, 1=name, 2=branch, 3=suggestions
		m.addMarketFocus = (m.addMarketFocus + delta + 4) % 4
		m.marketRepoInput.Blur()
		m.marketNameInput.Blur()
		m.marketBranchInput.Blur()
		switch m.addMarketFocus {
		case 0:
			m.marketRepoInput.Focus()
			return m, textinput.Blink
		case 1:
			m.marketNameInput.Focus()
			return m, textinput.Blink
		case 2:
			m.marketBranchInput.Focus()
			return m, textinput.Blink
		}
		return m, nil
	case "enter":
		if m.addMarketFocus == 3 {
			s := suggestedMarketplaces[m.addMarketSuggestIdx]
			m.marketRepoInput.SetValue(s.RepoURL)
			m.marketNameInput.SetValue(s.Name)
			m.marketBranchInput.SetValue("")
			m.addMarketFocus = 0
			m.marketRepoInput.Focus()
			return m, textinput.Blink
		}
		rawRepo := strings.TrimSpace(m.marketRepoInput.Value())
		norm, err := git.NormalizeRepoURL(rawRepo)
		if err != nil {
			m.addMarketErr = err.Error()
			return m, nil
		}
		branch := strings.TrimSpace(m.marketBranchInput.Value())
		if branch != "" {
			if err := git.CheckBranchName(context.Background(), branch); err != nil {
				m.addMarketErr = err.Error()
				return m, nil
			}
		}
		name := strings.TrimSpace(m.marketNameInput.Value())
		if name == "" {
			name = norm.Display
		}
		mp := state.Marketplace{
			Name:    name,
			RepoURL: norm.CloneURL,
			Branch:  branch,
		}
		m.cfg.UpsertMarketplace(mp)
		if err := state.SaveConfig(m.homeDir, m.cfg); err != nil {
			m.addMarketErr = err.Error()
			return m, nil
		}
		delete(m.marketCache, mp.RepoURL)
		for i, item := range m.cfg.Marketplaces {
			if item.RepoURL == mp.RepoURL {
				m.marketRepoCursor = i
				break
			}
		}
		m.ensureMarketRepoVisible()
		m.view = viewMain
		m2, cmd := m.selectOrFetchMarketplace(mp)
		return m2, tea.Batch(cmd, m.setToast("Marketplace added: "+name, toastSuccess))
	}

	if m.addMarketFocus == 3 {
		switch key {
		case "up", "k":
			if m.addMarketSuggestIdx > 0 {
				m.addMarketSuggestIdx--
			}
		case "down", "j":
			if m.addMarketSuggestIdx < len(suggestedMarketplaces)-1 {
				m.addMarketSuggestIdx++
			}
		}
		return m, nil
	}

	var cmd tea.Cmd
	switch m.addMarketFocus {
	case 0:
		m.marketRepoInput, cmd = m.marketRepoInput.Update(msg)
	case 1:
		m.marketNameInput, cmd = m.marketNameInput.Update(msg)
	case 2:
		m.marketBranchInput, cmd = m.marketBranchInput.Update(msg)
	}
	return m, cmd
}

func (m Model) openImportModal() (Model, tea.Cmd) {
	snap, ok := m.activeMarketplaceSnapshot()
	if !ok || len(snap.Scan.Skills) == 0 {
		return m, m.setToast("No skills loaded to import", toastWarning)
	}
	if strings.TrimSpace(m.cfg.RepoURL) == "" {
		m.saveFromMarketplace = true
		m2, cmd := m.openConfigModal(true)
		return m2, tea.Batch(cmd, m.setToast("Configure your destination repository first", toastInfo))
	}

	chosen, usedPreview := m.selectedMarketplaceSkills()
	if len(chosen) == 0 {
		return m, m.setToast("Select at least one skill to import", toastWarning)
	}
	if usedPreview {
		sel := m.marketSelectionMap()
		sel[chosen[0].ID] = true
	}

	m.saveFromMarketplace = true
	m.saveSourceLabel = snap.Repo.Display
	if snap.Branch != "" {
		m.saveSourceLabel += "#" + snap.Branch
	}

	m.view = viewSaveModal
	m.saveStage = saveStageForm
	m.saveFocus = 0
	m.saveErr = ""
	m.saveResult = nil
	m.saveProgressText = ""
	m.branchesErr = ""
	m.loadingBranches = true
	m.remoteBranches = nil
	m.branchCursor = 0

	m.branchInput.SetValue(strings.TrimSpace(m.cfg.DefaultBranch))
	m.branchInput.Focus()
	m.branchInput.CursorEnd()

	ids := make([]string, 0, len(chosen))
	for _, sk := range chosen {
		ids = append(ids, sk.ID)
	}
	m.msgInput.SetValue("")
	if len(ids) <= 3 {
		m.msgInput.Placeholder = fmt.Sprintf("feat(skills): import %s from %s", strings.Join(ids, ", "), snap.Repo.Display)
	} else {
		m.msgInput.Placeholder = fmt.Sprintf("feat(skills): import %d skills from %s", len(ids), snap.Repo.Display)
	}
	m.msgInput.Blur()

	return m, tea.Batch(textinput.Blink, m.spinner.Tick, fetchBranchesCmd(m.cfg.RepoURL))
}

func (m Model) activeMarketplaceSnapshot() (remote.BranchSnapshot, bool) {
	if m.activeMarketRepoURL == "" {
		return remote.BranchSnapshot{}, false
	}
	snap, ok := m.marketCache[m.activeMarketRepoURL]
	return snap, ok
}

func (m *Model) rebuildMarketFilter() {
	snap, ok := m.activeMarketplaceSnapshot()
	if !ok {
		m.marketFilteredIdx = nil
		m.marketSkillCursor = 0
		m.marketSkillOffset = 0
		return
	}
	q := strings.ToLower(strings.TrimSpace(m.marketFilterInput.Value()))
	var idxs []int
	for i, sk := range snap.Scan.Skills {
		if q == "" || skillMatchesQuery(sk, q) {
			idxs = append(idxs, i)
		}
	}
	m.marketFilteredIdx = idxs
	if len(m.marketFilteredIdx) == 0 {
		m.marketSkillCursor = 0
		m.marketSkillOffset = 0
		return
	}
	m.marketSkillCursor = clampInt(m.marketSkillCursor, 0, len(m.marketFilteredIdx)-1)
	m.ensureMarketSkillVisible()
}

func (m *Model) moveMarketSkillCursor(delta int) {
	if len(m.marketFilteredIdx) == 0 {
		return
	}
	m.marketSkillCursor = clampInt(m.marketSkillCursor+delta, 0, len(m.marketFilteredIdx)-1)
	m.ensureMarketSkillVisible()
	m.refreshMarketViewportContent(true)
}

func (m *Model) marketSelectionMap() map[string]bool {
	if m.activeMarketRepoURL == "" {
		return nil
	}
	sel, ok := m.marketSelected[m.activeMarketRepoURL]
	if !ok {
		sel = make(map[string]bool)
		m.marketSelected[m.activeMarketRepoURL] = sel
	}
	return sel
}

func (m *Model) toggleMarketCurrentSelection() {
	sk, ok := m.currentMarketSkill()
	if !ok {
		return
	}
	sel := m.marketSelectionMap()
	if sel == nil {
		return
	}
	if sel[sk.ID] {
		delete(sel, sk.ID)
	} else {
		sel[sk.ID] = true
	}
}

func (m *Model) toggleMarketSelectAllFiltered() {
	snap, ok := m.activeMarketplaceSnapshot()
	if !ok || len(m.marketFilteredIdx) == 0 {
		return
	}
	sel := m.marketSelectionMap()
	allSelected := true
	for _, idx := range m.marketFilteredIdx {
		if !sel[snap.Scan.Skills[idx].ID] {
			allSelected = false
			break
		}
	}
	for _, idx := range m.marketFilteredIdx {
		id := snap.Scan.Skills[idx].ID
		if allSelected {
			delete(sel, id)
		} else {
			sel[id] = true
		}
	}
}

func (m *Model) invertMarketSelectionFiltered() {
	snap, ok := m.activeMarketplaceSnapshot()
	if !ok {
		return
	}
	sel := m.marketSelectionMap()
	for _, idx := range m.marketFilteredIdx {
		id := snap.Scan.Skills[idx].ID
		if sel[id] {
			delete(sel, id)
		} else {
			sel[id] = true
		}
	}
}

func (m Model) currentMarketSkill() (skills.Skill, bool) {
	snap, ok := m.activeMarketplaceSnapshot()
	if !ok || len(m.marketFilteredIdx) == 0 || m.marketSkillCursor < 0 || m.marketSkillCursor >= len(m.marketFilteredIdx) {
		return skills.Skill{}, false
	}
	return snap.Scan.Skills[m.marketFilteredIdx[m.marketSkillCursor]], true
}

func (m Model) selectedMarketplaceSkills() ([]skills.Skill, bool) {
	snap, ok := m.activeMarketplaceSnapshot()
	if !ok || len(snap.Scan.Skills) == 0 {
		return nil, false
	}
	sel := m.marketSelected[m.activeMarketRepoURL]
	var out []skills.Skill
	for _, sk := range snap.Scan.Skills {
		if sel[sk.ID] {
			out = append(out, sk)
		}
	}
	if len(out) > 0 {
		return out, false
	}
	if cur, hasCur := m.currentMarketSkill(); hasCur {
		return []skills.Skill{cur}, true
	}
	return nil, false
}

func (m *Model) ensureMarketRepoVisible() {
	vis := m.visibleRepoBranches()
	if m.marketRepoCursor < m.marketRepoOffset {
		m.marketRepoOffset = m.marketRepoCursor
	}
	if m.marketRepoCursor >= m.marketRepoOffset+vis {
		m.marketRepoOffset = m.marketRepoCursor - vis + 1
	}
	if m.marketRepoOffset < 0 {
		m.marketRepoOffset = 0
	}
}

func (m *Model) ensureMarketSkillVisible() {
	vis := m.visibleListItems()
	if m.marketSkillCursor < m.marketSkillOffset {
		m.marketSkillOffset = m.marketSkillCursor
	}
	if m.marketSkillCursor >= m.marketSkillOffset+vis {
		m.marketSkillOffset = m.marketSkillCursor - vis + 1
	}
	if m.marketSkillOffset < 0 {
		m.marketSkillOffset = 0
	}
}

func (m *Model) refreshMarketViewportContent(resetScroll bool) {
	if m.marketViewport.Width <= 0 {
		m.marketViewport.Width = 44
	}
	sk, ok := m.currentMarketSkill()
	if !ok {
		m.marketViewport.SetContent("")
		return
	}
	if m.inspTab == tabFiles {
		m.marketViewport.SetContent(renderFilesTab(sk, m.marketViewport.Width))
	} else {
		m.marketViewport.SetContent(renderOverviewTab(sk, m.marketViewport.Width))
	}
	if resetScroll {
		m.marketViewport.GotoTop()
	}
}

func (m Model) marketColWidths() (repoW, skillW, inspW int) {
	if m.width >= 106 {
		repoW = clampInt(int(float64(m.width)*0.24), 24, 34)
		skillW = clampInt(int(float64(m.width)*0.34), 32, 46)
		inspW = clampInt(m.width-repoW-skillW, 36, 120)
		return repoW, skillW, inspW
	}
	if m.width >= 76 {
		if m.mFocus == marketFocusRepos {
			repoW = clampInt(int(float64(m.width)*0.40), 24, 38)
			skillW = m.width - repoW
			return repoW, skillW, 0
		}
		skillW = clampInt(int(float64(m.width)*0.44), 30, 44)
		inspW = m.width - skillW
		return 0, skillW, inspW
	}
	switch m.mFocus {
	case marketFocusRepos:
		return m.width, 0, 0
	case marketFocusInspector:
		return 0, 0, m.width
	default:
		return 0, m.width, 0
	}
}

func (m Model) renderMarketplaceBody() string {
	bh := m.bodyHeight()

	if len(m.cfg.Marketplaces) == 0 {
		boxW := clampInt(m.width-8, 38, 76)
		card := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorPrimary).
			Padding(1, 3).
			Width(boxW).
			Render(
				m.styles.modalTitle.Render("✦ Skill Marketplaces") + "\n\n" +
					lipgloss.NewStyle().Foreground(colorTextMuted).Render("Add external skill repositories (like vercel-labs/skills, anthropics/skills, etc.) to browse their catalog and import skills into any branch of your repo.") + "\n\n" +
					m.styles.keyCap.Render("+") + m.styles.keyDesc.Render(" add marketplace   ") +
					m.styles.keyCap.Render("b") + m.styles.keyDesc.Render(" my Repo   ") +
					m.styles.keyCap.Render("m") + m.styles.keyDesc.Render(" back to Local"),
			)
		return lipgloss.Place(m.width, bh, lipgloss.Center, lipgloss.Center, card)
	}

	repoW, skillW, inspW := m.marketColWidths()
	switch {
	case repoW > 0 && skillW > 0 && inspW > 0:
		pRepos := m.renderMarketplacesPanel(repoW, bh)
		pSkills := m.renderMarketplaceSkillsPanel(skillW, bh)
		pInsp := m.renderMarketplaceInspectorPanel(inspW, bh)
		return lipgloss.JoinHorizontal(lipgloss.Top, pRepos, pSkills, pInsp)
	case repoW > 0 && skillW > 0:
		return lipgloss.JoinHorizontal(lipgloss.Top, m.renderMarketplacesPanel(repoW, bh), m.renderMarketplaceSkillsPanel(skillW, bh))
	case skillW > 0 && inspW > 0:
		return lipgloss.JoinHorizontal(lipgloss.Top, m.renderMarketplaceSkillsPanel(skillW, bh), m.renderMarketplaceInspectorPanel(inspW, bh))
	case repoW > 0:
		return m.renderMarketplacesPanel(m.width, bh)
	case inspW > 0:
		return m.renderMarketplaceInspectorPanel(m.width, bh)
	default:
		return m.renderMarketplaceSkillsPanel(m.width, bh)
	}
}

func (m Model) renderMarketplacesPanel(panelW, panelH int) string {
	borderStyle := m.styles.panelUnfocused
	if m.mFocus == marketFocusRepos {
		borderStyle = m.styles.panelFocused
	}
	innerW := clampInt(panelW-4, 18, 80)
	innerH := clampInt(panelH-2, 4, 120)

	title := m.styles.panelTitle.Render(fmt.Sprintf("MARKETPLACES (%d)", len(m.cfg.Marketplaces)))
	sub := lipgloss.NewStyle().Foreground(colorTextSubtle).Render("[+] add • [D] remove")

	var rows []string
	vis := m.visibleRepoBranches()
	end := clampInt(m.marketRepoOffset+vis, 0, len(m.cfg.Marketplaces))
	for i := m.marketRepoOffset; i < end; i++ {
		mp := m.cfg.Marketplaces[i]
		isCur := i == m.marketRepoCursor

		pointer := "  "
		if isCur {
			pointer = lipgloss.NewStyle().Foreground(colorPrimarySoft).Bold(true).Render("▸ ")
		}

		nameStyle := lipgloss.NewStyle().Foreground(colorText)
		if isCur || mp.RepoURL == m.activeMarketRepoURL {
			nameStyle = nameStyle.Bold(true).Foreground(colorPrimarySoft)
		}

		var badge string
		if snap, cached := m.marketCache[mp.RepoURL]; cached {
			badge = lipgloss.NewStyle().Foreground(colorEmerald).Render(fmt.Sprintf("%d sk", len(snap.Scan.Skills)))
		} else if mp.Branch != "" {
			badge = lipgloss.NewStyle().Foreground(colorTextSubtle).Render(mp.Branch)
		} else {
			badge = lipgloss.NewStyle().Foreground(colorTextSubtle).Render("auto")
		}

		selCount := len(m.marketSelected[mp.RepoURL])
		selTag := ""
		if selCount > 0 {
			selTag = lipgloss.NewStyle().Foreground(colorEmerald).Bold(true).Render(fmt.Sprintf(" ✓%d", selCount))
		}

		rightPart := selTag + " " + badge
		nameBudget := clampInt(innerW-lipgloss.Width(pointer)-lipgloss.Width(rightPart)-1, 6, innerW)
		line1Left := pointer + nameStyle.Render(truncateWidth("🏪 "+mp.Name, nameBudget))
		gap := innerW - lipgloss.Width(line1Left) - lipgloss.Width(rightPart)
		if gap < 1 {
			gap = 1
		}
		line1 := line1Left + strings.Repeat(" ", gap) + rightPart

		subText := mp.RepoURL
		if norm, err := git.NormalizeRepoURL(mp.RepoURL); err == nil {
			subText = norm.Display
		}
		line2 := "  " + lipgloss.NewStyle().Foreground(colorTextMuted).Render(truncateWidth(subText, innerW-3))

		rowStyle := lipgloss.NewStyle().Width(innerW)
		if isCur {
			rowStyle = rowStyle.Background(colorRowActive)
		}
		rows = append(rows, rowStyle.Render(line1+"\n"+line2))
	}

	content := strings.Join([]string{title, sub, "", strings.Join(rows, "\n")}, "\n")
	curLines := strings.Count(content, "\n") + 1
	if pad := innerH - curLines; pad > 0 {
		content += strings.Repeat("\n", pad)
	}

	return borderStyle.Width(panelW - 2).Height(panelH - 2).Render(content)
}

func (m Model) renderMarketplaceSkillsPanel(panelW, panelH int) string {
	borderStyle := m.styles.panelUnfocused
	if m.mFocus == marketFocusSkills || m.mFocus == marketFocusFilter {
		borderStyle = m.styles.panelFocused
	}
	innerW := clampInt(panelW-4, 20, 120)
	innerH := clampInt(panelH-2, 4, 120)

	snap, hasSnap := m.activeMarketplaceSnapshot()
	titleText := "AVAILABLE SKILLS"
	if hasSnap {
		titleText = fmt.Sprintf("SKILLS (%d)", len(m.marketFilteredIdx))
	}
	titleLeft := m.styles.panelTitle.Render(titleText)

	selCount := len(m.marketSelected[m.activeMarketRepoURL])
	var titleRight string
	if selCount > 0 {
		titleRight = lipgloss.NewStyle().Foreground(colorEmerald).Bold(true).Render(fmt.Sprintf("%d sel. [s import]", selCount))
	} else if hasSnap && len(snap.Scan.Skills) > 0 {
		titleRight = lipgloss.NewStyle().Foreground(colorTextSubtle).Render("[s] import")
	}
	gap := innerW - lipgloss.Width(titleLeft) - lipgloss.Width(titleRight)
	if gap < 1 {
		gap = 1
	}
	titleLine := titleLeft + strings.Repeat(" ", gap) + titleRight

	var filterLine string
	if m.mFocus == marketFocusFilter {
		filterLine = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorCyan).
			Width(innerW - 2).
			Render(m.marketFilterInput.View())
	} else if q := strings.TrimSpace(m.marketFilterInput.Value()); q != "" {
		filterLine = lipgloss.NewStyle().Foreground(colorCyan).Render("🔍 " + truncateWidth(q, innerW-6) + " (esc)")
	} else {
		filterLine = lipgloss.NewStyle().Foreground(colorTextSubtle).Render("[/] filter • [space] select • [s] import")
	}

	var body string
	switch {
	case m.loadingMarketSkills:
		body = fmt.Sprintf("\n  %s Fetching skill catalog...", m.spinner.View())
	case m.marketSkillsErr != "":
		body = "\n" + lipgloss.NewStyle().Foreground(colorRose).Width(innerW).Render("✗ "+m.marketSkillsErr)
	case !hasSnap || len(snap.Scan.Skills) == 0:
		body = "\n" + lipgloss.NewStyle().Foreground(colorTextMuted).Width(innerW).Render("No SKILL.md files found in this marketplace.")
	case len(m.marketFilteredIdx) == 0:
		body = "\n" + lipgloss.NewStyle().Foreground(colorTextMuted).Italic(true).Render("No skills match the filter.")
	default:
		selMap := m.marketSelected[m.activeMarketRepoURL]
		vis := m.visibleListItems()
		end := clampInt(m.marketSkillOffset+vis, 0, len(m.marketFilteredIdx))
		var blocks []string
		for rowIdx := m.marketSkillOffset; rowIdx < end; rowIdx++ {
			sk := snap.Scan.Skills[m.marketFilteredIdx[rowIdx]]
			isActive := rowIdx == m.marketSkillCursor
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

func (m Model) renderMarketplaceInspectorPanel(panelW, panelH int) string {
	borderStyle := m.styles.panelUnfocused
	if m.mFocus == marketFocusInspector {
		borderStyle = m.styles.panelFocused
	}
	innerW := clampInt(panelW-4, 22, 120)
	innerH := clampInt(panelH-2, 4, 120)

	sk, ok := m.currentMarketSkill()
	if !ok {
		msg := "Select a marketplace and a skill to inspect and import."
		if m.loadingMarketSkills {
			msg = fmt.Sprintf("%s Scanning marketplace...", m.spinner.View())
		}
		return borderStyle.Width(panelW - 2).Height(panelH - 2).Render(
			lipgloss.NewStyle().Foreground(colorTextMuted).Render(truncateWidth(msg, innerW)),
		)
	}

	selMap := m.marketSelected[m.activeMarketRepoURL]
	selBadge := renderTagBadge("UNSELECTED", colorTextMuted, colorPillBg)
	if selMap[sk.ID] {
		selBadge = renderTagBadge("✓ TO IMPORT", colorEmerald, colorEmeraldBg)
	}

	titleStr := lipgloss.NewStyle().Bold(true).Foreground(colorText).Render("✦ " + truncateWidth(sk.ID, clampInt(innerW-lipgloss.Width(selBadge)-4, 8, innerW)))
	gap := innerW - lipgloss.Width(titleStr) - lipgloss.Width(selBadge)
	if gap < 1 {
		gap = 1
	}
	heroLine := titleStr + strings.Repeat(" ", gap) + selBadge

	var pills []string
	if snap, hasSnap := m.activeMarketplaceSnapshot(); hasSnap {
		pills = append(pills, renderTagBadge(truncateWidth(snap.Repo.Display+"#"+snap.Branch, 28), colorCyan, colorCyanBg))
	}
	pills = append(pills, m.styles.headerPill.Render(fmt.Sprintf("%d files · %s", len(sk.Files), skills.FormatBytes(sk.TotalSize))))
	badgesLine := truncateWidth(strings.Join(pills, " "), innerW)

	tab1 := m.styles.tabInactive.Render(" 1 Overview & SKILL.md ")
	tab2 := m.styles.tabInactive.Render(" 2 Files ")
	if m.inspTab == tabOverview {
		tab1 = m.styles.tabActive.Render(" 1 Overview & SKILL.md ")
	} else {
		tab2 = m.styles.tabActive.Render(" 2 Files ")
	}
	scrollPct := fmt.Sprintf("%3.f%%", m.marketViewport.ScrollPercent()*100)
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
		m.marketViewport.View(),
	}, "\n")

	curLines := strings.Count(content, "\n") + 1
	if pad := innerH - curLines; pad > 0 {
		content += strings.Repeat("\n", pad)
	}

	return borderStyle.Width(panelW - 2).Height(panelH - 2).Render(content)
}

func (m Model) renderAddMarketplaceModal() string {
	boxW := clampInt(m.width-6, 44, 78)
	innerW := boxW - 6
	m.marketRepoInput.Width = clampInt(innerW-6, 16, 62)
	m.marketNameInput.Width = clampInt(innerW-6, 16, 62)
	m.marketBranchInput.Width = clampInt(innerW-6, 16, 62)

	preview := ""
	if raw := strings.TrimSpace(m.marketRepoInput.Value()); raw != "" {
		if norm, err := git.NormalizeRepoURL(raw); err == nil {
			preview = lipgloss.NewStyle().Foreground(colorCyan).Render("→ " + norm.CloneURL)
		} else {
			preview = lipgloss.NewStyle().Foreground(colorAmber).Render("⚠ " + err.Error())
		}
	}

	focusLabel := func(idx int, label string) string {
		if m.addMarketFocus == idx {
			return lipgloss.NewStyle().Bold(true).Foreground(colorPrimarySoft).Render("▸ " + label)
		}
		return m.styles.modalLabel.Render("  " + label)
	}

	var suggLines []string
	for i, s := range suggestedMarketplaces {
		prefix := "  "
		st := lipgloss.NewStyle().Foreground(colorTextMuted)
		if m.addMarketFocus == 3 && i == m.addMarketSuggestIdx {
			prefix = lipgloss.NewStyle().Foreground(colorPrimarySoft).Bold(true).Render("▸ ")
			st = lipgloss.NewStyle().Foreground(colorText).Bold(true)
		}
		suggLines = append(suggLines, prefix+st.Render(s.Name)+" "+lipgloss.NewStyle().Foreground(colorTextSubtle).Render("("+s.RepoURL+")"))
	}

	lines := []string{
		m.styles.modalTitle.Render("✦ ADD SKILL MARKETPLACE"),
		m.styles.modalHelp.Render("Save any GitHub/Git skills repository to browse and import skills."),
		"",
		focusLabel(0, "Repository (owner/repo, HTTPS, or SSH):"),
		"  " + m.marketRepoInput.View(),
	}
	if preview != "" {
		lines = append(lines, "  "+preview)
	}
	lines = append(lines,
		"",
		focusLabel(1, "Alias / Name (optional):"),
		"  "+m.marketNameInput.View(),
		"",
		focusLabel(2, "Source branch (blank = auto-detect default branch):"),
		"  "+m.marketBranchInput.View(),
		"",
		focusLabel(3, "Popular presets (tab → ↑/↓ → enter to fill):"),
		strings.Join(suggLines, "\n"),
	)
	if m.addMarketErr != "" {
		lines = append(lines, "", lipgloss.NewStyle().Foreground(colorRose).Render("✗ "+truncateWidth(m.addMarketErr, innerW-4)))
	}
	lines = append(lines,
		"",
		m.styles.keyCap.Render("enter")+" "+m.styles.keyDesc.Render("add   ")+
			m.styles.keyCap.Render("tab")+" "+m.styles.keyDesc.Render("field   ")+
			m.styles.keyCap.Render("esc")+" "+m.styles.keyDesc.Render("cancel"),
	)

	card := m.styles.modalBox.Copy().Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
}
