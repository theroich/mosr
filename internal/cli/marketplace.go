package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/spf13/cobra"

	"github.com/mosr-cli/mosr/internal/errs"
	"github.com/mosr-cli/mosr/internal/git"
	"github.com/mosr-cli/mosr/internal/publisher"
	"github.com/mosr-cli/mosr/internal/state"
	"github.com/mosr-cli/mosr/internal/tui"
)

func newMarketplaceCmd(stdout io.Writer) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "marketplace",
		Aliases: []string{"market", "mp"},
		Short:   "Manage external skill marketplace repositories, browse, or import skills",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runListMarketplaces(stdout, asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print marketplaces as JSON")

	var listJSON bool
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List saved marketplaces",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runListMarketplaces(stdout, listJSON)
		},
	}
	listCmd.Flags().BoolVar(&listJSON, "json", false, "Print marketplaces as JSON")

	var addName, addBranch string
	addCmd := &cobra.Command{
		Use:   "add <repo-url>",
		Short: "Add an external repository as a skill marketplace",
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
			if strings.TrimSpace(addBranch) != "" {
				if err := git.CheckBranchName(cmd.Context(), addBranch); err != nil {
					return err
				}
			}
			cfg, err := loadOrEmptyConfig(home)
			if err != nil {
				return err
			}
			name := strings.TrimSpace(addName)
			if name == "" {
				name = norm.Display
			}
			mp := state.Marketplace{
				Name:    name,
				RepoURL: norm.CloneURL,
				Branch:  strings.TrimSpace(addBranch),
			}
			added := cfg.UpsertMarketplace(mp)
			if err := state.SaveConfig(home, cfg); err != nil {
				return err
			}
			action := "Updated"
			if added {
				action = "Added"
			}
			fmt.Fprintf(stdout, "%s marketplace %s (%s)\n", action, mp.Name, mp.RepoURL)
			return nil
		},
	}
	addCmd.Flags().StringVar(&addName, "name", "", "Short alias for the marketplace")
	addCmd.Flags().StringVar(&addBranch, "branch", "", "Pinned source branch (auto-detected by default)")

	removeCmd := &cobra.Command{
		Use:     "remove <name-or-repo>",
		Aliases: []string{"rm", "delete"},
		Short:   "Remove a saved marketplace from your configuration",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			home, err := state.HomeDir()
			if err != nil {
				return err
			}
			cfg, err := loadOrEmptyConfig(home)
			if err != nil {
				return err
			}
			query := strings.TrimSpace(args[0])
			removed := cfg.RemoveMarketplace(query)
			if !removed {
				if norm, nerr := git.NormalizeRepoURL(query); nerr == nil {
					removed = cfg.RemoveMarketplace(norm.CloneURL)
				}
			}
			if !removed {
				return errs.Usagef("marketplace %q not found", query)
			}
			if err := state.SaveConfig(home, cfg); err != nil {
				return err
			}
			fmt.Fprintf(stdout, "Marketplace removed: %s\n", query)
			return nil
		},
	}

	var browseRepo string
	browseCmd := &cobra.Command{
		Use:   "browse",
		Short: "Launch the TUI directly in the Marketplaces view",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !isInteractiveTTY() {
				return errs.Usagef("an interactive terminal is required for the TUI (use `mosr marketplace list` or `import` in scripts)")
			}
			m, err := tui.NewModel(tui.Options{
				RepoOverride:       browseRepo,
				StartInMarketplace: true,
			})
			if err != nil {
				return err
			}
			p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
			_, err = p.Run()
			return err
		},
	}
	browseCmd.Flags().StringVar(&browseRepo, "repo", "", "Default destination repository")

	var destRepo, destBranch, srcBranch, msgFlag string
	var skillsFlag []string
	var allFlag, replaceFlag, dryRun bool
	importCmd := &cobra.Command{
		Use:   "import <marketplace-or-repo>",
		Short: "Import skills from a marketplace into a new or existing branch of your repository",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			home, err := state.HomeDir()
			if err != nil {
				return err
			}
			cfg, err := loadOrEmptyConfig(home)
			if err != nil {
				return err
			}

			srcQuery := strings.TrimSpace(args[0])
			srcURL := srcQuery
			if mp, ok := cfg.FindMarketplace(srcQuery); ok {
				srcURL = mp.RepoURL
				if strings.TrimSpace(srcBranch) == "" {
					srcBranch = mp.Branch
				}
			}

			targetRepo := strings.TrimSpace(destRepo)
			if targetRepo == "" {
				targetRepo = cfg.RepoURL
			}
			if targetRepo == "" {
				return errs.Usagef("no destination repository configured; pass --repo or run `mosr config set <url>`")
			}

			branch := strings.TrimSpace(destBranch)
			if branch == "" {
				branch = cfg.DefaultBranch
			}
			if branch == "" {
				return errs.Usagef("specify the destination branch with --branch (or set a default branch)")
			}

			mode := publisher.ModeMerge
			if replaceFlag {
				mode = publisher.ModeReplace
			}

			res, err := publisher.ImportFromMarketplace(cmd.Context(), publisher.ImportOptions{
				HomeDir:       home,
				SourceRepoURL: srcURL,
				SourceBranch:  srcBranch,
				SkillIDs:      skillsFlag,
				ImportAll:     allFlag,
				DestRepoURL:   targetRepo,
				DestBranch:    branch,
				Message:       msgFlag,
				Mode:          mode,
				DryRun:        dryRun,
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
			action := "Imported into branch"
			if res.CreatedBranch {
				action = "Created branch and imported into"
			}
			fmt.Fprintf(stdout, "%s %s on %s (%s)\n", action, res.Branch, res.RepoDisplay, res.ShortSHA)
			fmt.Fprintf(stdout, "Imported skills: %s\n", strings.Join(res.SavedSkills, ", "))
			if res.WebURL != "" {
				fmt.Fprintf(stdout, "URL: %s\n", res.WebURL)
			}
			return nil
		},
	}
	importCmd.Flags().StringVar(&destRepo, "repo", "", "Destination GitHub repository")
	importCmd.Flags().StringVar(&destBranch, "branch", "", "Destination branch in your repository (created if missing)")
	importCmd.Flags().StringVar(&srcBranch, "source-branch", "", "Source marketplace branch")
	importCmd.Flags().StringSliceVar(&skillsFlag, "skills", nil, "Comma-separated skill IDs to import")
	importCmd.Flags().BoolVar(&allFlag, "all", false, "Import all skills from the marketplace")
	importCmd.Flags().StringVarP(&msgFlag, "message", "m", "", "Commit message")
	importCmd.Flags().BoolVar(&replaceFlag, "replace", false, "Replace skills/ in the destination branch with the selection")
	importCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without modifying the destination repository")

	cmd.AddCommand(listCmd, addCmd, removeCmd, browseCmd, importCmd)
	return cmd
}

