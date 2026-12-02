// Package cli wires the Cobra command tree, TUI launch, flags, and exit code mapping.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/mosr-cli/mosr/internal/errs"
	"github.com/mosr-cli/mosr/internal/git"
	"github.com/mosr-cli/mosr/internal/publisher"
	"github.com/mosr-cli/mosr/internal/remote"
	"github.com/mosr-cli/mosr/internal/skills"
	"github.com/mosr-cli/mosr/internal/state"
	"github.com/mosr-cli/mosr/internal/tui"
)

// Version is set at build time via ldflags.
var Version = "dev"

// Execute runs the MOSR CLI with explicit args and writers, returning the process exit code.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	err := run(ctx, args, stdout, stderr)
	if err == nil {
		return errs.ExitOK
	}
	fmt.Fprintln(stderr, "Error:", err.Error())
	return errs.ExitCode(err)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}

	var repoFlag, branchFlag string

	rootCmd := &cobra.Command{
		Use:           "mosr [directory]",
		Short:         "MOSR (My Own Skill Repository) — scan, inspect, import, and manage Agent Skills with a modern TUI",
		Version:       Version,
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, cmdArgs []string) error {
			if !isInteractiveTTY() {
				return errs.Usagef("an interactive terminal is required for the TUI (use `mosr scan` or `mosr save` in scripts)")
			}
			dir := "."
			if len(cmdArgs) == 1 {
				dir = cmdArgs[0]
			}
			m, err := tui.NewModel(tui.Options{
				InitialDir:    dir,
				RepoOverride:  repoFlag,
				BranchDefault: branchFlag,
			})
			if err != nil {
				return err
			}
			p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
			_, err = p.Run()
			return err
		},
	}

	rootCmd.SetOut(stdout)
	rootCmd.SetErr(stderr)
	rootCmd.SetArgs(args)
	rootCmd.Flags().StringVar(&repoFlag, "repo", "", "Target GitHub repository (owner/repo or URL)")
	rootCmd.Flags().StringVar(&branchFlag, "branch", "", "Default branch when saving in the TUI")

	rootCmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return errs.Usagef("%v", err)
	})

	rootCmd.AddCommand(
		newBrowseCmd(),
		newBranchesCmd(stdout),
		newMarketplaceCmd(stdout),
		newScanCmd(stdout),
		newConfigCmd(stdout),
		newSaveCmd(stdout),
	)

	err := rootCmd.ExecuteContext(ctx)
	if err == nil {
		return nil
	}
	var ce *errs.CLIError
	if errors.As(err, &ce) {
		return err
	}
	return errs.Usagef("%v", err)
}

func isInteractiveTTY() bool {
	return isatty.IsTerminal(os.Stdin.Fd()) && isatty.IsTerminal(os.Stdout.Fd())
}

func newScanCmd(stdout io.Writer) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "scan [directory]",
		Short: "Scan and list Agent Skills detected in a directory",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			res, err := skills.Scan(cmd.Context(), dir)
			if err != nil {
				return err
			}
			if asJSON {
				enc := json.NewEncoder(stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(res)
			}
			renderScanTable(stdout, res)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print scan results as JSON")
	return cmd
}

func renderScanTable(w io.Writer, res skills.ScanResult) {
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#A78BFA"))
	mutedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8"))
	fmt.Fprintf(w, "%s %s\n", titleStyle.Render("✦ Skills in"), res.RootDir)
	if len(res.Skills) == 0 {
		fmt.Fprintln(w, mutedStyle.Render("No skills (SKILL.md files) found in this directory."))
		return
	}

	rows := make([][]string, 0, len(res.Skills))
	for _, sk := range res.Skills {
		desc := strings.TrimSpace(sk.Description)
		if len([]rune(desc)) > 48 {
			r := []rune(desc)
			desc = string(r[:47]) + "…"
		}
		if desc == "" {
			desc = "—"
		}
		rows = append(rows, []string{
			sk.ID,
			strings.Join(sk.Sources, ","),
			fmt.Sprintf("%d (%s)", len(sk.Files), skills.FormatBytes(sk.TotalSize)),
			sk.RelPath,
			desc,
		})
	}

	t := table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("#475569"))).
		Headers("SKILL", "SOURCE", "FILES", "PATH", "DESCRIPTION").
		Rows(rows...)

	fmt.Fprintln(w, t.Render())
	fmt.Fprintln(w, mutedStyle.Render(fmt.Sprintf("Total: %d skill(s) detected", len(res.Skills))))
}

