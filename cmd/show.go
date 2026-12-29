package cmd

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/amrox/aworkspace/internal/workspace"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(newShowCommand())
}

func newShowCommand() *cobra.Command {
	var format, color string
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show the current workspace's repos, worktrees, and local changes",
		RunE: func(cmd *cobra.Command, args []string) error {
			if format != "text" && format != "json" {
				return fmt.Errorf("invalid output format %q (want text or json)", format)
			}
			switch color {
			case "auto", "always", "never":
			default:
				return fmt.Errorf("invalid color mode %q (want auto, always or never)", color)
			}
			startDir, err := getStartDir(cmd)
			if err != nil {
				return err
			}
			report, err := collectShowReport(startDir, *cfg)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if format == "json" {
				encoder := json.NewEncoder(out)
				encoder.SetIndent("", "  ")
				return encoder.Encode(report)
			}
			return writeShowText(out, report, showTerminalOptions(out, color))
		},
	}
	addDirFlag(cmd)
	cmd.Flags().StringVarP(&format, "output", "o", "text", "output format (text or json)")
	cmd.Flags().StringVar(&color, "color", "auto", "color output (auto, always or never)")
	return cmd
}

// showReport describes the CLI output. Workspace metadata and Git discovery
// use their existing types.
type showReport struct {
	Workspace showWorkspace `json:"workspace"`
	Repos     []showRepo    `json:"repos"`
}

type showWorkspace struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type showRepo struct {
	Name      string         `json:"name"`
	URL       string         `json:"url"`
	Worktrees []showWorktree `json:"worktrees"`
}

type showWorktree struct {
	Path          string  `json:"path"`
	Branch        *string `json:"branch"`
	Head          string  `json:"head"`
	Dirty         bool    `json:"dirty"`
	OrphanCommits int     `json:"orphan_commits"`
}

func collectShowReport(startDir string, config workspace.Config) (showReport, error) {
	wsDir, err := workspace.FindWorkspaceDir(startDir)
	if err != nil {
		return showReport{}, err
	}
	ws, err := workspace.LoadWorkspace(wsDir)
	if err != nil {
		return showReport{}, err
	}
	wsCanon, err := workspace.CanonicalPath(ws.Path)
	if err != nil {
		return showReport{}, err
	}
	statuses, err := ws.WorktreeStatuses(config)
	if err != nil {
		return showReport{}, err
	}

	report := showReport{
		Workspace: showWorkspace{Name: ws.Name(), Path: ws.Path},
		Repos:     make([]showRepo, 0, len(ws.Metadata.Repos)),
	}
	for _, name := range slices.Sorted(maps.Keys(ws.Metadata.Repos)) {
		repo := showRepo{
			Name:      name,
			URL:       ws.Metadata.Repos[name].URL,
			Worktrees: make([]showWorktree, 0, len(statuses[name])),
		}
		for _, status := range statuses[name] {
			path, err := workspace.CanonicalPath(status.Path)
			if err != nil {
				return showReport{}, err
			}
			relativePath, err := filepath.Rel(wsCanon, path)
			if err != nil {
				return showReport{}, err
			}

			wt := showWorktree{
				Path:          relativePath,
				Head:          status.HEAD,
				Dirty:         status.Dirty,
				OrphanCommits: status.Orphans,
			}
			if status.Branch != "" {
				wt.Branch = &status.Branch
			}
			repo.Worktrees = append(repo.Worktrees, wt)
		}
		slices.SortFunc(repo.Worktrees, func(a, b showWorktree) int {
			return strings.Compare(a.Path, b.Path)
		})
		report.Repos = append(report.Repos, repo)
	}
	return report, nil
}
