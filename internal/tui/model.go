package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/theroich/mosr/internal/git"
	"github.com/theroich/mosr/internal/publisher"
	"github.com/theroich/mosr/internal/remote"
	"github.com/theroich/mosr/internal/skills"
	"github.com/theroich/mosr/internal/state"
)

type appMode int

const (
	modeLocal appMode = iota
	modeRepo
	modeMarketplace
)

type viewMode int

const (
	viewMain viewMode = iota
	viewSaveModal
	viewConfigModal
	viewDirModal
	viewHelpModal
	viewCmdModal
	viewAddMarketplaceModal
	viewConfirmDeleteModal
)

type mainFocus int

const (
	focusList mainFocus = iota
	focusInspector
	focusFilter
)

type repoFocus int

const (
	repoFocusBranches repoFocus = iota
	repoFocusSkills
	repoFocusInspector
	repoFocusFilter
)

type inspectorTab int

const (
	tabOverview inspectorTab = iota
	tabFiles
)

type toastKind int

const (
	toastInfo toastKind = iota
	toastSuccess
	toastWarning
	toastDanger
)

type saveStage int

const (
	saveStageForm saveStage = iota
	saveStageRunning
	saveStageDone
	saveStageError
)

// Options configures the initial TUI state.
type Options struct {
	HomeDir            string
	InitialDir         string
	RepoOverride       string
	BranchDefault      string
	StartInRepo        bool
	StartInMarketplace bool
}

// Model is the Bubble Tea application model for MOSR.
type Model struct {
	homeDir string
	cfg     *state.Config
	styles  styles

	width  int
	height int

	mode       appMode
	view       viewMode
	focus      mainFocus
	inspTab    inspectorTab
	scanning   bool
	scanErr    string
	scanResult skills.ScanResult
	targetDir  string

	filteredIdx []int
	cursor      int
	listOffset  int
	selected    map[string]bool

	filterInput textinput.Model
	viewport    viewport.Model
	spinner     spinner.Model

	// Repo & Branch explorer mode state
	rFocus              repoFocus
	remoteRepoURL       string
	remoteRepoRef       git.RepoRef
	loadingRepoBranches bool
	repoBranchesErr     string
	repoBranches        []git.RemoteBranch
	repoBranchCursor    int
	repoBranchOffset    int
	activeBranch        string
	activeBranchSHA     string
	loadingBranchSkills bool
	branchSkillsErr     string
	branchCache         map[string]remote.BranchSnapshot
	remoteFilteredIdx   []int
	remoteSkillCursor   int
	remoteSkillOffset   int
	remoteSelected      map[string]map[string]bool
	remoteFilterInput   textinput.Model
	remoteViewport      viewport.Model
	cmdOpts             remote.InstallCmdOptions
	cmdRunning          bool
	cmdRunResult        *remote.InstallRunResult
	cmdRunErr           string

	// Marketplace explorer mode state
	mFocus              marketFocus
	marketRepoCursor    int
	marketRepoOffset    int
	activeMarketRepoURL string
	loadingMarketSkills bool
	marketSkillsErr     string
	marketCache         map[string]remote.BranchSnapshot
	marketFilteredIdx   []int
	marketSkillCursor   int
	marketSkillOffset   int
	marketSelected      map[string]map[string]bool
	marketFilterInput   textinput.Model
	marketViewport      viewport.Model

	// Add Marketplace modal state
	addMarketFocus      int // 0=repo, 1=name, 2=branch, 3=suggestions
	addMarketSuggestIdx int
	marketRepoInput     textinput.Model
	marketNameInput     textinput.Model
	marketBranchInput   textinput.Model
	addMarketErr        string

	// Confirm delete modal state
	deleteTargetKind      deleteKind
	deleteBranchName      string
	deleteSkillIDs        []string
	deleteMarketplaceName string
	deleteMarketplaceURL  string
	deleteRunning         bool
	deleteErr             string

	// Toast feedback in footer
	toastMsg  string
	toastType toastKind
	toastSeq  int

	// Save / Import modal state
	saveFromMarketplace bool
	saveSourceLabel     string
	saveStage           saveStage
	saveFocus         int // 0=branch input, 1=branch picker, 2=mode toggle, 3=message input
	branchInput       textinput.Model
	msgInput          textinput.Model
	saveMode          publisher.SaveMode
	loadingBranches   bool
	branchesErr       string
	remoteBranches    []git.RemoteBranch
	branchCursor      int
	saveProgressText  string
	saveResult        *publisher.SaveResult
	saveErr           string
	returnToSaveAfter bool

	// Config modal state
	configFocus       int // 0=repo input, 1=default branch input
	repoInput         textinput.Model
	defBranchInput    textinput.Model
	testingRepo       bool
	testRepoOK        bool
	testRepoMsg       string
	configErr         string

	// Directory modal state
	dirFocus   int // 0=input, 1=presets
	dirInput   textinput.Model
	dirPresets []string
	dirCursor  int
	dirErr     string
}

type scanFinishedMsg struct {
	dir string
	res skills.ScanResult
	err error
}

type branchesLoadedMsg struct {
	repoURL  string
	branches []git.RemoteBranch
	err      error
}

type repoBranchesLoadedMsg struct {
	repoURL  string
	repoRef  git.RepoRef
	branches []git.RemoteBranch
	err      error
}

type branchSkillsLoadedMsg struct {
	repoURL  string
	branch   string
	sha      string
	snapshot remote.BranchSnapshot
	err      error
}

type repoTestedMsg struct {
	repoURL  string
	branches []git.RemoteBranch
	err      error
}

type saveCompletedMsg struct {
	res publisher.SaveResult
	err error
}

type toastExpiredMsg struct {
	seq int
}

type cmdRunCompletedMsg struct {
	res remote.InstallRunResult
	err error
}

// NewModel builds an initialized TUI Model ready to run with tea.NewProgram.
func NewModel(opts Options) (Model, error) {
	homeDir := opts.HomeDir
	if homeDir == "" {
		h, err := state.HomeDir()
		if err != nil {
			return Model{}, err
		}
		homeDir = h
	} else {
		r, err := state.RealPath(homeDir)
		if err != nil {
			return Model{}, err
		}
		homeDir = r
	}

	cfg, err := state.LoadConfig(homeDir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return Model{}, err
		}
		cfg = &state.Config{SchemaVersion: state.SchemaVersion}
	}

	if strings.TrimSpace(opts.RepoOverride) != "" {
		if norm, nerr := git.NormalizeRepoURL(opts.RepoOverride); nerr == nil {
			cfg.RepoURL = norm.CloneURL
		} else {
			cfg.RepoURL = strings.TrimSpace(opts.RepoOverride)
		}
	}
	if strings.TrimSpace(opts.BranchDefault) != "" {
		cfg.DefaultBranch = strings.TrimSpace(opts.BranchDefault)
	}

	targetDir := strings.TrimSpace(opts.InitialDir)
	if targetDir == "" {
		targetDir = "."
	}
	if abs, rerr := state.RealPath(targetDir); rerr == nil {
		targetDir = abs
	}

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(colorPrimarySoft)

	fi := textinput.New()
	fi.Placeholder = "Filter by name, description, tag, or source..."
	fi.Prompt = "🔍 "
	fi.CharLimit = 80

	rfi := textinput.New()
	rfi.Placeholder = "Filter branch skills..."
	rfi.Prompt = "🔍 "
	rfi.CharLimit = 80

	bi := textinput.New()
	bi.Placeholder = "main or skills/new-branch"
	bi.CharLimit = 120
	bi.Prompt = "⎇  "

	mi := textinput.New()
	mi.Placeholder = "Commit message (optional)"
	mi.CharLimit = 160
	mi.Prompt = "✎  "

	ri := textinput.New()
	ri.Placeholder = "owner/repo, https://github.com/... or git@github.com:..."
	ri.CharLimit = 200
	ri.Prompt = "🔗 "

	dbi := textinput.New()
	dbi.Placeholder = "main (optional)"
	dbi.CharLimit = 100
	dbi.Prompt = "⎇  "

	di := textinput.New()
	di.Placeholder = "/path/to/folder or ~/.agents/skills"
	di.CharLimit = 256
	di.Prompt = "📁 "

	vp := viewport.New(60, 20)
	rvp := viewport.New(50, 16)
	mvp := viewport.New(50, 16)

	mfi := textinput.New()
	mfi.Placeholder = "Filter marketplace skills..."
	mfi.Prompt = "🔍 "
	mfi.CharLimit = 80

	mri := textinput.New()
	mri.Placeholder = "owner/repo, https://github.com/... or git@github.com:..."
	mri.CharLimit = 200
	mri.Prompt = "🏪 "

	mni := textinput.New()
	mni.Placeholder = "short alias (optional)"
	mni.CharLimit = 60
	mni.Prompt = "🏷  "

	mbi := textinput.New()
	mbi.Placeholder = "main (blank = default branch)"
	mbi.CharLimit = 100
	mbi.Prompt = "⎇  "

	initialMode := modeLocal
	if opts.StartInMarketplace {
		initialMode = modeMarketplace
	} else if opts.StartInRepo {
		initialMode = modeRepo
	}

	var repoRef git.RepoRef
	if strings.TrimSpace(cfg.RepoURL) != "" {
		if norm, nerr := git.NormalizeRepoURL(cfg.RepoURL); nerr == nil {
			repoRef = norm
		}
	}

	m := Model{
		homeDir:             homeDir,
		cfg:                 cfg,
		styles:              newStyles(),
		mode:                initialMode,
		targetDir:           targetDir,
		scanning:            !opts.StartInRepo && !opts.StartInMarketplace,
		selected:            make(map[string]bool),
		filterInput:         fi,
		viewport:            vp,
		spinner:             sp,
		rFocus:              repoFocusBranches,
		remoteRepoURL:       cfg.RepoURL,
		remoteRepoRef:       repoRef,
		loadingRepoBranches: opts.StartInRepo && strings.TrimSpace(cfg.RepoURL) != "",
		branchCache:         make(map[string]remote.BranchSnapshot),
		remoteSelected:      make(map[string]map[string]bool),
		remoteFilterInput:   rfi,
		remoteViewport:      rvp,
		mFocus:              marketFocusRepos,
		loadingMarketSkills: opts.StartInMarketplace && len(cfg.Marketplaces) > 0,
		marketCache:         make(map[string]remote.BranchSnapshot),
		marketSelected:      make(map[string]map[string]bool),
		marketFilterInput:   mfi,
		marketViewport:      mvp,
		marketRepoInput:     mri,
		marketNameInput:     mni,
		marketBranchInput:   mbi,
		branchInput:         bi,
		msgInput:            mi,
		saveMode:            publisher.ModeMerge,
		repoInput:           ri,
		defBranchInput:      dbi,
		dirInput:            di,
	}
	if opts.StartInMarketplace && len(cfg.Marketplaces) > 0 {
		m.activeMarketRepoURL = cfg.Marketplaces[0].RepoURL
	}
	return m, nil
}

