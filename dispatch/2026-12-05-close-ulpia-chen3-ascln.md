# Dispatch: Close Ulpia T2, Chen3 T1, and Ascalon S3 Gaps

- **Date**: 2026-12-05
- **Status**: done
- **Worktree**: `.agents/worktrees/close-uca` (`wip/close-uca`)
- **Owner**: Hydrogen (`flash`)

## Goal
Close the remaining single-point named gaps on **Ascalon (`ascln.skill3.taunt_level`)**, **Ulpia (`ulpia.talent2.abyssal_aura`)**, and **Chen3 (`damage.weakness`)** with faithful PRTS/gamedata mechanics and production regression tests.

## Requirements
1. **Ascalon S3 Taunt Level (`ascln.skill3.taunt_level`)**:
   - Inspect `rios-sim/ascln_spec.go`, `rios-sim/ascln_runtime.go` / `operator_handlers_builtin.go`, and `enemyTarget` in `rios-sim/sim.go`.
   - Add general operator taunt level support (`tauntLevel()` on `*operator`, default 0 + active skill/handler bonus such as Ascalon S3 `S3TauntLevel`).
   - Update `enemyTarget` in `sim.go` so ranged enemy targeting respects Arknights taunt priority: higher `tauntLevel` is preferred first (among selectable targets in range), breaking ties by existing order (latest deployed, etc.). When all operators have taunt level 0, behavior is bit-for-bit identical to existing tests.
   - Release `ascln.skill3.taunt_level` in `ascln_spec.go` and update any tests that asserted that gap.
   - Add integration test verifying ranged enemies target Ascalon during S3 over a later-deployed ally, and revert after S3 ends.

2. **Ulpia T2 Abyssal Hunter Aura (`ulpia.talent2.abyssal_aura`)**:
   - Inspect `rios-sim/ulpia_spec.go`, `rios-sim/ulpia_runtime.go`, `rios-sim/operator.go`, and `data/gamedata/excel/character_table.json` (`groupId` / `teamId` / `nationId`).
   - Propagate `GroupID` (e.g., `"abyssal"`) onto `OperatorSpec` (via `character_table.json` / `BuildOperator` / `wire.go` as needed; keep `specKeysAll` 19-key contract intact).
   - Wire Ulpia T2 Abyssal Hunter aura (`ulpia_t_1[abyssal].max_hp` and `atk`, or exact blackboard keys parsed in `ulpia_spec.go`) across all on-field Abyssal Hunter operators (`GroupID == "abyssal"`, including or excluding Ulpia per PRTS/gamedata — verify exact wording in `character_table.json`!). Ensure aura applies on Ulpia deploy/tick and is cleanly removed when Ulpia exits.
   - Release `ulpia.talent2.abyssal_aura` in `ulpia_spec.go` and update any tests that asserted that gap.
   - Add integration test verifying Abyssal Hunter allies receive MaxHP/ATK aura while Ulpia is on field, non-Abyssal allies do not, and buff clears on Ulpia exit.

3. **Chen3 T1 Weakness Damage (`damage.weakness`)**:
   - Inspect `rios-sim/chen3_spec.go`, `rios-sim/chen3_combat.go`, `rios-sim/operator_handlers_builtin.go`, and `char_1050_chen3` in `data/gamedata/excel/character_table.json` (plus any existing notes/tests in `rios-sim/chen3*_test.go`).
   - Implement Chen3 T1「形意洞照」weakness damage faithfully from gamedata blackboard keys and PRTS rules (weakness proc / multiplier / defense-or-damage interaction / skill synergy).
   - Release `damage.weakness` in `chen3_spec.go` and update any tests that asserted `damage.weakness` for Chen3.
   - Add integration tests verifying E1/E2 Chen3 weakness damage triggers accurately and E0/E1/E2 all run with zero gaps.

## Verification
Run in worktree with `RIOS_DATA=d:\home\DSH\ak-tactic\data\gamedata` and `RIOS_DB=d:\home\DSH\ak-tactic\data`:
`go vet -C rios-sim ./...` and `go test -C rios-sim -count=1 ./...` (ignoring only pre-existing worktree-relative-path failures in `TestSqliteResourcePackAct55Side`, `TestTrainingParentDataRootMatchesEngine`, `TestPackStageDetectionAndRouting`).
Stage explicit `.go` files only and commit on `wip/close-uca`.
