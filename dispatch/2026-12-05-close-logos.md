# Dispatch: Close All 4 Remaining Gaps on Logos (`char_4133_logos`)

- **Date**: 2026-12-05
- **Status**: done
- **Worktree**: `.agents/worktrees/close-logos` (`wip/close-logos`)
- **Owner**: Hydrogen (`flash`)

## Goal
Close all 4 remaining named gaps on **Logos (`char_4133_logos`)** in `rios-sim/logos_spec.go`:
1. `logos.module.trait_ep_damage`
2. `logos.talent1.element_conditional`
3. `logos.module.trait_sp`
4. `logos.skill3.projectile`

## Requirements
1. **Mod X Necrosis Elemental Damage (`logos.module.trait_ep_damage`)**:
   - When Logos deals arts damage (normal attack, T1 extra hit, S1/S2/S3) and `cfg.ModTraitEPDamageRatio > 0`, apply `dealt * cfg.ModTraitEPDamageRatio` of `elemDark` (necrosis) elemental damage to the target via `target.applyElementDamage(elemDark, amount, op, t)`.
2. **T1 Element Conditional Branch (`logos.talent1.element_conditional`)**:
   - When Logos T1 procs on the random target and `cfg.Talent1ElementScale > 0`, check whether that target is currently in necrosis burst (`target.element != nil && target.element.current() == elemDark`).
   - If so, deal additional elemental damage `atk * cfg.Talent1ElementScale` via `resolveElementDamage(raw, target.spec.EpResistance)`, deducting HP via `target.take(..., op)` with proper `verdict.DamageDealt` / death / kill-credit accounting.
3. **Mod Y Elite/Boss SP Recovery (`logos.module.trait_sp`)**:
   - When Logos normal attack hits an enemy whose `spec.LevelType == "ELITE" || spec.LevelType == "BOSS"` and `cfg.ModTraitSP != 0`, grant `cfg.ModTraitSP` SP (respecting SP cap and active-skill SP lock rules).
4. **S3 Enemy Projectile Slow & Clear (`logos.skill3.projectile`)**:
   - Implement clean, lightweight enemy ranged projectile tracking in `rios-sim/logos_projectile.go` with minimal hooks in `rios-sim/sim.go`:
     - When no projectile-slowing field (Logos S3) is active on the field, enemy ranged attacks execute immediately as before (bit-for-bit identical to existing tests!).
     - When Logos S3 is active and a ranged enemy fires at a target, if the enemy's position or target's position (or segment) intersects Logos S3 range, spawn a tracked enemy projectile flying from enemy position to target operator at base speed (`~8.0` tiles/s or enemy projectile speed if specified) scaled by `cfg.S3ProjectileMoveScale` while inside Logos S3 range.
     - Tick tracked projectiles per frame; when a projectile reaches its target (if target is still alive), resolve the enemy ranged attack damage against the target.
     - When Logos S3 ends (or Logos exits/dies), immediately clear/destroy all tracked projectiles currently inside Logos S3 range (they deal 0 damage).
5. **Gap Release & Regression Tests**:
   - Release all 4 gaps in `rios-sim/logos_spec.go` and update any existing tests that specifically asserted those gaps (keep negative controls using an unimplemented operator if needed).
   - Add comprehensive tests in `rios-sim/logos_prod_close_test.go` covering:
     - Mod X necrosis EP buildup & burst trigger.
     - T1 conditional elemental damage firing ONLY during necrosis burst (and not outside burst).
     - Mod Y +SP on ELITE/BOSS hits (and NOT on NORMAL enemies).
     - S3 slowing enemy ranged projectiles in range and clearing them when S3 ends (0 damage taken by target).
     - Full production `BuildSpecFull` -> `Run` with Logos E2 + Mod X / Mod Y + S3 passing with zero gaps.

## Verification
Run in worktree with `RIOS_DATA=d:\home\DSH\ak-tactic\data\gamedata` and `RIOS_DB=d:\home\DSH\ak-tactic\data`:
`go vet -C rios-sim ./...` and `go test -C rios-sim -count=1 ./...` (ignoring only pre-existing worktree-relative-path failures in `TestSqliteResourcePackAct55Side`, `TestTrainingParentDataRootMatchesEngine`, `TestPackStageDetectionAndRouting`).
Stage explicit `.go` files only and commit on `wip/close-logos`.
