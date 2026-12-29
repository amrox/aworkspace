package cmd

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

func TestShowTextLayouts(t *testing.T) {
	branch := "fix-auth"
	report := showReport{
		Workspace: showWorkspace{Name: "release-prep", Path: "/workspaces/release-prep"},
		Repos: []showRepo{
			{Name: "api", Worktrees: []showWorktree{
				{Path: "code/api", Branch: &branch},
				{Path: "code/api--probe", Head: "24c0a11f", Dirty: true, OrphanCommits: 2},
			}},
			{Name: "docs"},
			{Name: "開発", Worktrees: []showWorktree{
				{Path: "code/開発", Branch: &branch},
			}},
		},
	}

	render := func(t *testing.T, options showTextOptions) string {
		t.Helper()
		var out bytes.Buffer
		if err := writeShowText(&out, report, options); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	t.Run("plain table", func(t *testing.T) {
		out := render(t, showTextOptions{width: 88})
		if strings.ContainsAny(out, "\x1b│─✓") {
			t.Fatalf("expected plain text: %q", out)
		}
		lines := strings.Split(out, "\n")
		statusColumn := -1
		for _, line := range lines {
			label := ""
			switch {
			case strings.HasPrefix(line, "REPO"):
				label = "STATUS"
			case strings.Contains(line, "code/api--probe"):
				label = "dirty, 2 orphan commits"
			case strings.HasPrefix(line, "docs"):
				label = "no registered worktree"
			case strings.HasPrefix(line, "開発"):
				label = "clean"
			}
			if label == "" {
				continue
			}
			i := strings.Index(line, label)
			if i < 0 {
				t.Fatalf("missing %q in %q", label, line)
			}
			width := uniseg.StringWidth(line[:i])
			if label == "STATUS" {
				statusColumn = width
			} else if width != statusColumn {
				t.Errorf("status at column %d, want %d: %q", width, statusColumn, line)
			}
		}
		if statusColumn == -1 || !strings.Contains(out, "24c0a11 (no branch)") {
			t.Fatalf("expected table and detached ref: %s", out)
		}
	})

	t.Run("color table", func(t *testing.T) {
		out := render(t, showTextOptions{width: 88, color: true})
		for _, label := range []string{"\x1b[32m✓ clean", "\x1b[33m! dirty", "\x1b[1;31m2 orphan commits"} {
			if !strings.Contains(out, label) {
				t.Errorf("missing styled label %q in %q", label, out)
			}
		}
		plain := regexp.MustCompile(`\x1b\[[0-9;]+m`).ReplaceAllString(out, "")
		for _, line := range strings.Split(plain, "\n") {
			if uniseg.StringWidth(line) > 88 {
				t.Errorf("line exceeds available width: %q", line)
			}
		}
	})

	t.Run("narrow layout", func(t *testing.T) {
		out := render(t, showTextOptions{width: 42})
		if strings.Contains(out, "WORKTREE") || !strings.Contains(out, "\napi\n  code/api\n") ||
			!strings.Contains(out, "24c0a11 (no branch)\n    dirty, 2 orphan commits") ||
			!strings.Contains(out, "\ndocs\n  no registered worktree\n") {
			t.Fatalf("expected stacked layout with all statuses: %s", out)
		}
	})
}
