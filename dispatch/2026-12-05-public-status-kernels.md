# Dispatch: Complete Wiring of 7 Control & Status Kernels into `sim.go`

- **Date**: 2026-12-05
- **Status**: done
- **Worktree**: `.agents/worktrees/pub-status` (`wip/pub-status`)
- **Owner**: Hydrogen (`flash`)

## Goal
Ensure all 7 standalone control/status kernels (`control.go`, `fear.go`, `palsy.go`, `resist.go`, `fragile.go`, `stealth.go`, `refraction.go`) are genuinely wired into `rios-sim/sim.go` production execution (not just unit-tested in isolation), with clean modular helpers in `rios-sim/status_kernels_sim.go` and minimal hooks in `sim.go`.

## Requirements
1. **Audit & Wire All 7 Kernels in `sim.go` (via `rios-sim/status_kernels_sim.go`)**:
   - **`fragile.go`**: Verify and wire `e.fragile.Apply(dmg)` (general fragile — applies to physical, arts, and true damage per PRTS/doc) and `e.magicFragile.Apply(dmg)` (arts-only fragile) into enemy damage resolution (`take()` or damage helpers) without double-applying or breaking existing Radian/fragile tests.
   - **`palsy.go`**: Wire `e.palsy.interrupt()` and `e.palsy.windupReached(...)` into enemy attack execution in `sim.go` so an enemy with active palsy stacks is interrupted (`0.5s` shake, consumes 1 stack) when attempting to attack / reaching windup.
   - **`refraction.go`**: Verify `e.effectiveRes(delta)` (`e.refraction.ApplyResistance`) is used consistently in arts damage resolution, and wire silence state (`e.silenceTimer > 0` or `applySilence`) to toggle `e.refraction.Silence(true/false)`.
   - **`resist.go`**: Wire `advanceStatus(left, dt, e.resist)` into enemy abnormal status timer decay (`stunTimer`, `freezeTimer` if applicable or standard timers `stunTimer`, `coldTimer`, `fearTimer`, `bindTimer`) so non-zero `e.resist` accelerates decay per `resist.go` (while `e.resist == 0` stays bit-for-bit identical to current behavior).
   - **`stealth.go`**: Wire `notSelectable(e.targetFree, selectorGround)`, `camouflageBlocks(selectorKind, hasAntiStealth)`, and `blockingOverridesSelection(e.blockedBy != nil)` into operator target selection in `sim.go` so enemies with `e.targetFree` (stealth) or `e.camouflage` cannot be targeted by unblocked operators unless anti-stealth/block overrides apply (preserving Wisdel camouflage & `enemy_1019_jshoot` stealth tests).
   - **`fear.go`**: Wire `fearCells` / `fearTargets` / `activeLure(e.fearTimer > 0, hasAttract)` into enemy movement in `sim.go` when `e.fearTimer > 0` (recording `fearSourceCell` in `applyFear`, picking flee target away from source cell when `activeLure == lureFear`, respecting attract override when `activeLure == lureAttract`, and smoothly returning to route when fear ends; preserving all Oxi S1 fear tests).
   - **`control.go`**: Wire `blocksAbility(e.abnormalFlags())` into enemy ability/skill casting checks where appropriate (preserving existing `blocksMove` and `blocksAttack` calls) and verify `trembleBlocksAttack` if applicable.
2. **Tests (`rios-sim/status_kernels_sim_test.go`)**:
   - Add production `sim.go` integration tests exercising each of the 7 kernels in an actual simulation run:
     - `fragile` / `magicFragile` amplifying physical/arts/true damage properly.
     - `palsy` interrupting enemy attack and consuming stack.
     - `refraction` adding +70 RES and being disabled by silence.
     - `resist` accelerating status decay (`stunTimer`/`bindTimer`/`fearTimer`).
     - `stealth` / `camouflage` blocking unblocked targeting and being overridden by block or anti-stealth.
     - `fear` driving enemy away from fear source and interacting with `activeLure`.
     - `control` (`blocksMove`, `blocksAttack`, `blocksAbility`).

## Verification
Run in worktree with `RIOS_DATA=d:\home\DSH\ak-tactic\data\gamedata` and `RIOS_DB=d:\home\DSH\ak-tactic\data`:
`go vet -C rios-sim ./...` and `go test -C rios-sim -count=1 ./...`.
Stage explicit `.go` files only (do NOT stage any untracked sqlite or build artifacts) and commit on `wip/pub-status`.
