package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/theroich/mosr/internal/publisher"
	"github.com/theroich/mosr/internal/state"
)

type deleteKind int

const (
	deleteKindSkills deleteKind = iota
	deleteKindBranch
	deleteKindMarketplace
)

type deleteSkillsFinishedMsg struct {
	res publisher.DeleteSkillsResult
	err error
}

type deleteBranchFinishedMsg struct {
	res publisher.DeleteBranchResult
	err error
}

func deleteSkillsCmd(opts publisher.DeleteSkillsOptions) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		res, err := publisher.DeleteSkills(ctx, opts)
		return deleteSkillsFinishedMsg{res: res, err: err}
	}
}

func deleteBranchCmd(opts publisher.DeleteBranchOptions) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		res, err := publisher.DeleteBranch(ctx, opts)
		return deleteBranchFinishedMsg{res: res, err: err}
	}
}

func (m Model) openDeleteBranchModal() (Model, tea.Cmd) {
	if len(m.repoBranches) == 0 {
		return m, m.setToast("No branch selected to delete", toastWarning)
	}
	b := m.repoBranches[m.repoBranchCursor]
	m.view = viewConfirmDeleteModal
	m.deleteTargetKind = deleteKindBranch
	m.deleteBranchName = b.Name
	m.deleteSkillIDs = nil
	m.deleteMarketplaceName = ""
	m.deleteMarketplaceURL = ""
	m.deleteRunning = false
	m.deleteErr = ""
	return m, nil
}

func (m Model) openDeleteSkillsModal() (Model, tea.Cmd) {
	chosen, _ := m.selectedRemoteSkills()
	if len(chosen) == 0 || m.activeBranch == "" {
		return m, m.setToast("No skills selected to delete", toastWarning)
	}
	ids := make([]string, 0, len(chosen))
	for _, sk := range chosen {
		ids = append(ids, sk.ID)
	}
	m.view = viewConfirmDeleteModal
	m.deleteTargetKind = deleteKindSkills
	m.deleteBranchName = m.activeBranch
	m.deleteSkillIDs = ids
	m.deleteMarketplaceName = ""
	m.deleteMarketplaceURL = ""
	m.deleteRunning = false
	m.deleteErr = ""
	return m, nil
}

func (m Model) openDeleteMarketplaceModal() (Model, tea.Cmd) {
	if len(m.cfg.Marketplaces) == 0 {
		return m, nil
	}
	mp := m.cfg.Marketplaces[m.marketRepoCursor]
	m.view = viewConfirmDeleteModal
	m.deleteTargetKind = deleteKindMarketplace
	m.deleteMarketplaceName = mp.Name
	m.deleteMarketplaceURL = mp.RepoURL
	m.deleteBranchName = ""
	m.deleteSkillIDs = nil
	m.deleteRunning = false
	m.deleteErr = ""
	return m, nil
}

func (m Model) updateConfirmDeleteModal(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.deleteRunning {
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		return m, nil
	}

	switch key {
	case "esc", "n", "q":
		m.view = viewMain
		m.deleteErr = ""
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	case "enter", "y":
		switch m.deleteTargetKind {
		case deleteKindMarketplace:
			m.cfg.RemoveMarketplace(m.deleteMarketplaceURL)
			if err := state.SaveConfig(m.homeDir, m.cfg); err != nil {
				m.deleteErr = err.Error()
				return m, nil
			}
			delete(m.marketCache, m.deleteMarketplaceURL)
			delete(m.marketSelected, m.deleteMarketplaceURL)
			m.view = viewMain
			if len(m.cfg.Marketplaces) == 0 {
				m.marketRepoCursor = 0
				m.activeMarketRepoURL = ""
				m.marketFilteredIdx = nil
				m.refreshMarketViewportContent(true)
				return m, m.setToast("Marketplace removed", toastSuccess)
			}
			m.marketRepoCursor = clampInt(m.marketRepoCursor, 0, len(m.cfg.Marketplaces)-1)
			m.ensureMarketRepoVisible()
			m2, cmd := m.selectOrFetchMarketplace(m.cfg.Marketplaces[m.marketRepoCursor])
			return m2, tea.Batch(cmd, m.setToast("Marketplace removed: "+m.deleteMarketplaceName, toastSuccess))

		case deleteKindSkills:
			m.deleteRunning = true
			m.deleteErr = ""
			return m, tea.Batch(m.spinner.Tick, deleteSkillsCmd(publisher.DeleteSkillsOptions{
				HomeDir:  m.homeDir,
				RepoURL:  m.cfg.RepoURL,
				Branch:   m.deleteBranchName,
				SkillIDs: m.deleteSkillIDs,
			}))

		case deleteKindBranch:
			m.deleteRunning = true
			m.deleteErr = ""
			return m, tea.Batch(m.spinner.Tick, deleteBranchCmd(publisher.DeleteBranchOptions{
				HomeDir: m.homeDir,
				RepoURL: m.cfg.RepoURL,
				Branch:  m.deleteBranchName,
			}))
		}
	}
	return m, nil
}