func newConfigCmd(stdout io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show or configure the default GitHub repository",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return printConfig(stdout)
		},
	}

	var branch string
	setCmd := &cobra.Command{
		Use:   "set <repo-url>",
		Short: "Save the GitHub repository (and optional default branch)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			home, err := state.HomeDir()
			if err != nil {
				return err
			}
			norm, err := git.NormalizeRepoURL(args[0])
			if err != nil {
				return err
			}
			if strings.TrimSpace(branch) != "" {
				if err := git.CheckBranchName(cmd.Context(), branch); err != nil {
					return err
				}
			}
			cfg, err := state.LoadConfig(home)
			if err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					return err
				}
				cfg = &state.Config{SchemaVersion: state.SchemaVersion}
			}
			cfg.RepoURL = norm.CloneURL
			if cmd.Flags().Changed("branch") {
				cfg.DefaultBranch = strings.TrimSpace(branch)
			}
			if err := state.SaveConfig(home, cfg); err != nil {
				return err
			}
			fmt.Fprintf(stdout, "Configured repository: %s (%s)\n", norm.Display, norm.CloneURL)
			if cfg.DefaultBranch != "" {
				fmt.Fprintf(stdout, "Default branch: %s\n", cfg.DefaultBranch)
			}
			return nil
		},
	}
	setCmd.Flags().StringVar(&branch, "branch", "", "Default branch when saving skills")

	clearCmd := &cobra.Command{
		Use:   "clear",
		Short: "Remove saved configuration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			home, err := state.HomeDir()
			if err != nil {
				return err
			}
			if err := state.DeleteConfig(home); err != nil {
				return err
			}
			fmt.Fprintln(stdout, "Configuration cleared.")
			return nil
		},
	}

	cmd.AddCommand(setCmd, clearCmd)
	return cmd
}

func printConfig(stdout io.Writer) error {
	home, err := state.HomeDir()
	if err != nil {
		return err
	}
	cfg, err := state.LoadConfig(home)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(stdout, "No repository configured (%s).\nRun: mosr config set <owner/repo|url>\n", state.ConfigPath(home))
			return nil
		}
		return err
	}
	fmt.Fprintf(stdout, "Config file:    %s\n", state.ConfigPath(home))
	fmt.Fprintf(stdout, "Repository:     %s\n", cfg.RepoURL)
	if cfg.DefaultBranch != "" {
		fmt.Fprintf(stdout, "Default branch: %s\n", cfg.DefaultBranch)
	}
	return nil
}

