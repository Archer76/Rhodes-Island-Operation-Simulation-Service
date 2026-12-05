# Dispatch: Close Entelechia (`char_4010_etlchi`) Base Talent & S1–S3 Skills

- **Date**: 2026-12-05
- **Status**: done
- **Worktree**: `.agents/worktrees/close-entelechia` (`wip/close-entelechia`)
- **Owner**: Subagent (`inherit`)

## Goal
Close all remaining named gaps on **Entelechia (`char_4010_etlchi`)**:
1. `entelechia.talent1.module_required` (support E0/E1/E2 without module or Mod 1, using exact talent1/talent2/trait values from `character_table.json`).
2. `entelechia.skill1.unimplemented` — S1 (`skchr_etlchi_1`): read exact blackboard/description from `skill_table.json` & `character_table.json` and implement faithfully in main battle loop.
3. `entelechia.skill2.unimplemented` — S2 (`skchr_etlchi_2`): read exact blackboard/description from `skill_table.json` & `character_table.json` and implement faithfully in main battle loop (including any target/ally interaction, range, ATK/ASPD/damage/drain effects).
4. `entelechia.skill3.unimplemented` — S3 (`skchr_etlchi_3`): read exact blackboard/description from `skill_table.json` & `character_table.json` and implement faithfully in main battle loop (including candle/summon or AoE drain/true/arts/physical effects, range expansion, HP-steal synergy).

## Requirements
1. Read `d:\home\DSH\ak-tactic\data\gamedata\excel\character_table.json` (`char_4010_etlchi`) and `d:\home\DSH\ak-tactic\data\gamedata\excel\skill_table.json` (`skchr_etlchi_1`, `skchr_etlchi_2`, `skchr_etlchi_3`) first so EVERY number, scaling, range, SP cost, and interaction comes directly from gamedata (zero guessing!).
2. Inspect existing Entelechia files: `rios-sim/entelechia_spec.go`, `rios-sim/entelechia_dot.go`, `rios-sim/entelechia_prod_regression_test.go`, `rios-sim/operator_handlers_builtin.go` (`entelechiaHandler`), `rios-sim/mechanism_gaps.go`.
3. Keep all existing Mod 2/3 non-skill T1/T2 regression tests passing bit-for-bit!
4. Release `entelechia.talent1.module_required` and `entelechia.skill{1,2,3}.unimplemented` in `entelechia_spec.go` (and `mechanism_gaps.go` whitelist if needed); keep unknown-key auditing if any unrecognized blackboard key appears.
5. Add comprehensive production regression tests in `rios-sim/entelechia_skills_test.go` covering:
   - E0/E1/E2 without module (0 gaps, exact base talent1/talent2 values).
   - S1, S2, S3 activation, skill effects, range, damage/heal/steal interactions, and deactivation.
   - Full `BuildSpecFull` -> `Run` for S1/S2/S3 passing with 0 gaps.

## Verification
Run in worktree with `RIOS_DATA=d:\home\DSH\ak-tactic\data\gamedata` and `RIOS_DB=d:\home\DSH\ak-tactic\data`:
`go vet -C rios-sim ./...` and `go test -C rios-sim -count=1 -run "TestEntelechia|TestMechanism|TestCount" .`
Stage explicit `.go` files only and commit on `wip/close-entelechia`.
