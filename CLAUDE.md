# aworkspace

Go CLI for lightweight workspace management — creating and managing directories of git worktrees across multiple repos.

## Tech stack

- Go 1.26, Cobra (CLI framework), TOML config (go-toml/v2)
- Standard layout: `cmd/` for Cobra commands, `internal/workspace/` for core types and logic

## Development

- `go build` / `go test ./...`
- Toolchain managed via mise (`mise.toml`)

## Conventions

- Primary noun is **workspace** (not "project")
- aworkspace does not manage branches: worktrees start detached at the remote's default branch, and the user or agent creates branches (see "Branch model" in `ROADMAP.md`)
- Config file: `~/.config/aworkspace/config.toml`
- Workspace marker: `.aworkspace.toml`
- See `ROADMAP.md` for milestones and design decisions