func newSaveCmd(stdout io.Writer) *cobra.Command {
	var repoFlag, branchFlag, msgFlag string
	var skillsFlag []string
	var allFlag, replaceFlag, dryRun bool

	cmd := &cobra.Command{
		Use:   "save [directory]",
		Short: "Save selected local skills to a branch in the configured GitHub repository",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			home, err := state.HomeDir()
			if err != nil {
				return err
			}
			cfg, err := state.LoadConfig(home)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			repoURL := strings.TrimSpace(repoFlag)
			if repoURL == "" && cfg != nil {
				repoURL = cfg.RepoURL
			}
			if repoURL == "" {
				return errs.Usagef("no repository configured; pass --repo or run `mosr config set <url>`")
			}

			branch := strings.TrimSpace(branchFlag)
			if branch == "" && cfg != nil {
				branch = cfg.DefaultBranch
			}
			if branch == "" {
				return errs.Usagef("specify a branch with --branch or set a default branch")
			}

			if !allFlag && len(skillsFlag) == 0 {
				return errs.Usagef("specify skills with --skills id1,id2 or pass --all")
			}

			scanRes, err := skills.Scan(cmd.Context(), dir)
			if err != nil {
				return err
			}
			if len(scanRes.Skills) == 0 {
				return errs.Conflictf(scanRes.RootDir, "check the target directory", "no skills found in %s", scanRes.RootDir)
			}

			var chosen []skills.Skill
			if allFlag {
				chosen = scanRes.Skills
			} else {
				byID := make(map[string]skills.Skill, len(scanRes.Skills))
				for _, sk := range scanRes.Skills {
					byID[sk.ID] = sk
				}
				seen := make(map[string]bool)
				for _, rawID := range skillsFlag {
					id := strings.TrimSpace(rawID)
					if id == "" || seen[id] {
						continue
					}
					sk, ok := byID[id]
					if !ok {
						return errs.Usagef("skill %q was not found in %s", id, scanRes.RootDir)
					}
					seen[id] = true
					chosen = append(chosen, sk)
				}
			}

			mode := publisher.ModeMerge
			if replaceFlag {
				mode = publisher.ModeReplace
			}

			res, err := publisher.Save(cmd.Context(), publisher.SaveOptions{
				HomeDir: home,
				RepoURL: repoURL,
				Branch:  branch,
				Skills:  chosen,
				Message: msgFlag,
				Mode:    mode,
				DryRun:  dryRun,
			})
			if err != nil {
				return err
			}

			if dryRun {
				fmt.Fprintf(stdout, "Dry-run preview: %s -> branch %s (%d skill(s): %s)\n",
					res.RepoDisplay, res.Branch, len(res.SavedSkills), strings.Join(res.SavedSkills, ", "))
				return nil
			}
			if res.NoChanges {
				fmt.Fprintf(stdout, "No new changes on %s (%s @ %s)\n", res.RepoDisplay, res.Branch, res.ShortSHA)
				return nil
			}
			action := "Updated"
			if res.CreatedBranch {
				action = "Created"
			}
			fmt.Fprintf(stdout, "%s branch %s on %s (%s)\n", action, res.Branch, res.RepoDisplay, res.ShortSHA)
			fmt.Fprintf(stdout, "Saved skills: %s\n", strings.Join(res.SavedSkills, ", "))
			if res.WebURL != "" {
				fmt.Fprintf(stdout, "URL: %s\n", res.WebURL)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&repoFlag, "repo", "", "Destination GitHub repository")
	cmd.Flags().StringVar(&branchFlag, "branch", "", "Destination branch")
	cmd.Flags().StringSliceVar(&skillsFlag, "skills", nil, "Comma-separated skill IDs to save")
	cmd.Flags().BoolVar(&allFlag, "all", false, "Save all detected skills in the directory")
	cmd.Flags().StringVarP(&msgFlag, "message", "m", "", "Commit message")
	cmd.Flags().BoolVar(&replaceFlag, "replace", false, "Replace skills/ in the target branch with the selection")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without modifying the remote repository")

	return cmd
}

func newBrowseCmd() *cobra.Command {
	var repoFlag, branchFlag string
	cmd := &cobra.Command{
		Use:     "browse",
		Aliases: []string{"repo"},
		Short:   "Launch the TUI directly in the repository branch & skill explorer",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !isInteractiveTTY() {
				return errs.Usagef("an interactive terminal is required for the TUI (use `mosr branches` in scripts)")
			}
			m, err := tui.NewModel(tui.Options{
				RepoOverride:  repoFlag,
				BranchDefault: branchFlag,
				StartInRepo:   true,
			})
			if err != nil {
				return err
			}
			p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
			_, err = p.Run()
			return err
		},
	}
	cmd.Flags().StringVar(&repoFlag, "repo", "", "Target GitHub repository (owner/repo or URL)")
	cmd.Flags().StringVar(&branchFlag, "branch", "", "Initial branch to inspect")
	return cmd
}