// Init kicks off the spinner and initial local, repo, or marketplace load.
func (m Model) Init() tea.Cmd {
	if m.mode == modeMarketplace {
		if len(m.cfg.Marketplaces) > 0 {
			return tea.Batch(m.spinner.Tick, loadMarketplaceSkillsCmd(m.homeDir, m.cfg.Marketplaces[0]))
		}
		return m.spinner.Tick
	}
	if m.mode == modeRepo {
		if strings.TrimSpace(m.cfg.RepoURL) != "" {
			return tea.Batch(m.spinner.Tick, loadRepoBranchesCmd(m.cfg.RepoURL))
		}
		return m.spinner.Tick
	}
	return tea.Batch(
		m.spinner.Tick,
		scanDirCmd(m.targetDir),
	)
}

func scanDirCmd(dir string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := skills.Scan(ctx, dir)
		return scanFinishedMsg{dir: dir, res: res, err: err}
	}
}

func fetchBranchesCmd(repoURL string) tea.Cmd {
	return func() tea.Msg {
		norm, err := git.NormalizeRepoURL(repoURL)
		if err != nil {
			return branchesLoadedMsg{repoURL: repoURL, err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		branches, err := git.ListRemoteBranches(ctx, norm.CloneURL)
		return branchesLoadedMsg{repoURL: repoURL, branches: branches, err: err}
	}
}

func loadRepoBranchesCmd(repoURL string) tea.Cmd {
	return func() tea.Msg {
		norm, err := git.NormalizeRepoURL(repoURL)
		if err != nil {
			return repoBranchesLoadedMsg{repoURL: repoURL, err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		branches, err := git.ListRemoteBranches(ctx, norm.CloneURL)
		return repoBranchesLoadedMsg{
			repoURL:  repoURL,
			repoRef:  norm,
			branches: branches,
			err:      err,
		}
	}
}

func loadBranchSkillsCmd(homeDir, repoURL, branch, sha string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		snap, err := remote.FetchBranchSkills(ctx, homeDir, repoURL, branch)
		return branchSkillsLoadedMsg{
			repoURL:  repoURL,
			branch:   branch,
			sha:      sha,
			snapshot: snap,
			err:      err,
		}
	}
}

func testRepoCmd(repoURL string) tea.Cmd {
	return func() tea.Msg {
		norm, err := git.NormalizeRepoURL(repoURL)
		if err != nil {
			return repoTestedMsg{repoURL: repoURL, err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		branches, err := git.ListRemoteBranches(ctx, norm.CloneURL)
		return repoTestedMsg{repoURL: repoURL, branches: branches, err: err}
	}
}

func saveSkillsCmd(opts publisher.SaveOptions) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		res, err := publisher.Save(ctx, opts)
		return saveCompletedMsg{res: res, err: err}
	}
}

func runInstallCmd(workDir string, repo git.RepoRef, branch string, selected []skills.Skill, opts remote.InstallCmdOptions) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		res, err := remote.RunInstallCommand(ctx, workDir, repo, branch, selected, opts)
		return cmdRunCompletedMsg{res: res, err: err}
	}
}

func (m *Model) setToast(msg string, kind toastKind) tea.Cmd {
	m.toastSeq++
	m.toastMsg = msg
	m.toastType = kind
	seq := m.toastSeq
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg {
		return toastExpiredMsg{seq: seq}
	})
}

func (m Model) isSpinning() bool {
	return m.scanning ||
		m.loadingBranches ||
		m.loadingRepoBranches ||
		m.loadingBranchSkills ||
		m.loadingMarketSkills ||
		m.testingRepo ||
		m.cmdRunning ||
		(m.view == viewSaveModal && m.saveStage == saveStageRunning) ||
		(m.view == viewConfirmDeleteModal && m.deleteRunning)
}

