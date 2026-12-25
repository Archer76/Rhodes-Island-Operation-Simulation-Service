# ak-tactic (R.I.O.S.) — Repository Agent Guidelines

This repository hosts **R.I.O.S.**, an Arknights battle simulator, solver, and desktop toolkit (`rios-sim/` in Go, `ak_tactic/` & `tools/` in Python, `rios-sim/cmd/rios-gui/` in Wails v2 + React/TS).

## 1. Repository Layout & Authoritative Ledgers

- `rios-sim/`: Go battle simulation engine, solver, CLI (`cmd/rios-tui`), decoupled domain layer (`app/`), and Wails GUI (`cmd/rios-gui`). See `rios-sim/AGENTS.md` for engine-specific rules.
- `ak_tactic/` & `tools/`: Python gamedata sync, datapack build, PRTS/Wiki extraction, and parity scripts.
- `tests/`: Python unit tests (`python -m unittest discover -s tests -v`).
- `docs/goal-master-progress.md`: Single-source-of-truth tracker for operator & official activity coverage (do NOT duplicate volatile counts here).
- `docs/operator-status-ledger.md`: Dedicated operator production-closure ledger.
- `docs/roadmap.md`: Missing mechanism placeholders and design rulings.

## 2. Data Paths & Non-Negotiable Safety Rules

- **Environment variables for Go tests / engine runs**:
  - `RIOS_DATA`: Must point to `data/gamedata` (NOT `data/`).
  - `RIOS_DB`: Must point to `data/akdb.sqlite`.
- **Isolated Git worktrees**:
  - Git-ignored `data/` is absent in fresh worktrees. Always point `RIOS_DATA` and `RIOS_DB` directly to the main repository's read-only `data/gamedata` and `data/akdb.sqlite` via environment variables.
  - **NEVER** create a Windows directory junction to `data/` and run `git worktree remove --force` (this traverses the junction and deletes the main repository's `data/`).
  - **NEVER** run `git clean -xdf` in the main workspace (it destroys `data/gamedata/`, `data/operbox/`, and `data/skland/`).
- **Files that MUST NEVER be committed**:
  - Any `level_*.json` or raw gamedata under `data/gamedata/` (see `THIRD-PARTY.md`).
  - Personal/account data under `data/skland/`, `data/operbox/`, `docs/roster-*.md`, `Guides/`.
  - Generated binaries/caches/logs (`rios-sim/*.exe`, `out/`, `build/`, `temp*`, `*.sqlite`, `*test_output*.txt`).

## 3. Collaboration & Git Discipline

- **NEVER** run `git push`, `git push --force`, or push tags unless explicitly instructed by the user.
- When working in parallel or via subagents/Codex, always use an isolated Git worktree and strictly respect declared file boundaries.
- Note Windows `core.autocrlf` warnings on Go/script files; run `gofmt` on modified `.go` files before finishing.
- Report exact commands run and actual PASS/FAIL/SKIP counts. Never claim a check passed without executing it.
