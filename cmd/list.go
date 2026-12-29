package cmd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/amrox/aworkspace/internal/workspace"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(newListCommand())
}

func newListCommand() *cobra.Command {
	var flags outputFlags
	var long bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List workspaces",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := flags.validate(); err != nil {
				return err
			}
			workspaces, err := workspace.ListWorkspaces(*cfg)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if !long && flags.format == "text" {
				for _, ws := range workspaces {
					if _, err := fmt.Fprintln(out, ws.Name()); err != nil {
						return err
					}
				}
				return nil
			}

			// The list views only need metadata. Git discovery belongs in show.
			entries := make([]listEntry, 0, len(workspaces))
			for _, ws := range workspaces {
				path, err := filepath.Abs(ws.Path)
				if err != nil {
					return err
				}
				entries = append(entries, listEntry{
					Name:      ws.Name(),
					Path:      path,
					RepoCount: len(ws.Metadata.Repos),
				})
			}
			if flags.format == "json" {
				return writeJSON(out, entries)
			}
			return writeListText(out, entries, currentListPath(entries), terminalOptions(out, flags.color))
		},
	}
	flags.register(cmd)
	cmd.Flags().BoolVarP(&long, "long", "l", false, "show workspace paths and configured repo counts")
	return cmd
}

type listEntry struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	RepoCount int    `json:"repo_count"`
}

func currentListPath(entries []listEntry) string {
	cwd, err := workspace.CanonicalPath(".")
	if err != nil {
		return ""
	}
	current, err := workspace.FindWorkspaceDir(cwd)
	if err != nil {
		return ""
	}
	currentDir, err := os.Stat(current)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		dir, err := os.Stat(entry.Path)
		if err == nil && os.SameFile(dir, currentDir) {
			return entry.Path
		}
	}
	return ""
}

func writeListText(out io.Writer, entries []listEntry, currentPath string, options textOptions) error {
	if len(entries) == 0 {
		_, err := io.WriteString(out, "No workspaces found.\n")
		return err
	}

	home, _ := os.UserHomeDir()
	header := textRow{{{"  WORKSPACE", textMuted}}, {{"REPOS", textMuted}}, {{"PATH", textMuted}}}
	rows := make([]textRow, 0, len(entries))
	for _, entry := range entries {
		name := textSpan{"  " + textLiteral(entry.Name), textBold}
		if entry.Path == currentPath {
			name = textSpan{"* " + textLiteral(entry.Name), textHeading}
		}
		rows = append(rows, textRow{
			{name},
			{{text: strconv.Itoa(entry.RepoCount)}},
			{{textLiteral(listDisplayPath(entry.Path, home)), textMuted}},
		})
	}

	var text strings.Builder
	if !writeTextTable(&text, header, rows, options) {
		for i, row := range rows {
			if i > 0 {
				text.WriteByte('\n')
			}
			row[0].write(&text, options.color)
			fmt.Fprintf(&text, "\n    %s\n    ", textCount(entries[i].RepoCount, "repo"))
			row[2].write(&text, options.color)
			text.WriteByte('\n')
		}
	}
	_, err := io.WriteString(out, text.String())
	return err
}

func listDisplayPath(path, home string) string {
	if home == "" {
		return path
	}
	rel, err := filepath.Rel(home, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	if rel == "." {
		return "~"
	}
	return filepath.Join("~", rel)
}