// Update handles Bubble Tea messages, keyboard/mouse input, and async completions.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.syncLayoutSizes()
		m.refreshViewportContent(true)
		m.refreshRemoteViewportContent(true)
		m.refreshMarketViewportContent(true)
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		if m.isSpinning() {
			return m, cmd
		}
		return m, nil

	case toastExpiredMsg:
		if msg.seq == m.toastSeq {
			m.toastMsg = ""
		}
		return m, nil

	case scanFinishedMsg:
		if msg.dir != m.targetDir {
			return m, nil
		}
		m.scanning = false
		if msg.err != nil {
			m.scanErr = msg.err.Error()
			m.scanResult = skills.ScanResult{RootDir: m.targetDir}
			m.filteredIdx = nil
			m.cursor = 0
			m.refreshViewportContent(true)
			return m, m.setToast("Failed to scan folder", toastDanger)
		}
		m.scanErr = ""
		m.scanResult = msg.res
		m.targetDir = msg.res.RootDir
		m.pruneSelection()
		m.rebuildFilter()
		m.refreshViewportContent(true)
		if len(msg.res.Skills) == 0 {
			return m, m.setToast("No skills found in this folder", toastWarning)
		}
		return m, m.setToast(fmt.Sprintf("%d skill(s) detected in %s", len(msg.res.Skills), msg.res.Duration.Round(time.Millisecond)), toastSuccess)

	case branchesLoadedMsg:
		m.loadingBranches = false
		if msg.err != nil {
			m.branchesErr = msg.err.Error()
			m.remoteBranches = nil
			return m, nil
		}
		m.branchesErr = ""
		m.remoteBranches = msg.branches
		m.branchCursor = 0
		if strings.TrimSpace(m.branchInput.Value()) == "" {
			if m.cfg.DefaultBranch != "" {
				m.branchInput.SetValue(m.cfg.DefaultBranch)
			} else if len(m.remoteBranches) > 0 {
				m.branchInput.SetValue(m.remoteBranches[0].Name)
			} else {
				m.branchInput.SetValue("main")
			}
		}
		return m, nil

	case repoBranchesLoadedMsg:
		if msg.repoURL != m.cfg.RepoURL {
			return m, nil
		}
		m.loadingRepoBranches = false
		if msg.err != nil {
			m.repoBranchesErr = msg.err.Error()
			m.repoBranches = nil
			m.activeBranch = ""
			m.activeBranchSHA = ""
			m.remoteFilteredIdx = nil
			m.refreshRemoteViewportContent(true)
			return m, m.setToast("Failed to load repository branches", toastDanger)
		}
		m.repoBranchesErr = ""
		m.remoteRepoURL = msg.repoURL
		m.remoteRepoRef = msg.repoRef
		m.repoBranches = msg.branches
		m.repoBranchOffset = 0
		if len(m.repoBranches) == 0 {
			m.repoBranchCursor = 0
			m.activeBranch = ""
			m.activeBranchSHA = ""
			m.remoteFilteredIdx = nil
			m.refreshRemoteViewportContent(true)
			return m, m.setToast("Repository has no branches yet", toastWarning)
		}

		// Pick default branch if present, else current active if valid, else first branch.
		chosenIdx := 0
		targetName := m.activeBranch
		if targetName == "" {
			targetName = m.cfg.DefaultBranch
		}
		if targetName != "" {
			for i, b := range m.repoBranches {
				if b.Name == targetName {
					chosenIdx = i
					break
				}
			}
		}
		m.repoBranchCursor = chosenIdx
		m.ensureRepoBranchVisible()
		b := m.repoBranches[chosenIdx]
		return m.selectOrFetchBranch(b)

	case branchSkillsLoadedMsg:
		if msg.repoURL != m.cfg.RepoURL {
			return m, nil
		}
		if msg.branch != m.activeBranch {
			return m, nil
		}
		m.loadingBranchSkills = false
		if msg.err != nil {
			m.branchSkillsErr = msg.err.Error()
			m.remoteFilteredIdx = nil
			m.refreshRemoteViewportContent(true)
			return m, m.setToast(fmt.Sprintf("Failed to read branch %s", msg.branch), toastDanger)
		}
		m.branchSkillsErr = ""
		key := branchCacheKey(msg.branch, msg.sha)
		m.branchCache[key] = msg.snapshot
		m.activeBranchSHA = msg.sha
		m.rebuildRemoteFilter()
		m.refreshRemoteViewportContent(true)
		return m, m.setToast(fmt.Sprintf("%s: %d skill(s)", msg.branch, len(msg.snapshot.Scan.Skills)), toastSuccess)

	case repoTestedMsg:
		m.testingRepo = false
		if msg.err != nil {
			m.testRepoOK = false
			m.testRepoMsg = msg.err.Error()
			return m, nil
		}
		m.testRepoOK = true
		if len(msg.branches) == 0 {
			m.testRepoMsg = "Connection OK (empty repository, ready to create branches)"
		} else {
			m.testRepoMsg = fmt.Sprintf("Connection OK (%d remote branch(es))", len(msg.branches))
		}
		return m, nil

	case saveCompletedMsg:
		if msg.err != nil {
			m.saveStage = saveStageError
			m.saveErr = msg.err.Error()
			return m, nil
		}
		res := msg.res
		m.saveResult = &res
		m.saveStage = saveStageDone
		// Invalidate branch cache so switching to Repo mode sees the freshly pushed branch/skills.
		m.branchCache = make(map[string]remote.BranchSnapshot)
		m.remoteRepoURL = ""
		if res.Branch != "" && m.cfg.DefaultBranch == "" {
			m.cfg.DefaultBranch = res.Branch
			_ = state.SaveConfig(m.homeDir, m.cfg)
		}
		return m, nil

	case marketplaceLoadedMsg:
		if msg.repoURL != m.activeMarketRepoURL {
			return m, nil
		}
		m.loadingMarketSkills = false
		if msg.err != nil {
			m.marketSkillsErr = msg.err.Error()
			m.marketFilteredIdx = nil
			m.refreshMarketViewportContent(true)
			return m, m.setToast("Failed to load marketplace", toastDanger)
		}
		m.marketSkillsErr = ""
		m.marketCache[msg.repoURL] = msg.snapshot
		m.rebuildMarketFilter()
		m.refreshMarketViewportContent(true)
		return m, m.setToast(fmt.Sprintf("%s: %d skill(s)", msg.snapshot.Repo.Display, len(msg.snapshot.Scan.Skills)), toastSuccess)

	case deleteSkillsFinishedMsg:
		m.deleteRunning = false
		if msg.err != nil {
			m.deleteErr = msg.err.Error()
			return m, nil
		}
		m.view = viewMain
		m.branchCache = make(map[string]remote.BranchSnapshot)
		delete(m.remoteSelected, msg.res.Branch)
		m.loadingRepoBranches = true
		return m, tea.Batch(
			m.spinner.Tick,
			loadRepoBranchesCmd(m.cfg.RepoURL),
			m.setToast(fmt.Sprintf("Deleted %d skill(s) from %s", len(msg.res.DeletedSkills), msg.res.Branch), toastSuccess),
		)

	case deleteBranchFinishedMsg:
		m.deleteRunning = false
		if msg.err != nil {
			m.deleteErr = msg.err.Error()
			return m, nil
		}
		m.view = viewMain
		m.branchCache = make(map[string]remote.BranchSnapshot)
		delete(m.remoteSelected, msg.res.Branch)
		if m.activeBranch == msg.res.Branch {
			m.activeBranch = ""
			m.activeBranchSHA = ""
		}
		m.loadingRepoBranches = true
		return m, tea.Batch(
			m.spinner.Tick,
			loadRepoBranchesCmd(m.cfg.RepoURL),
			m.setToast(fmt.Sprintf("Deleted branch %q from repository", msg.res.Branch), toastSuccess),
		)

	case cmdRunCompletedMsg:
		m.cmdRunning = false
		if msg.err != nil {
			m.cmdRunResult = nil
			m.cmdRunErr = msg.err.Error()
			return m, m.setToast("Failed to run npx skills", toastDanger)
		}
		res := msg.res
		m.cmdRunErr = ""
		m.cmdRunResult = &res
		// Re-scan local directory so Local mode picks up newly installed skills immediately.
		return m, tea.Batch(
			scanDirCmd(m.targetDir),
			m.setToast("Installed skills in "+shortPathDisplay(res.WorkDir, 28), toastSuccess),
		)

	case tea.MouseMsg:
		if m.view == viewMain {
			switch m.mode {
			case modeRepo:
				return m.handleRepoMouse(msg)
			case modeMarketplace:
				return m.handleMarketplaceMouse(msg)
			default:
				return m.handleMainMouse(msg)
			}
		}
		return m, nil

	case tea.KeyMsg:
		switch m.view {
		case viewSaveModal:
			return m.updateSaveModal(msg)
		case viewConfigModal:
			return m.updateConfigModal(msg)
		case viewDirModal:
			return m.updateDirModal(msg)
		case viewHelpModal:
			return m.updateHelpModal(msg)
		case viewCmdModal:
			return m.updateCmdModal(msg)
		case viewAddMarketplaceModal:
			return m.updateAddMarketplaceModal(msg)
		case viewConfirmDeleteModal:
			return m.updateConfirmDeleteModal(msg)
		default:
			switch m.mode {
			case modeRepo:
				return m.updateRepoMode(msg)
			case modeMarketplace:
				return m.updateMarketplaceMode(msg)
			default:
				return m.updateMain(msg)
			}
		}
	}

	return m, nil
}

func (m Model) nextMode() (Model, tea.Cmd) {
	switch m.mode {
	case modeLocal:
		return m.switchToRepoMode()
	case modeRepo:
		return m.switchToMarketplaceMode()
	default:
		return m.switchToLocalMode()
	}
}

func (m Model) prevMode() (Model, tea.Cmd) {
	switch m.mode {
	case modeLocal:
		return m.switchToMarketplaceMode()
	case modeRepo:
		return m.switchToLocalMode()
	default:
		return m.switchToRepoMode()
	}
}

func (m Model) switchToRepoMode() (Model, tea.Cmd) {
	m.mode = modeRepo
	m.syncLayoutSizes()
	if strings.TrimSpace(m.cfg.RepoURL) == "" {
		return m, m.setToast("Press [c] to configure your GitHub repository", toastInfo)
	}
	if m.remoteRepoURL != m.cfg.RepoURL || (len(m.repoBranches) == 0 && !m.loadingRepoBranches) {
		m.loadingRepoBranches = true
		m.repoBranchesErr = ""
		return m, tea.Batch(m.spinner.Tick, loadRepoBranchesCmd(m.cfg.RepoURL))
	}
	m.refreshRemoteViewportContent(true)
	return m, nil
}

