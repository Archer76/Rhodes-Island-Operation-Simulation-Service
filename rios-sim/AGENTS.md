# rios-sim — Go Simulation Engine & Solver Guidelines

Inherits root `AGENTS.md`. Applies to all Go code under `rios-sim/`.

## 1. Zero-Approximation & Determinism Rules

- **No silent approximations**: Unimplemented mechanics MUST emit a named `mechanisms.Gap` and cause `runSim` to return `*mechanisms.IncompleteError` rather than producing an approximate verdict.
- **Deterministic probability events**: Never approximate probabilistic mechanics with expected values (e.g., never multiply damage by `1 - p`). Use the deterministic splitmix64 `probRNG` in `prob_rng.go`, seeded from `Spec.RNGSeed` (`defaultProbRNGSeed` when unset).
- **Bit-for-bit golden parity**: Guard every new hook, multiplier, and RNG call so that when the feature is inactive (`p <= 0`, delta `== 0`, multiplier `== 1.0`, or no handler registered), it is a strict no-op and consumes **zero** `probRNG` draws.

## 2. Three-Layer Closure Standard (Operators & Activities)

An operator or activity mechanism is NOT complete until all three layers are closed and verified:
1. **Spec & Gate Wiring**: Extract exact gamedata/blackboard fields in `operators.go` / `*_spec.go` (or `mechspec.go` / `enemy_*.go`), and register strict gap checks in `mechanism_gaps.go` (never return an empty gap slice to mask unknown keys).
2. **Main Loop Runtime**: Mount and execute the runtime in `sim.go` (tick, attack/damage resolution, heal, deploy/retreat/death cleanup) with zero cross-operator state leaks.
3. **End-to-End Tests**: Add unit + production `BuildSpecFull` → `runSim` tests verifying real battle execution, edge cases, and negative controls.

## 3. Architecture Boundaries (`app/` Layer)

- Pure domain packages under `rios-sim/app/` (`workspace`, `runtimeenv`, `bootstrap`, `catalog`, `account`, `solver`) are shared by `cmd/rios-tui` and `cmd/rios-gui`.
- Enforce the AST boundary guard in `rios-sim/app/boundary_test.go`: `app/` packages must NOT import UI/TUI/Wails libraries, write directly to `os.Stdout`/`os.Stderr`, or introduce forbidden cross-package dependencies.
- Keep `cmd/rios-tui` and `cmd/rios-gui` as thin adapters delegating business logic to `app/`.

## 4. Standard Verification Commands

Run from `rios-sim/` (point `RIOS_DATA` and `RIOS_DB` to the main repo's read-only `data/` when in a worktree):

```powershell
$env:RIOS_DATA = "d:\home\DSH\ak-tactic\data\gamedata"
$env:RIOS_DB = "d:\home\DSH\ak-tactic\data\akdb.sqlite"

go vet ./...
go test -count=1 ./...
go test -count=1 ./app/...
```

Full obtainable-operator gap audit (writes JSON report to a temp path):

```powershell
$env:RIOS_AUDIT_OUT = "$env:TEMP\rios_audit.json"
go test -count=1 -v . -run '^TestAuditAllObtainableOperators$'
```
