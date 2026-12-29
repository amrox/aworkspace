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

func TestListOutput(t *testing.T) {
	config := workspace.Config{WorkspacesDir: t.TempDir(), WorktreeSubdir: "code"}
	if err := workspace.CreateWorkspaceRoot(config.WorkspacesDir, config); err != nil {
		t.Fatal(err)
	}
	oldConfig := cfg
	t.Cleanup(func() { cfg = oldConfig })
	cfg = &config

	runList := func(t *testing.T, args ...string) string {
		t.Helper()
		cmd := newListCommand()
		cmd.SetArgs(args)
		var out bytes.Buffer
		cmd.SetOut(&out)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	t.Run("empty JSON array", func(t *testing.T) {
		if out := runList(t, "-o", "json"); strings.TrimSpace(out) != "[]" {
			t.Fatalf("expected an empty JSON array, got %q", out)
		}
	})

	zeta, err := workspace.CreateWorkspace("zeta", config)
	if err != nil {
		t.Fatal(err)
	}
	alpha, err := workspace.CreateWorkspace("alpha", config)
	if err != nil {
		t.Fatal(err)
	}
	metadata := []byte("[repos.api]\nurl = 'https://example.com/owner/api.git'\n" +
		"[repos.web]\nurl = 'https://example.com/owner/web.git'\n")
	if err := os.WriteFile(filepath.Join(alpha.Path, ".aworkspace.toml"), metadata, 0644); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(alpha.Path, "notes")
	if err := os.Mkdir(child, 0755); err != nil {
		t.Fatal(err)
	}

	t.Run("default names", func(t *testing.T) {
		if out := runList(t, "--color=always"); out != "alpha\nzeta\n" {
			t.Fatalf("expected one unstyled name per line, got %q", out)
		}
	})

	t.Run("plain long output and current marker", func(t *testing.T) {
		t.Chdir(child)
		out := runList(t, "-l")
		for _, part := range []string{"* alpha", "  zeta"} {
			if !strings.Contains(out, part) {
				t.Errorf("expected %q in long output: %s", part, out)
			}
		}
		if strings.Contains(out, "\x1b") || strings.Count(out, "*") != 1 {
			t.Errorf("expected plain text with exactly one current marker, got %q", out)
		}
	})

	t.Run("long output can be colored", func(t *testing.T) {
		t.Chdir(child)
		out := runList(t, "--long", "--color=always")
		if !strings.Contains(out, "\x1b["+textHeading+"m* alpha") {
			t.Fatalf("expected styled current workspace, got %q", out)
		}
	})

	t.Run("structured output keeps absolute paths and repo counts", func(t *testing.T) {
		out := runList(t, "-l", "-o", "json", "--color=always")
		var entries []struct {
			Name      string `json:"name"`
			Path      string `json:"path"`
			RepoCount int    `json:"repo_count"`
		}
		if err := json.Unmarshal([]byte(out), &entries); err != nil {
			t.Fatal(err)
		}
		if len(entries) != 2 || entries[0].Name != "alpha" || entries[1].Name != "zeta" ||
			entries[0].Path != alpha.Path || entries[1].Path != zeta.Path ||
			entries[0].RepoCount != 2 || entries[1].RepoCount != 0 {
			t.Fatalf("unexpected workspace list: %s", out)
		}
	})
}

func TestListTextLayouts(t *testing.T) {
	path := filepath.Join(string(filepath.Separator), "workspaces", "release-prep-with-a-long-name")
	entries := []listEntry{{Name: "release-prep", Path: path, RepoCount: 1}}
	render := func(t *testing.T, width int) string {
		t.Helper()
		var out bytes.Buffer
		if err := writeListText(&out, entries, path, textOptions{width: width}); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	t.Run("table fits wide output", func(t *testing.T) {
		out := render(t, 88)
		if !strings.Contains(out, "WORKSPACE") || !strings.Contains(out, "REPOS") || !strings.Contains(out, "PATH") ||
			!strings.Contains(out, "* release-prep") || !strings.Contains(out, path) {
			t.Fatalf("expected workspace table, got %q", out)
		}
	})

	t.Run("narrow output stacks fields", func(t *testing.T) {
		out := render(t, 25)
		want := "* release-prep\n    1 repo\n    " + path + "\n"
		if out != want {
			t.Fatalf("expected stacked output %q, got %q", want, out)
		}
	})
}