func (m Model) switchToLocalMode() (Model, tea.Cmd) {
	m.mode = modeLocal
	m.syncLayoutSizes()
	if len(m.scanResult.Skills) == 0 && !m.scanning && m.scanErr == "" {
		m.scanning = true
		return m, tea.Batch(m.spinner.Tick, scanDirCmd(m.targetDir))
	}
	m.refreshViewportContent(true)
	return m, nil
}

func (m Model) selectOrFetchBranch(b git.RemoteBranch) (Model, tea.Cmd) {
	m.activeBranch = b.Name
	m.activeBranchSHA = b.SHA
	m.branchSkillsErr = ""
	if _, ok := m.branchCache[branchCacheKey(b.Name, b.SHA)]; ok {
		m.loadingBranchSkills = false
		m.rebuildRemoteFilter()
		m.refreshRemoteViewportContent(true)
		return m, nil
	}
	m.loadingBranchSkills = true
	m.remoteFilteredIdx = nil
	m.remoteSkillCursor = 0
	m.remoteSkillOffset = 0
	m.refreshRemoteViewportContent(true)
	return m, tea.Batch(m.spinner.Tick, loadBranchSkillsCmd(m.homeDir, m.cfg.RepoURL, b.Name, b.SHA))
}

func (m Model) handleMainMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if m.focus == focusInspector {
			m.viewport.ScrollUp(3)
		} else {
			m.moveCursor(-1)
		}
		return m, nil
	case tea.MouseButtonWheelDown:
		if m.focus == focusInspector {
			m.viewport.ScrollDown(3)
		} else {
			m.moveCursor(1)
		}
		return m, nil
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		listW := m.listPanelWidth()
		if m.isWide() && msg.X >= listW+2 {
			m.focus = focusInspector
			return m, nil
		}
		const listItemsStartY = 7
		if msg.Y >= listItemsStartY && len(m.filteredIdx) > 0 {
			relY := msg.Y - listItemsStartY
			clickedRow := m.listOffset + (relY / 2)
			if clickedRow >= 0 && clickedRow < len(m.filteredIdx) {
				m.focus = focusList
				if clickedRow == m.cursor {
					m.toggleCurrentSelection()
				} else {
					m.cursor = clickedRow
					m.refreshViewportContent(true)
				}
			}
		}
		return m, nil
	}
	return m, nil
}

func (m Model) handleRepoMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		switch m.rFocus {
		case repoFocusBranches:
			return m.moveRepoBranchCursor(-1)
		case repoFocusInspector:
			m.remoteViewport.ScrollUp(3)
		default:
			m.moveRemoteSkillCursor(-1)
		}
		return m, nil
	case tea.MouseButtonWheelDown:
		switch m.rFocus {
		case repoFocusBranches:
			return m.moveRepoBranchCursor(1)
		case repoFocusInspector:
			m.remoteViewport.ScrollDown(3)
		default:
			m.moveRemoteSkillCursor(1)
		}
		return m, nil
	}
	return m, nil
}

func (m Model) updateMain(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if m.focus == focusFilter {
		switch key {
		case "esc":
			m.filterInput.SetValue("")
			m.filterInput.Blur()
			m.focus = focusList
			m.rebuildFilter()
			m.refreshViewportContent(true)
			return m, nil
		case "enter":
			m.filterInput.Blur()
			m.focus = focusList
			return m, nil
		}
		var cmd tea.Cmd
		m.filterInput, cmd = m.filterInput.Update(msg)
		m.rebuildFilter()
		m.refreshViewportContent(true)
		return m, cmd
	}

	switch key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "tab":
		return m.nextMode()
	case "shift+tab":
		return m.prevMode()
	case "?":
		m.view = viewHelpModal
		return m, nil
	case "/":
		m.focus = focusFilter
		m.filterInput.Focus()
		return m, textinput.Blink
	case "left", "h":
		m.focus = focusList
		return m, nil
	case "right", "l":
		m.focus = focusInspector
		return m, nil
	case "1":
		m.inspTab = tabOverview
		m.refreshViewportContent(true)
		return m, nil
	case "2":
		m.inspTab = tabFiles
		m.refreshViewportContent(true)
		return m, nil
	case "r":
		m.scanning = true
		m.scanErr = ""
		return m, tea.Batch(m.spinner.Tick, scanDirCmd(m.targetDir))
	case "D", "delete", "backspace":
		if m.rFocus == repoFocusBranches {
			return m.openDeleteBranchModal()
		}
		return m.openDeleteSkillsModal()
	case "c":
		return m.openConfigModal(false)
	case "d":
		return m.openDirModal()
	case "s", "enter":
		return m.openSaveModal()
	case " ", "x":
		m.toggleCurrentSelection()
		return m, nil
	case "a":
		m.toggleSelectAllFiltered()
		return m, nil
	case "u", "A":
		m.deselectAllLocal()
		return m, nil
	case "i":
		m.invertSelectionFiltered()
		return m, nil
	case "up", "k":
		if m.focus == focusInspector {
			m.viewport.ScrollUp(2)
		} else {
			m.moveCursor(-1)
		}
		return m, nil
	case "down", "j":
		if m.focus == focusInspector {
			m.viewport.ScrollDown(2)
		} else {
			m.moveCursor(1)
		}
		return m, nil
	case "g", "home":
		if m.focus == focusInspector {
			m.viewport.GotoTop()
		} else if len(m.filteredIdx) > 0 {
			m.cursor = 0
			m.ensureCursorVisible()
			m.refreshViewportContent(true)
		}
		return m, nil
	case "G", "end":
		if m.focus == focusInspector {
			m.viewport.GotoBottom()
		} else if len(m.filteredIdx) > 0 {
			m.cursor = len(m.filteredIdx) - 1
			m.ensureCursorVisible()
			m.refreshViewportContent(true)
		}
		return m, nil
	case "pgup", "ctrl+u":
		m.viewport.HalfPageUp()
		return m, nil
	case "pgdown", "ctrl+d":
		m.viewport.HalfPageDown()
		return m, nil
	case "esc":
		if m.filterInput.Value() != "" {
			m.filterInput.SetValue("")
			m.rebuildFilter()
			m.refreshViewportContent(true)
			return m, nil
		}
	}

	return m, nil
}

