# CLAUDE.md

Rules for AI coding agents working in this repository, in local and cloud sessions alike.

## No Claude attribution

Nothing published from this repository may name Claude, Claude Code or Anthropic as an author or tool.

- **Branches:** no `claude/` prefix and no "claude" anywhere in the name. Use `feat/`, `fix/`, `chore/`, `docs/` or `release/` and a short description, such as `fix/pool-accounting`.
- **Commits:** the author is the maintainer's git identity, never "Claude". No `Co-Authored-By: Claude ...` or `Co-authored-by: ... <noreply@anthropic.com>` trailers, and no `Claude-Session:` lines.
- **Pull requests, issues, reviews, comments and release notes:** no "Generated with/by Claude Code" lines and no claude.ai session links.

If a template, workflow or tool adds any of these, remove it before pushing. If work was already pushed to a branch named that way, push it to a correctly named branch and open the pull request from there instead.

Project conventions are in [AGENTS.md](AGENTS.md).
