# Dispatch: Universal Elemental Damage Runtime Wiring (`element.go` -> `sim.go`)

- **Date**: 2026-12-05
- **Status**: done
- **Worktree**: `.agents/worktrees/pub-element` (`wip/pub-element`)
- **Owner**: Hydrogen (`flash`)

## Goal
Wire `rios-sim/element.go`'s full 5-element state machine and `burstOnEnemy` table into the `sim.go` production battle loop so elemental damage, burst triggers, burst effects, and burst cooldown cleanup work end-to-end for all enemies.

## Requirements
1. **Enemy EP Initialization**:
   - Initialize `enemy.element` with `leaderMaxEP` (2000) for `BOSS` enemies (`LevelType == "BOSS"` or equivalent in `EnemyStats`) and `defaultMaxEP` (1000) for normal/elite enemies.
   - Read enemy `epDamageResistance` / `epResistance` from `EnemyStats` if present (default 0; verify fields in `EnemyStats` / `wire.go` / `data/`).
2. **Unified Elemental Damage Entry (`rios-sim/element_sim.go`)**:
   - Keep logic cleanly modularized in a new file `rios-sim/element_sim.go` with minimal hooks in `rios-sim/sim.go`.
   - Implement `(*enemy).applyElementDamage(kind elementKind, amount float64, attacker *operator, now float64) bool`:
     - Respects `e.element.anyCooling()` (immune to new elemental damage while any burst cooldown is active).
     - Applies `elementDamage(amount, epDamageRes)` via `e.element.damage(kind, ...)`.
     - On burst trigger:
       - Starts burst cooldown `e.element.startBurst(kind, burst.Duration)` using `burstOnEnemy[kind]`.
       - Applies `Direct` damage via `resolveElementDamage(burst.Direct, epRes)` (when `DirectType == "ELEMENT"`, or respective type), attributing to `attacker` (if non-nil) and triggering standard HP deduction / death / kill-credit handling.
       - Applies `DefDown` (permanent on enemy, must NOT be cleared on reborn), `ResDown` (burst-scoped), `WeakPct` (burst-scoped enemy ATK multiplier), `PalsyStack` + `PalsyImmune` (integrating with `e.palsy`), `AspdUp` (burst-scoped enemy ASPD bonus), and initializes burst `Dot` (including `elemAnger` `DotGrowth` on enemy attack/ability up to `DotCap`).
   - Implement `(*enemy).tickElementBurst(dt float64, now float64)`:
     - Ticks active burst `Dot` (elemental or true damage per `DotType`/`DotIsTrue`) with proper death/kill accounting.
     - Consumes ended bursts from `e.element.tick(dt)` and clears burst-scoped effects (`ResDown`, `WeakPct`, `AspdUp`, `PalsyImmune`, burst `Dot`).
   - Wire burst modifiers (`DefDown`, `ResDown`, `WeakPct`, `AspdUp`) into enemy DEF, RES, ATK, and attack interval calculation in `sim.go`.
   - Wire `elemAnger` `DotGrowth` when enemy performs attack/ability during anger burst.
3. **Oxi (Talulah) Compatibility**:
   - Update Oxi's `elemFire` call in `sim.go` (around line 3345-3355) to use the unified path without breaking any existing Oxi/Talulah tests.
4. **Tests (`rios-sim/element_sim_test.go`)**:
   - Cover all 5 elements (`SANITY`, `WATER`, `FIRE`, `DARK`, `ANGER`) in `sim.go` runs:
     - Boss 2000 EP vs normal 1000 EP threshold.
     - Cooldown immunity during burst and full EP reset after cooldown ends.
     - Erosion permanent `-100 DEF` (survives reborn if tested or persists after burst ends).
     - Burn `7000` elemental direct damage + `-20 RES` during 10s burst, restored after burst ends.
     - Necrosis `WeakPct` (0.50 ATK) + `800/s` elemental DoT during 15s burst.
     - Nervous `6000` elemental direct damage + 3 palsy stacks + palsy immune during 10s burst.
     - Anger `150/s` true DoT growing on attack up to `600/s` + `+100 ASPD` during 10s burst.

## Verification
Run in worktree with `RIOS_DATA=d:\home\DSH\ak-tactic\data\gamedata` and `RIOS_DB=d:\home\DSH\ak-tactic\data`:
`go vet -C rios-sim ./...` and `go test -C rios-sim -count=1 ./...`.
Stage explicit `.go` files only (do NOT stage any untracked sqlite or build artifacts) and commit on `wip/pub-element`.