func (m Model) updateRepoMode(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if m.rFocus == repoFocusFilter {
		switch key {
		case "esc":
			m.remoteFilterInput.SetValue("")
			m.remoteFilterInput.Blur()
			m.rFocus = repoFocusSkills
			m.rebuildRemoteFilter()
			m.refreshRemoteViewportContent(true)
			return m, nil
		case "enter":
			m.remoteFilterInput.Blur()
			m.rFocus = repoFocusSkills
			return m, nil
		}
		var cmd tea.Cmd
		m.remoteFilterInput, cmd = m.remoteFilterInput.Update(msg)
		m.rebuildRemoteFilter()
		m.refreshRemoteViewportContent(true)
		return m, cmd
	}

	switch key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "tab":
		return m.nextMode()
	case "shift+tab":
		return m.prevMode()
	case "?":
		m.view = viewHelpModal
		return m, nil
	case "D", "delete", "backspace":
		if m.rFocus == repoFocusBranches {
			return m.openDeleteBranchModal()
		}
		return m.openDeleteSkillsModal()
	case "c":
		return m.openConfigModal(false)
	case "r":
		if strings.TrimSpace(m.cfg.RepoURL) == "" {
			return m, m.setToast("Configure a repository first with [c]", toastWarning)
		}
		m.branchCache = make(map[string]remote.BranchSnapshot)
		m.loadingRepoBranches = true
		m.repoBranchesErr = ""
		return m, tea.Batch(m.spinner.Tick, loadRepoBranchesCmd(m.cfg.RepoURL))
	case "/":
		m.rFocus = repoFocusFilter
		m.remoteFilterInput.Focus()
		return m, textinput.Blink
	case "left", "h":
		switch m.rFocus {
		case repoFocusSkills:
			m.rFocus = repoFocusBranches
		case repoFocusInspector:
			m.rFocus = repoFocusSkills
		}
		return m, nil
	case "right", "l":
		switch m.rFocus {
		case repoFocusBranches:
			if len(m.repoBranches) > 0 {
				b := m.repoBranches[m.repoBranchCursor]
				m2, cmd := m.selectOrFetchBranch(b)
				m2.rFocus = repoFocusSkills
				return m2, cmd
			}
			m.rFocus = repoFocusSkills
		case repoFocusSkills:
			m.rFocus = repoFocusInspector
		}
		return m, nil
	case "1":
		m.inspTab = tabOverview
		m.refreshRemoteViewportContent(true)
		return m, nil
	case "2":
		m.inspTab = tabFiles
		m.refreshRemoteViewportContent(true)
		return m, nil
	case "pgup", "ctrl+u":
		m.remoteViewport.HalfPageUp()
		return m, nil
	case "pgdown", "ctrl+d":
		m.remoteViewport.HalfPageDown()
		return m, nil
	case "g":
		m.cmdOpts.Global = !m.cmdOpts.Global
		return m, nil
	case "y":
		m.cmdOpts.Yes = !m.cmdOpts.Yes
		return m, nil
	case "o":
		m.cmdOpts.Copy = !m.cmdOpts.Copy
		return m, nil
	case "w":
		return m.copyRemoteInstallCommand()
	case "e":
		return m.executeNPXInstallCommand()
	case "p":
		if m.currentInstallCommand() == "" {
			return m, m.setToast("No skills on the active branch to install", toastWarning)
		}
		m.cmdRunResult = nil
		m.cmdRunErr = ""
		m.view = viewCmdModal
		return m, nil
	case "enter":
		if m.rFocus == repoFocusBranches && len(m.repoBranches) > 0 {
			b := m.repoBranches[m.repoBranchCursor]
			m2, cmd := m.selectOrFetchBranch(b)
			m2.rFocus = repoFocusSkills
			return m2, cmd
		}
		if m.currentInstallCommand() != "" {
			m.cmdRunResult = nil
			m.cmdRunErr = ""
			m.view = viewCmdModal
		}
		return m, nil
	case " ", "x":
		if m.rFocus == repoFocusBranches && len(m.repoBranches) > 0 {
			b := m.repoBranches[m.repoBranchCursor]
			return m.selectOrFetchBranch(b)
		}
		m.toggleRemoteCurrentSelection()
		return m, nil
	case "a":
		m.toggleRemoteSelectAllFiltered()
		return m, nil
	case "u", "A":
		m.deselectAllRemote()
		return m, nil
	case "i":
		m.invertRemoteSelectionFiltered()
		return m, nil
	case "up", "k":
		switch m.rFocus {
		case repoFocusBranches:
			return m.moveRepoBranchCursor(-1)
		case repoFocusInspector:
			m.remoteViewport.ScrollUp(2)
			return m, nil
		default:
			m.moveRemoteSkillCursor(-1)
			return m, nil
		}
	case "down", "j":
		switch m.rFocus {
		case repoFocusBranches:
			return m.moveRepoBranchCursor(1)
		case repoFocusInspector:
			m.remoteViewport.ScrollDown(2)
			return m, nil
		default:
			m.moveRemoteSkillCursor(1)
			return m, nil
		}
	case "esc":
		if m.remoteFilterInput.Value() != "" {
			m.remoteFilterInput.SetValue("")
			m.rebuildRemoteFilter()
			m.refreshRemoteViewportContent(true)
			return m, nil
		}
	}

	return m, nil
}

func (m Model) moveRepoBranchCursor(delta int) (Model, tea.Cmd) {
	if len(m.repoBranches) == 0 {
		return m, nil
	}
	next := clampInt(m.repoBranchCursor+delta, 0, len(m.repoBranches)-1)
	if next == m.repoBranchCursor {
		return m, nil
	}
	m.repoBranchCursor = next
	m.ensureRepoBranchVisible()
	b := m.repoBranches[m.repoBranchCursor]
	return m.selectOrFetchBranch(b)
}

func (m Model) copyRemoteInstallCommand() (Model, tea.Cmd) {
	cmdStr := m.currentInstallCommand()
	if cmdStr == "" {
		return m, m.setToast("No command to copy", toastWarning)
	}
	if err := clipboard.WriteAll(cmdStr); err != nil {
		m.cmdRunResult = nil
		m.cmdRunErr = ""
		m.view = viewCmdModal
		return m, m.setToast("Clipboard unavailable; opened command modal", toastWarning)
	}
	return m, m.setToast("Copied npx skills command to clipboard", toastSuccess)
}

func (m Model) executeNPXInstallCommand() (Model, tea.Cmd) {
	chosen, _ := m.selectedRemoteSkills()
	if len(chosen) == 0 || m.activeBranch == "" {
		return m, m.setToast("No skills selected to install", toastWarning)
	}
	if !m.cmdOpts.Yes {
		return m, m.setToast("Enable -y ([y]) first to run npx skills directly", toastWarning)
	}
	ref := m.remoteRepoRef
	if ref.CloneURL == "" && strings.TrimSpace(m.cfg.RepoURL) != "" {
		if norm, err := git.NormalizeRepoURL(m.cfg.RepoURL); err == nil {
			ref = norm
		}
	}
	m.cmdRunning = true
	m.cmdRunResult = nil
	m.cmdRunErr = ""
	m.view = viewCmdModal
	return m, tea.Batch(m.spinner.Tick, runInstallCmd(m.targetDir, ref, m.activeBranch, chosen, m.cmdOpts))
}

func (m Model) updateCmdModal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if m.cmdRunning {
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		return m, nil
	}

	switch key {
	case "esc", "q", "p":
		m.cmdRunResult = nil
		m.cmdRunErr = ""
		m.view = viewMain
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	case "g":
		m.cmdOpts.Global = !m.cmdOpts.Global
		m.cmdRunResult = nil
		m.cmdRunErr = ""
		return m, nil
	case "y":
		m.cmdOpts.Yes = !m.cmdOpts.Yes
		m.cmdRunResult = nil
		m.cmdRunErr = ""
		return m, nil
	case "o":
		m.cmdOpts.Copy = !m.cmdOpts.Copy
		m.cmdRunResult = nil
		m.cmdRunErr = ""
		return m, nil
	case "e":
		return m.executeNPXInstallCommand()
	case "w", "enter":
		if m.cmdRunResult != nil {
			m.cmdRunResult = nil
			m.cmdRunErr = ""
			m.view = viewMain
			return m, nil
		}
		cmdStr := m.currentInstallCommand()
		if cmdStr == "" {
			return m, nil
		}
		if err := clipboard.WriteAll(cmdStr); err != nil {
			return m, m.setToast("Clipboard unavailable; copy the command manually", toastWarning)
		}
		m.view = viewMain
		return m, m.setToast("Copied npx skills command to clipboard", toastSuccess)
	}
	return m, nil
}

func (m Model) openSaveModal() (Model, tea.Cmd) {
	if len(m.scanResult.Skills) == 0 {
		return m, m.setToast("No skills to save in this directory", toastWarning)
	}
	if strings.TrimSpace(m.cfg.RepoURL) == "" {
		m2, cmd := m.openConfigModal(true)
		return m2, tea.Batch(cmd, m.setToast("Configure your GitHub repository first", toastInfo))
	}

	selectedSkills := m.selectedSkills()
	if len(selectedSkills) == 0 {
		if cur, ok := m.currentSkill(); ok {
			m.selected[cur.ID] = true
			selectedSkills = []skills.Skill{cur}
		} else {
			return m, m.setToast("Select at least one skill", toastWarning)
		}
	}

	m.saveFromMarketplace = false
	m.saveSourceLabel = ""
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

	defaultBranch := strings.TrimSpace(m.cfg.DefaultBranch)
	m.branchInput.SetValue(defaultBranch)
	m.branchInput.Focus()
	m.branchInput.CursorEnd()

	ids := make([]string, 0, len(selectedSkills))
	for _, sk := range selectedSkills {
		ids = append(ids, sk.ID)
	}
	m.msgInput.SetValue("")
	m.msgInput.Placeholder = publisher.DefaultCommitMessage(ids)
	m.msgInput.Blur()

	return m, tea.Batch(textinput.Blink, m.spinner.Tick, fetchBranchesCmd(m.cfg.RepoURL))
}