func newBranchesCmd(stdout io.Writer) *cobra.Command {
	var repoFlag, branchFlag, agentFlag string
	var skillsFlag []string
	var globalFlag, yesFlag, copyFlag, asJSON bool

	cmd := &cobra.Command{
		Use:   "branches",
		Short: "List repository branches or inspect branch skills and npx skills commands",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			home, err := state.HomeDir()
			if err != nil {
				return err
			}
			cfg, err := state.LoadConfig(home)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			repoURL := strings.TrimSpace(repoFlag)
			if repoURL == "" && cfg != nil {
				repoURL = cfg.RepoURL
			}
			if repoURL == "" {
				return errs.Usagef("no repository configured; pass --repo or run `mosr config set <url>`")
			}
			repoRef, err := git.NormalizeRepoURL(repoURL)
			if err != nil {
				return err
			}

			if strings.TrimSpace(branchFlag) == "" {
				branches, err := git.ListRemoteBranches(cmd.Context(), repoRef.CloneURL)
				if err != nil {
					return err
				}
				if asJSON {
					enc := json.NewEncoder(stdout)
					enc.SetIndent("", "  ")
					return enc.Encode(map[string]any{
						"repo":     repoRef.Display,
						"branches": branches,
					})
				}
				renderBranchesTable(stdout, repoRef.Display, branches)
				return nil
			}

			snap, err := remote.FetchBranchSkills(cmd.Context(), home, repoURL, branchFlag)
			if err != nil {
				return err
			}

			selected := snap.Scan.Skills
			if len(skillsFlag) > 0 {
				byID := make(map[string]skills.Skill, len(snap.Scan.Skills))
				for _, sk := range snap.Scan.Skills {
					byID[sk.ID] = sk
				}
				selected = nil
				seen := make(map[string]bool)
				for _, rawID := range skillsFlag {
					id := strings.TrimSpace(rawID)
					if id == "" || seen[id] {
						continue
					}
					sk, ok := byID[id]
					if !ok {
						return errs.Usagef("skill %q does not exist on branch %q", id, snap.Branch)
					}
					seen[id] = true
					selected = append(selected, sk)
				}
			}

			installCmd := ""
			if len(selected) > 0 {
				installCmd = remote.BuildInstallCommand(snap.Repo, snap.Branch, selected, remote.InstallCmdOptions{
					Global: globalFlag,
					Yes:    yesFlag,
					Copy:   copyFlag,
					Agent:  agentFlag,
				})
			}

			if asJSON {
				enc := json.NewEncoder(stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(map[string]any{
					"snapshot":        snap,
					"install_command": installCmd,
				})
			}

			renderBranchSkillsReport(stdout, snap, installCmd)
			return nil
		},
	}

	cmd.Flags().StringVar(&repoFlag, "repo", "", "Target GitHub repository (owner/repo or URL)")
	cmd.Flags().StringVar(&branchFlag, "branch", "", "Inspect skills on a specific branch")
	cmd.Flags().StringSliceVar(&skillsFlag, "skills", nil, "Filter skills included in the npx skills add command")
	cmd.Flags().BoolVarP(&globalFlag, "global", "g", false, "Include -g in the npx skills add command")
	cmd.Flags().BoolVarP(&yesFlag, "yes", "y", false, "Include -y in the npx skills add command")
	cmd.Flags().BoolVar(&copyFlag, "copy", false, "Include --copy in the npx skills add command")
	cmd.Flags().StringVarP(&agentFlag, "agent", "a", "", "Include -a <agent> in the npx skills add command")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print output as JSON")

	cmd.AddCommand(
		newBranchesDeleteCmd(stdout),
		newBranchesRemoveSkillsCmd(stdout),
	)

	return cmd
}

func renderBranchesTable(w io.Writer, repoDisplay string, branches []git.RemoteBranch) {
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#A78BFA"))
	mutedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8"))
	fmt.Fprintf(w, "%s %s\n", titleStyle.Render("✦ Branches in"), repoDisplay)
	if len(branches) == 0 {
		fmt.Fprintln(w, mutedStyle.Render("Repository has no branches yet."))
		return
	}
	rows := make([][]string, 0, len(branches))
	for _, b := range branches {
		rows = append(rows, []string{b.Name, b.ShortSHA})
	}
	t := table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("#475569"))).
		Headers("BRANCH", "COMMIT").
		Rows(rows...)
	fmt.Fprintln(w, t.Render())
	fmt.Fprintln(w, mutedStyle.Render(fmt.Sprintf("Total: %d branch(es). Run `mosr branches --branch <name>` to inspect skills.", len(branches))))
}

func renderBranchSkillsReport(w io.Writer, snap remote.BranchSnapshot, installCmd string) {
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#A78BFA"))
	cmdStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#34D399"))
	mutedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8"))

	fmt.Fprintf(w, "%s %s#%s (%s)\n", titleStyle.Render("✦ Skills in"), snap.Repo.Display, snap.Branch, snap.ShortSHA)
	if snap.CommitSubject != "" {
		fmt.Fprintln(w, mutedStyle.Render("  Latest commit: "+snap.CommitSubject))
	}
	if len(snap.Scan.Skills) == 0 {
		fmt.Fprintln(w, mutedStyle.Render("No skills (SKILL.md) found on this branch."))
		return
	}

	rows := make([][]string, 0, len(snap.Scan.Skills))
	for _, sk := range snap.Scan.Skills {
		desc := strings.TrimSpace(sk.Description)
		if len([]rune(desc)) > 52 {
			r := []rune(desc)
			desc = string(r[:51]) + "…"
		}
		if desc == "" {
			desc = "—"
		}
		rows = append(rows, []string{
			sk.ID,
			fmt.Sprintf("%d (%s)", len(sk.Files), skills.FormatBytes(sk.TotalSize)),
			sk.RelPath,
			desc,
		})
	}
	t := table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("#475569"))).
		Headers("SKILL", "FILES", "PATH", "DESCRIPTION").
		Rows(rows...)
	fmt.Fprintln(w, t.Render())

	if installCmd != "" {
		fmt.Fprintf(w, "\nnpx skills command:\n  %s\n", cmdStyle.Render(installCmd))
	}
}