func (m Model) renderConfirmDeleteModal() string {
	boxW := clampInt(m.width-6, 44, 74)
	innerW := boxW - 6

	if m.deleteRunning {
		action := fmt.Sprintf("Deleting %d skill(s) from %s...", len(m.deleteSkillIDs), m.deleteBranchName)
		if m.deleteTargetKind == deleteKindBranch {
			action = fmt.Sprintf("Deleting remote branch %q...", m.deleteBranchName)
		}
		card := m.styles.modalBox.Copy().BorderForeground(colorRose).Width(boxW).Render(
			lipgloss.NewStyle().Bold(true).Foreground(colorRose).Render("⚠ DELETING...") + "\n\n" +
				fmt.Sprintf("%s  %s", m.spinner.View(), lipgloss.NewStyle().Foreground(colorText).Render(action)),
		)
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
	}

	var title, detail string
	var pills []string
	switch m.deleteTargetKind {
	case deleteKindBranch:
		title = "⚠ DELETE ENTIRE BRANCH FROM REPOSITORY"
		detail = fmt.Sprintf("This will permanently delete remote branch %q from %s and all of its contents.", m.deleteBranchName, m.repoDisplay())
		pills = append(pills, renderTagBadge("⎇ "+m.deleteBranchName, colorRose, colorRoseBg))
	case deleteKindSkills:
		title = "⚠ DELETE SKILLS FROM BRANCH"
		detail = fmt.Sprintf("This will remove %d skill(s) from branch %q in %s (creates a new commit).", len(m.deleteSkillIDs), m.deleteBranchName, m.repoDisplay())
		for i, id := range m.deleteSkillIDs {
			if i < 6 {
				pills = append(pills, renderTagBadge(id, colorRose, colorRoseBg))
			}
		}
		if len(m.deleteSkillIDs) > 6 {
			pills = append(pills, m.styles.headerPill.Render(fmt.Sprintf("+%d more", len(m.deleteSkillIDs)-6)))
		}
	case deleteKindMarketplace:
		title = "⚠ REMOVE MARKETPLACE"
		detail = fmt.Sprintf("This will remove %q from your saved marketplaces list (does not modify the remote repository).", m.deleteMarketplaceName)
		pills = append(pills, renderTagBadge("🏪 "+m.deleteMarketplaceName, colorRose, colorRoseBg))
	}

	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(colorRose).Render(title),
		"",
		lipgloss.NewStyle().Foreground(colorText).Width(innerW).Render(detail),
		"",
		strings.Join(pills, " "),
	}
	if m.deleteErr != "" {
		lines = append(lines, "", lipgloss.NewStyle().Foreground(colorRose).Width(innerW).Render("✗ "+m.deleteErr))
	}
	lines = append(lines,
		"",
		m.styles.keyCap.Render("enter / y")+" "+lipgloss.NewStyle().Foreground(colorRose).Bold(true).Render("confirm delete   ")+
			m.styles.keyCap.Render("esc / n")+" "+m.styles.keyDesc.Render("cancel"),
	)

	card := m.styles.modalBox.Copy().BorderForeground(colorRose).Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
}