func (m Model) updateSaveModal(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()

	if m.saveStage == saveStageRunning {
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		return m, nil
	}

	if m.saveStage == saveStageDone {
		switch key {
		case "esc", "enter", "q":
			m.view = viewMain
			return m, m.setToast("Skills published to GitHub", toastSuccess)
		case "ctrl+c":
			return m, tea.Quit
		}
		return m, nil
	}

	if m.saveStage == saveStageError {
		switch key {
		case "esc":
			m.view = viewMain
			return m, nil
		case "enter", "r":
			m.saveStage = saveStageForm
			m.saveErr = ""
			m.saveFocus = 0
			m.branchInput.Focus()
			return m, textinput.Blink
		case "ctrl+c":
			return m, tea.Quit
		}
		return m, nil
	}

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
		m.saveFocus = (m.saveFocus + delta + 4) % 4
		m.syncSaveModalFocus()
		if m.saveFocus == 0 || m.saveFocus == 3 {
			return m, textinput.Blink
		}
		return m, nil
	case "ctrl+r":
		m.loadingBranches = true
		m.branchesErr = ""
		return m, tea.Batch(m.spinner.Tick, fetchBranchesCmd(m.cfg.RepoURL))
	case "ctrl+g":
		m2, cmd := m.openConfigModal(true)
		return m2, cmd
	case "enter", "ctrl+s":
		if m.saveFocus == 1 && len(m.remoteBranches) > 0 && key == "enter" {
			m.branchInput.SetValue(m.remoteBranches[m.branchCursor].Name)
			m.saveFocus = 0
			m.syncSaveModalFocus()
			return m, textinput.Blink
		}
		return m.executeSaveFromModal()
	}

	switch m.saveFocus {
	case 0:
		var cmd tea.Cmd
		m.branchInput, cmd = m.branchInput.Update(msg)
		return m, cmd
	case 1:
		if len(m.remoteBranches) > 0 {
			switch key {
			case "up", "k":
				if m.branchCursor > 0 {
					m.branchCursor--
				}
			case "down", "j":
				if m.branchCursor < len(m.remoteBranches)-1 {
					m.branchCursor++
				}
			case " ":
				m.branchInput.SetValue(m.remoteBranches[m.branchCursor].Name)
			}
		}
		return m, nil
	case 2:
		if key == "left" || key == "right" || key == " " || key == "h" || key == "l" {
			if m.saveMode == publisher.ModeMerge {
				m.saveMode = publisher.ModeReplace
			} else {
				m.saveMode = publisher.ModeMerge
			}
		}
		return m, nil
	case 3:
		var cmd tea.Cmd
		m.msgInput, cmd = m.msgInput.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m *Model) syncSaveModalFocus() {
	m.branchInput.Blur()
	m.msgInput.Blur()
	if m.saveFocus == 0 {
		m.branchInput.Focus()
	} else if m.saveFocus == 3 {
		m.msgInput.Focus()
	}
}

func (m Model) executeSaveFromModal() (Model, tea.Cmd) {
	branch := strings.TrimSpace(m.branchInput.Value())
	if branch == "" {
		m.saveErr = "Enter a target branch name (e.g. main)"
		m.saveStage = saveStageError
		return m, nil
	}

	if m.saveFromMarketplace {
		snap, ok := m.activeMarketplaceSnapshot()
		chosen, _ := m.selectedMarketplaceSkills()
		if !ok || len(chosen) == 0 {
			m.saveErr = "No skills selected to import"
			m.saveStage = saveStageError
			return m, nil
		}
		ids := make([]string, 0, len(chosen))
		for _, sk := range chosen {
			ids = append(ids, sk.ID)
		}
		m.saveStage = saveStageRunning
		m.saveErr = ""
		m.saveProgressText = fmt.Sprintf("Importing %d skill(s) from %s to %s (%s)...", len(ids), snap.Repo.Display, m.repoDisplay(), branch)

		opts := publisher.ImportOptions{
			HomeDir:       m.homeDir,
			SourceRepoURL: snap.Repo.CloneURL,
			SourceBranch:  snap.Branch,
			SkillIDs:      ids,
			DestRepoURL:   m.cfg.RepoURL,
			DestBranch:    branch,
			Message:       strings.TrimSpace(m.msgInput.Value()),
			Mode:          m.saveMode,
		}
		return m, tea.Batch(m.spinner.Tick, importFromMarketplaceCmd(opts))
	}

	selected := m.selectedSkills()
	if len(selected) == 0 {
		m.saveErr = "No skills selected"
		m.saveStage = saveStageError
		return m, nil
	}

	m.saveStage = saveStageRunning
	m.saveErr = ""
	m.saveProgressText = fmt.Sprintf("Publishing %d skill(s) to %s (%s)...", len(selected), m.repoDisplay(), branch)

	opts := publisher.SaveOptions{
		HomeDir: m.homeDir,
		RepoURL: m.cfg.RepoURL,
		Branch:  branch,
		Skills:  selected,
		Message: strings.TrimSpace(m.msgInput.Value()),
		Mode:    m.saveMode,
	}
	return m, tea.Batch(m.spinner.Tick, saveSkillsCmd(opts))
}

func (m Model) openConfigModal(returnToSave bool) (Model, tea.Cmd) {
	m.view = viewConfigModal
	m.configFocus = 0
	m.configErr = ""
	m.testingRepo = false
	m.testRepoOK = false
	m.testRepoMsg = ""
	m.returnToSaveAfter = returnToSave

	m.repoInput.SetValue(m.cfg.RepoURL)
	m.repoInput.Focus()
	m.repoInput.CursorEnd()

	m.defBranchInput.SetValue(m.cfg.DefaultBranch)
	m.defBranchInput.Blur()

	return m, textinput.Blink
}

func (m Model) updateConfigModal(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		m.returnToSaveAfter = false
		m.view = viewMain
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	case "tab", "shift+tab":
		m.configFocus = (m.configFocus + 1) % 2
		m.repoInput.Blur()
		m.defBranchInput.Blur()
		if m.configFocus == 0 {
			m.repoInput.Focus()
		} else {
			m.defBranchInput.Focus()
		}
		return m, textinput.Blink
	case "ctrl+t":
		rawRepo := strings.TrimSpace(m.repoInput.Value())
		if rawRepo == "" {
			m.configErr = "Enter the GitHub repository first"
			return m, nil
		}
		m.configErr = ""
		m.testingRepo = true
		m.testRepoMsg = ""
		return m, tea.Batch(m.spinner.Tick, testRepoCmd(rawRepo))
	case "enter":
		rawRepo := strings.TrimSpace(m.repoInput.Value())
		norm, err := git.NormalizeRepoURL(rawRepo)
		if err != nil {
			m.configErr = err.Error()
			return m, nil
		}
		defBranch := strings.TrimSpace(m.defBranchInput.Value())
		if defBranch != "" {
			if err := git.CheckBranchName(context.Background(), defBranch); err != nil {
				m.configErr = err.Error()
				return m, nil
			}
		}
		repoChanged := m.cfg.RepoURL != norm.CloneURL
		m.cfg.RepoURL = norm.CloneURL
		m.cfg.DefaultBranch = defBranch
		m.remoteRepoRef = norm
		if err := state.SaveConfig(m.homeDir, m.cfg); err != nil {
			m.configErr = err.Error()
			return m, nil
		}
		if repoChanged {
			m.branchCache = make(map[string]remote.BranchSnapshot)
			m.remoteRepoURL = ""
			m.repoBranches = nil
			m.activeBranch = ""
			m.activeBranchSHA = ""
		}
		goToSave := m.returnToSaveAfter
		m.returnToSaveAfter = false
		if goToSave {
			if m.saveFromMarketplace {
				m2, cmd := m.openImportModal()
				return m2, tea.Batch(cmd, m.setToast("Repository saved: "+norm.Display, toastSuccess))
			}
			m2, cmd := m.openSaveModal()
			return m2, tea.Batch(cmd, m.setToast("Repository saved: "+norm.Display, toastSuccess))
		}
		m.view = viewMain
		if m.mode == modeRepo {
			m.loadingRepoBranches = true
			m.repoBranchesErr = ""
			return m, tea.Batch(m.spinner.Tick, loadRepoBranchesCmd(m.cfg.RepoURL), m.setToast("Repository configured: "+norm.Display, toastSuccess))
		}
		return m, m.setToast("Repository configured: "+norm.Display, toastSuccess)
	}

	var cmd tea.Cmd
	if m.configFocus == 0 {
		m.repoInput, cmd = m.repoInput.Update(msg)
	} else {
		m.defBranchInput, cmd = m.defBranchInput.Update(msg)
	}
	return m, cmd
}

func (m Model) openDirModal() (Model, tea.Cmd) {
	m.view = viewDirModal
	m.dirFocus = 0
	m.dirErr = ""
	m.dirCursor = 0
	m.dirInput.SetValue(m.targetDir)
	m.dirInput.Focus()
	m.dirInput.CursorEnd()

	candidates := []string{".", "~/.agents/skills", "~/.claude/skills", "~/.opencode/skills", "~/.codex/skills", "~/.gemini/skills"}
	var presets []string
	seen := make(map[string]bool)
	for _, c := range candidates {
		resolved, err := state.RealPath(c)
		if err != nil {
			continue
		}
		if info, err := os.Stat(resolved); err == nil && info.IsDir() {
			if !seen[resolved] {
				seen[resolved] = true
				presets = append(presets, c)
			}
		}
	}
	m.dirPresets = presets
	return m, textinput.Blink
}

