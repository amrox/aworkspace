package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amrox/aworkspace/internal/workspace"
)

func runShow(t *testing.T, config workspace.Config, args ...string) (string, error) {
	t.Helper()
	oldConfig := cfg
	t.Cleanup(func() { cfg = oldConfig })
	cfg = &config
	cmd := newShowCommand()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs(args)
	var out bytes.Buffer
	cmd.SetOut(&out)
	err := cmd.Execute()
	return out.String(), err
}

func TestShowWithDirFlag(t *testing.T) {
	dir := t.TempDir()
	config := workspace.Config{
		WorkspacesDir:  dir,
		BaresDir:       t.TempDir(),
		WorktreeSubdir: "code",
	}
	if err := workspace.CreateWorkspaceRoot(dir, config); err != nil {
		t.Fatal(err)
	}
	ws, err := workspace.CreateWorkspace("test-ws", config)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("text", func(t *testing.T) {
		out, err := runShow(t, config, "-C", ws.Path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "test-ws") || strings.Contains(out, "\x1b") {
			t.Fatalf("expected plain workspace output: %q", out)
		}
	})

	t.Run("empty JSON ignores color", func(t *testing.T) {
		out, err := runShow(t, config, "-C", ws.Path, "-o", "json", "--color", "always")
		if err != nil {
			t.Fatal(err)
		}
		var report showReport
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatal(err)
		}
		if report.Workspace.Name != "test-ws" || report.Workspace.Path != ws.Path {
			t.Fatalf("unexpected workspace: %+v", report.Workspace)
		}
		if report.Repos == nil || len(report.Repos) != 0 {
			t.Fatalf("expected an empty repos array: %s", out)
		}
	})

	t.Run("configured repos without worktrees", func(t *testing.T) {
		marker := filepath.Join(ws.Path, ".aworkspace.toml")
		metadata := []byte("[repos.zeta]\nurl = 'https://example.com/owner/zeta.git'\n" +
			"[repos.alpha]\nurl = 'https://example.com/owner/alpha.git'\n")
		if err := os.WriteFile(marker, metadata, 0644); err != nil {
			t.Fatal(err)
		}

		out, err := runShow(t, config, "-C", ws.Path, "--output", "json")
		if err != nil {
			t.Fatal(err)
		}
		var report showReport
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatal(err)
		}
		if len(report.Repos) != 2 || report.Repos[0].Name != "alpha" || report.Repos[1].Name != "zeta" {
			t.Fatalf("expected repos sorted by name: %s", out)
		}
		for _, repo := range report.Repos {
			if repo.Worktrees == nil || len(repo.Worktrees) != 0 {
				t.Fatalf("expected an empty worktrees array for %s: %s", repo.Name, out)
			}
			if repo.URL != "https://example.com/owner/"+repo.Name+".git" {
				t.Fatalf("unexpected URL for %s: %s", repo.Name, repo.URL)
			}
		}
	})

	t.Run("forced color", func(t *testing.T) {
		out, err := runShow(t, config, "-C", ws.Path, "--color", "always")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "\x1b") {
			t.Fatalf("expected color even when the output is redirected: %q", out)
		}
	})

	t.Run("invalid output", func(t *testing.T) {
		out, err := runShow(t, config, "-C", ws.Path, "-o", "yaml")
		if err == nil || !strings.Contains(err.Error(), "invalid output format") || out != "" {
			t.Fatalf("expected an invalid output error and empty stdout, got %q and %v", out, err)
		}
	})
}