func runListMarketplaces(stdout io.Writer, asJSON bool) error {
	home, err := state.HomeDir()
	if err != nil {
		return err
	}
	cfg, err := loadOrEmptyConfig(home)
	if err != nil {
		return err
	}
	if asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(cfg.Marketplaces)
	}

	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#A78BFA"))
	mutedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8"))
	fmt.Fprintln(stdout, titleStyle.Render("✦ Configured marketplaces"))
	if len(cfg.Marketplaces) == 0 {
		fmt.Fprintln(stdout, mutedStyle.Render("No saved marketplaces. Add one with `mosr marketplace add <owner/repo>`."))
		return nil
	}

	rows := make([][]string, 0, len(cfg.Marketplaces))
	for _, mp := range cfg.Marketplaces {
		br := mp.Branch
		if br == "" {
			br = "auto"
		}
		rows = append(rows, []string{mp.Name, br, mp.RepoURL})
	}
	t := table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("#475569"))).
		Headers("NAME", "BRANCH", "REPOSITORY").
		Rows(rows...)
	fmt.Fprintln(stdout, t.Render())
	return nil
}

func newBranchesDeleteCmd(stdout io.Writer) *cobra.Command {
	var repoFlag string
	var yesFlag bool
	cmd := &cobra.Command{
		Use:   "delete <branch>",
		Short: "Delete an entire remote branch from the repository",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yesFlag {
				return errs.Usagef("confirmation required: pass --yes (-y) to delete branch %q", args[0])
			}
			home, repoURL, err := resolveRepoFromFlags(repoFlag)
			if err != nil {
				return err
			}
			res, err := publisher.DeleteBranch(cmd.Context(), publisher.DeleteBranchOptions{
				HomeDir: home,
				RepoURL: repoURL,
				Branch:  args[0],
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(stdout, "Branch deleted: %s on %s\n", res.Branch, res.RepoDisplay)
			return nil
		},
	}
	cmd.Flags().StringVar(&repoFlag, "repo", "", "Target GitHub repository")
	cmd.Flags().BoolVarP(&yesFlag, "yes", "y", false, "Confirm permanent deletion of the branch")
	return cmd
}

func newBranchesRemoveSkillsCmd(stdout io.Writer) *cobra.Command {
	var repoFlag, branchFlag, msgFlag string
	var skillsFlag []string
	cmd := &cobra.Command{
		Use:     "remove-skills",
		Aliases: []string{"delete-skills"},
		Short:   "Delete one or more skills from a repository branch",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			home, repoURL, err := resolveRepoFromFlags(repoFlag)
			if err != nil {
				return err
			}
			branch := strings.TrimSpace(branchFlag)
			if branch == "" {
				if cfg, err := loadOrEmptyConfig(home); err == nil {
					branch = cfg.DefaultBranch
				}
			}
			if branch == "" {
				return errs.Usagef("specify the branch with --branch")
			}
			res, err := publisher.DeleteSkills(cmd.Context(), publisher.DeleteSkillsOptions{
				HomeDir:  home,
				RepoURL:  repoURL,
				Branch:   branch,
				SkillIDs: skillsFlag,
				Message:  msgFlag,
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(stdout, "Deleted skills from %s#%s (%s): %s\n",
				res.RepoDisplay, res.Branch, res.ShortSHA, strings.Join(res.DeletedSkills, ", "))
			return nil
		},
	}
	cmd.Flags().StringVar(&repoFlag, "repo", "", "Target GitHub repository")
	cmd.Flags().StringVar(&branchFlag, "branch", "", "Branch containing the skills to delete")
	cmd.Flags().StringSliceVar(&skillsFlag, "skills", nil, "Comma-separated skill IDs to delete")
	cmd.Flags().StringVarP(&msgFlag, "message", "m", "", "Commit message")
	return cmd
}

func loadOrEmptyConfig(home string) (*state.Config, error) {
	cfg, err := state.LoadConfig(home)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &state.Config{SchemaVersion: state.SchemaVersion}, nil
		}
		return nil, err
	}
	return cfg, nil
}

func resolveRepoFromFlags(repoFlag string) (string, string, error) {
	home, err := state.HomeDir()
	if err != nil {
		return "", "", err
	}
	repoURL := strings.TrimSpace(repoFlag)
	if repoURL == "" {
		cfg, err := loadOrEmptyConfig(home)
		if err != nil {
			return "", "", err
		}
		repoURL = cfg.RepoURL
	}
	if repoURL == "" {
		return "", "", errs.Usagef("no repository configured; pass --repo or run `mosr config set <url>`")
	}
	return home, repoURL, nil
}