func (m Model) updateDirModal(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		m.view = viewMain
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	case "tab", "shift+tab":
		if len(m.dirPresets) > 0 {
			m.dirFocus = (m.dirFocus + 1) % 2
			if m.dirFocus == 0 {
				m.dirInput.Focus()
				return m, textinput.Blink
			}
			m.dirInput.Blur()
		}
		return m, nil
	case "enter":
		chosen := strings.TrimSpace(m.dirInput.Value())
		if m.dirFocus == 1 && len(m.dirPresets) > 0 {
			chosen = m.dirPresets[m.dirCursor]
		}
		if chosen == "" {
			chosen = "."
		}
		resolved, err := state.RealPath(chosen)
		if err != nil {
			m.dirErr = err.Error()
			return m, nil
		}
		info, err := os.Stat(resolved)
		if err != nil || !info.IsDir() {
			m.dirErr = fmt.Sprintf("Path %q does not exist or is not a directory", chosen)
			return m, nil
		}
		m.targetDir = resolved
		m.scanning = true
		m.scanErr = ""
		m.view = viewMain
		return m, tea.Batch(m.spinner.Tick, scanDirCmd(m.targetDir))
	}

	if m.dirFocus == 1 && len(m.dirPresets) > 0 {
		switch key {
		case "up", "k":
			if m.dirCursor > 0 {
				m.dirCursor--
				m.dirInput.SetValue(m.dirPresets[m.dirCursor])
			}
		case "down", "j":
			if m.dirCursor < len(m.dirPresets)-1 {
				m.dirCursor++
				m.dirInput.SetValue(m.dirPresets[m.dirCursor])
			}
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.dirInput, cmd = m.dirInput.Update(msg)
	return m, cmd
}

func (m Model) updateHelpModal(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "?", "enter", "q":
		m.view = viewMain
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) pruneSelection() {
	valid := make(map[string]bool, len(m.scanResult.Skills))
	for _, sk := range m.scanResult.Skills {
		valid[sk.ID] = true
	}
	for id := range m.selected {
		if !valid[id] {
			delete(m.selected, id)
		}
	}
}

func (m *Model) rebuildFilter() {
	q := strings.ToLower(strings.TrimSpace(m.filterInput.Value()))
	var idxs []int
	for i, sk := range m.scanResult.Skills {
		if q == "" || skillMatchesQuery(sk, q) {
			idxs = append(idxs, i)
		}
	}
	m.filteredIdx = idxs
	if len(m.filteredIdx) == 0 {
		m.cursor = 0
		m.listOffset = 0
		return
	}
	m.cursor = clampInt(m.cursor, 0, len(m.filteredIdx)-1)
	m.ensureCursorVisible()
}

func (m Model) activeSnapshot() (remote.BranchSnapshot, bool) {
	if m.activeBranch == "" {
		return remote.BranchSnapshot{}, false
	}
	snap, ok := m.branchCache[branchCacheKey(m.activeBranch, m.activeBranchSHA)]
	return snap, ok
}

func (m *Model) rebuildRemoteFilter() {
	snap, ok := m.activeSnapshot()
	if !ok {
		m.remoteFilteredIdx = nil
		m.remoteSkillCursor = 0
		m.remoteSkillOffset = 0
		return
	}
	q := strings.ToLower(strings.TrimSpace(m.remoteFilterInput.Value()))
	var idxs []int
	for i, sk := range snap.Scan.Skills {
		if q == "" || skillMatchesQuery(sk, q) {
			idxs = append(idxs, i)
		}
	}
	m.remoteFilteredIdx = idxs
	if len(m.remoteFilteredIdx) == 0 {
		m.remoteSkillCursor = 0
		m.remoteSkillOffset = 0
		return
	}
	m.remoteSkillCursor = clampInt(m.remoteSkillCursor, 0, len(m.remoteFilteredIdx)-1)
	m.ensureRemoteSkillVisible()
}

func skillMatchesQuery(sk skills.Skill, q string) bool {
	if strings.Contains(strings.ToLower(sk.ID), q) ||
		strings.Contains(strings.ToLower(sk.Name), q) ||
		strings.Contains(strings.ToLower(sk.Description), q) ||
		strings.Contains(strings.ToLower(sk.RelPath), q) {
		return true
	}
	for _, s := range sk.Sources {
		if strings.Contains(strings.ToLower(s), q) {
			return true
		}
	}
	for _, t := range sk.Tags {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	return false
}

func (m *Model) moveCursor(delta int) {
	if len(m.filteredIdx) == 0 {
		return
	}
	m.cursor = clampInt(m.cursor+delta, 0, len(m.filteredIdx)-1)
	m.ensureCursorVisible()
	m.refreshViewportContent(true)
}

func (m *Model) moveRemoteSkillCursor(delta int) {
	if len(m.remoteFilteredIdx) == 0 {
		return
	}
	m.remoteSkillCursor = clampInt(m.remoteSkillCursor+delta, 0, len(m.remoteFilteredIdx)-1)
	m.ensureRemoteSkillVisible()
	m.refreshRemoteViewportContent(true)
}

func (m *Model) toggleCurrentSelection() {
	sk, ok := m.currentSkill()
	if !ok {
		return
	}
	if m.selected[sk.ID] {
		delete(m.selected, sk.ID)
	} else {
		m.selected[sk.ID] = true
	}
}

func (m *Model) toggleSelectAllFiltered() {
	if len(m.filteredIdx) == 0 {
		return
	}
	allSelected := true
	for _, idx := range m.filteredIdx {
		if !m.selected[m.scanResult.Skills[idx].ID] {
			allSelected = false
			break
		}
	}
	for _, idx := range m.filteredIdx {
		id := m.scanResult.Skills[idx].ID
		if allSelected {
			delete(m.selected, id)
		} else {
			m.selected[id] = true
		}
	}
}

func (m *Model) deselectAllLocal() {
	clear(m.selected)
}

func (m *Model) invertSelectionFiltered() {
	for _, idx := range m.filteredIdx {
		id := m.scanResult.Skills[idx].ID
		if m.selected[id] {
			delete(m.selected, id)
		} else {
			m.selected[id] = true
		}
	}
}

func (m *Model) remoteBranchSelectionMap() map[string]bool {
	if m.activeBranch == "" {
		return nil
	}
	sel, ok := m.remoteSelected[m.activeBranch]
	if !ok {
		sel = make(map[string]bool)
		m.remoteSelected[m.activeBranch] = sel
	}
	return sel
}

func (m *Model) toggleRemoteCurrentSelection() {
	sk, ok := m.currentRemoteSkill()
	if !ok {
		return
	}
	sel := m.remoteBranchSelectionMap()
	if sel == nil {
		return
	}
	if sel[sk.ID] {
		delete(sel, sk.ID)
	} else {
		sel[sk.ID] = true
	}
}

func (m *Model) toggleRemoteSelectAllFiltered() {
	snap, ok := m.activeSnapshot()
	if !ok || len(m.remoteFilteredIdx) == 0 {
		return
	}
	sel := m.remoteBranchSelectionMap()
	allSelected := true
	for _, idx := range m.remoteFilteredIdx {
		if !sel[snap.Scan.Skills[idx].ID] {
			allSelected = false
			break
		}
	}
	for _, idx := range m.remoteFilteredIdx {
		id := snap.Scan.Skills[idx].ID
		if allSelected {
			delete(sel, id)
		} else {
			sel[id] = true
		}
	}
}

func (m *Model) deselectAllRemote() {
	if m.activeBranch == "" {
		return
	}
	delete(m.remoteSelected, m.activeBranch)
}

func (m *Model) invertRemoteSelectionFiltered() {
	snap, ok := m.activeSnapshot()
	if !ok {
		return
	}
	sel := m.remoteBranchSelectionMap()
	for _, idx := range m.remoteFilteredIdx {
		id := snap.Scan.Skills[idx].ID
		if sel[id] {
			delete(sel, id)
		} else {
			sel[id] = true
		}
	}
}

func (m Model) currentSkill() (skills.Skill, bool) {
	if len(m.filteredIdx) == 0 || m.cursor < 0 || m.cursor >= len(m.filteredIdx) {
		return skills.Skill{}, false
	}
	return m.scanResult.Skills[m.filteredIdx[m.cursor]], true
}

func (m Model) currentRemoteSkill() (skills.Skill, bool) {
	snap, ok := m.activeSnapshot()
	if !ok || len(m.remoteFilteredIdx) == 0 || m.remoteSkillCursor < 0 || m.remoteSkillCursor >= len(m.remoteFilteredIdx) {
		return skills.Skill{}, false
	}
	return snap.Scan.Skills[m.remoteFilteredIdx[m.remoteSkillCursor]], true
}

func (m Model) selectedSkills() []skills.Skill {
	var out []skills.Skill
	for _, sk := range m.scanResult.Skills {
		if m.selected[sk.ID] {
			out = append(out, sk)
		}
	}
	return out
}

func (m Model) selectedRemoteSkills() ([]skills.Skill, bool) {
	snap, ok := m.activeSnapshot()
	if !ok || len(snap.Scan.Skills) == 0 {
		return nil, false
	}
	selMap := m.remoteSelected[m.activeBranch]
	var chosen []skills.Skill
	for _, sk := range snap.Scan.Skills {
		if selMap[sk.ID] {
			chosen = append(chosen, sk)
		}
	}
	if len(chosen) > 0 {
		return chosen, false
	}
	if cur, hasCur := m.currentRemoteSkill(); hasCur {
		return []skills.Skill{cur}, true
	}
	return nil, false
}

func (m Model) currentInstallCommand() string {
	chosen, _ := m.selectedRemoteSkills()
	if len(chosen) == 0 || m.activeBranch == "" {
		return ""
	}
	ref := m.remoteRepoRef
	if ref.CloneURL == "" && strings.TrimSpace(m.cfg.RepoURL) != "" {
		if norm, err := git.NormalizeRepoURL(m.cfg.RepoURL); err == nil {
			ref = norm
		}
	}
	return remote.BuildInstallCommand(ref, m.activeBranch, chosen, m.cmdOpts)
}

func (m Model) repoDisplay() string {
	if strings.TrimSpace(m.cfg.RepoURL) == "" {
		return ""
	}
	if norm, err := git.NormalizeRepoURL(m.cfg.RepoURL); err == nil {
		return norm.Display
	}
	return m.cfg.RepoURL
}

func (m Model) isWide() bool {
	return m.width >= 94
}

func (m Model) bodyHeight() int {
	// Header = 3 lines, Footer = 2 lines
	h := m.height - 5
	if h < 8 {
		return 8
	}
	return h
}

func (m Model) repoBodyHeight() int {
	// Header (3) + Command Dock (5) + Footer (1) -> reserve 10 lines overhead
	h := m.height - 10
	if h < 6 {
		return 6
	}
	return h
}

func (m Model) listPanelWidth() int {
	if !m.isWide() {
		return clampInt(m.width, 30, 120)
	}
	w := int(float64(m.width) * 0.42)
	return clampInt(w, 34, 56)
}

func (m Model) inspectorPanelWidth() int {
	if !m.isWide() {
		return clampInt(m.width, 30, 120)
	}
	return clampInt(m.width-m.listPanelWidth(), 38, 140)
}

func (m Model) repoColWidths() (branchW, skillW, inspW int) {
	if m.width >= 106 {
		branchW = clampInt(int(float64(m.width)*0.24), 24, 34)
		skillW = clampInt(int(float64(m.width)*0.34), 32, 46)
		inspW = clampInt(m.width-branchW-skillW, 36, 120)
		return branchW, skillW, inspW
	}
	if m.width >= 76 {
		if m.rFocus == repoFocusBranches {
			branchW = clampInt(int(float64(m.width)*0.40), 24, 38)
			skillW = m.width - branchW
			return branchW, skillW, 0
		}
		skillW = clampInt(int(float64(m.width)*0.44), 30, 44)
		inspW = m.width - skillW
		return 0, skillW, inspW
	}
	switch m.rFocus {
	case repoFocusBranches:
		return m.width, 0, 0
	case repoFocusInspector:
		return 0, 0, m.width
	default:
		return 0, m.width, 0
	}
}

func (m Model) visibleListItems() int {
	avail := m.bodyHeight() - 6
	items := avail / 3
	if items < 2 {
		return 2
	}
	return items
}

func (m Model) visibleRepoBranches() int {
	avail := m.repoBodyHeight() - 5
	items := avail / 2
	if items < 2 {
		return 2
	}
	return items
}

func (m Model) visibleRepoSkills() int {
	avail := m.repoBodyHeight() - 6
	items := avail / 3
	if items < 2 {
		return 2
	}
	return items
}

func (m *Model) ensureCursorVisible() {
	vis := m.visibleListItems()
	if m.cursor < m.listOffset {
		m.listOffset = m.cursor
	}
	if m.cursor >= m.listOffset+vis {
		m.listOffset = m.cursor - vis + 1
	}
	if m.listOffset < 0 {
		m.listOffset = 0
	}
}

func (m *Model) ensureRepoBranchVisible() {
	vis := m.visibleRepoBranches()
	if m.repoBranchCursor < m.repoBranchOffset {
		m.repoBranchOffset = m.repoBranchCursor
	}
	if m.repoBranchCursor >= m.repoBranchOffset+vis {
		m.repoBranchOffset = m.repoBranchCursor - vis + 1
	}
	if m.repoBranchOffset < 0 {
		m.repoBranchOffset = 0
	}
}

func (m *Model) ensureRemoteSkillVisible() {
	vis := m.visibleRepoSkills()
	if m.remoteSkillCursor < m.remoteSkillOffset {
		m.remoteSkillOffset = m.remoteSkillCursor
	}
	if m.remoteSkillCursor >= m.remoteSkillOffset+vis {
		m.remoteSkillOffset = m.remoteSkillCursor - vis + 1
	}
	if m.remoteSkillOffset < 0 {
		m.remoteSkillOffset = 0
	}
}

func (m *Model) syncLayoutSizes() {
	if m.width <= 0 || m.height <= 0 {
		return
	}
	inspInnerW := clampInt(m.inspectorPanelWidth()-4, 24, 120)
	vpH := clampInt(m.bodyHeight()-8, 4, 80)
	m.viewport.Width = inspInnerW
	m.viewport.Height = vpH
	m.filterInput.Width = clampInt(m.listPanelWidth()-8, 14, 48)

	_, skillW, rInspW := m.repoColWidths()
	if rInspW <= 0 {
		rInspW = m.width
	}
	m.remoteViewport.Width = clampInt(rInspW-4, 22, 120)
	m.remoteViewport.Height = clampInt(m.repoBodyHeight()-8, 4, 80)
	if skillW <= 0 {
		skillW = 36
	}
	m.remoteFilterInput.Width = clampInt(skillW-8, 14, 42)

	_, mSkillW, mInspW := m.marketColWidths()
	if mInspW <= 0 {
		mInspW = m.width
	}
	m.marketViewport.Width = clampInt(mInspW-4, 22, 120)
	m.marketViewport.Height = clampInt(m.bodyHeight()-8, 4, 80)
	if mSkillW <= 0 {
		mSkillW = 36
	}
	m.marketFilterInput.Width = clampInt(mSkillW-8, 14, 42)
}

func (m *Model) refreshViewportContent(resetScroll bool) {
	if m.viewport.Width <= 0 {
		m.viewport.Width = 50
	}
	sk, ok := m.currentSkill()
	if !ok {
		m.viewport.SetContent("")
		return
	}
	if m.inspTab == tabFiles {
		m.viewport.SetContent(renderFilesTab(sk, m.viewport.Width))
	} else {
		m.viewport.SetContent(renderOverviewTab(sk, m.viewport.Width))
	}
	if resetScroll {
		m.viewport.GotoTop()
	}
}

func (m *Model) refreshRemoteViewportContent(resetScroll bool) {
	if m.remoteViewport.Width <= 0 {
		m.remoteViewport.Width = 44
	}
	sk, ok := m.currentRemoteSkill()
	if !ok {
		m.remoteViewport.SetContent("")
		return
	}
	if m.inspTab == tabFiles {
		m.remoteViewport.SetContent(renderFilesTab(sk, m.remoteViewport.Width))
	} else {
		m.remoteViewport.SetContent(renderOverviewTab(sk, m.remoteViewport.Width))
	}
	if resetScroll {
		m.remoteViewport.GotoTop()
	}
}

func branchCacheKey(branch, sha string) string {
	return branch + "@" + sha
}
