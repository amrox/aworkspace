//go:build integration

package workspace

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWorktreeStatusesIntegration(t *testing.T) {

	t.Run("keeps a key for a repo with no worktrees", func(t *testing.T) {

		// Regression: a repo in metadata with no bare on disk has an empty
		// worktree slice. WorktreeStatuses must still surface its key, not
		// drop it because the inner loop never ran.
		ws, config := createTestWorkspace(t, "ghost-ws")
		ws.Metadata.Repos["ghost"] = RepoConfig{URL: "https://github.com/amrox/ghost.git"}

		m, err := ws.WorktreeStatuses(config)
		if err != nil {
			t.Fatalf("WorktreeStatuses: %v", err)
		}
		if _, ok := m["ghost"]; !ok {
			t.Fatalf("missing key for repo with no worktrees: %+v", m)
		}
		if got := len(m["ghost"]); got != 0 {
			t.Fatalf("got %d statuses, want 0: %+v", got, m["ghost"])
		}
	})

	t.Run("clean worktree is not dirty and has no orphans", func(t *testing.T) {

		ws, config := createTestWorkspace(t, "clean-ws")
		remoteRepo := createTestRepo(t)
		if err := ws.AddRepo(remoteRepo, config); err != nil {
			t.Fatalf("AddRepo: %v", err)
		}
		repoName := filepath.Base(remoteRepo)

		m, err := ws.WorktreeStatuses(config)
		if err != nil {
			t.Fatalf("WorktreeStatuses: %v", err)
		}
		got := m[repoName]
		if len(got) != 1 {
			t.Fatalf("got %d statuses, want 1: %+v", len(got), got)
		}
		if got[0].Dirty {
			t.Errorf("clean worktree reported Dirty")
		}
		if got[0].Orphans != 0 {
			t.Errorf("clean worktree reported %d orphans, want 0", got[0].Orphans)
		}
	})

	t.Run("uncommitted changes are dirty", func(t *testing.T) {

		ws, config := createTestWorkspace(t, "dirty-ws")
		remoteRepo := createTestRepo(t)
		if err := ws.AddRepo(remoteRepo, config); err != nil {
			t.Fatalf("AddRepo: %v", err)
		}
		repoName := filepath.Base(remoteRepo)
		addDirtyFile(t, ws, config, repoName)

		m, err := ws.WorktreeStatuses(config)
		if err != nil {
			t.Fatalf("WorktreeStatuses: %v", err)
		}
		got := m[repoName]
		if len(got) != 1 {
			t.Fatalf("got %d statuses, want 1: %+v", len(got), got)
		}
		if !got[0].Dirty {
			t.Errorf("worktree with an untracked file not reported Dirty")
		}
	})

	t.Run("commits on no branch are orphans", func(t *testing.T) {

		ws, config := createTestWorkspace(t, "orphan-ws")
		remoteRepo := createTestRepo(t)
		if err := ws.AddRepo(remoteRepo, config); err != nil {
			t.Fatalf("AddRepo: %v", err)
		}
		repoName := filepath.Base(remoteRepo)

		// The worktree is detached at origin's default branch. A new commit
		// here is reachable from no branch/remote/tag -> an orphan.
		wt := filepath.Join(ws.Path, config.WorktreeSubdir, repoName)
		if out, err := exec.Command("git", "-C", wt, "commit", "--allow-empty", "-m", "orphan").CombinedOutput(); err != nil {
			t.Fatalf("commit: %v\n%s", err, out)
		}

		m, err := ws.WorktreeStatuses(config)
		if err != nil {
			t.Fatalf("WorktreeStatuses: %v", err)
		}
		got := m[repoName]
		if len(got) != 1 {
			t.Fatalf("got %d statuses, want 1: %+v", len(got), got)
		}
		if got[0].Orphans != 1 {
			t.Errorf("got %d orphans, want 1", got[0].Orphans)
		}
	})
}
