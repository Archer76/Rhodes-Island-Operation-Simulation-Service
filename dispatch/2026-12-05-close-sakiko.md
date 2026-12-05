# Dispatch: Close Sakiko (`char_4182_oblvns`) Base Notes & S1–S3 Skills

- **Date**: 2026-12-05
- **Status**: done
- **Worktree**: `.agents/worktrees/close-sakiko` (`wip/close-sakiko`)
- **Owner**: Subagent (`inherit`)

## Goal
Close all remaining named gaps on **Togawa Sakiko (`char_4182_oblvns`)**:
1. `sakiko.talent1.module_required` (support E0/E1/E2 without module or Mod 1, using exact talent/trait blackboard values from `character_table.json` — respecting ranged 80% penalty when `RangedDamageNoPenalty == false` and using talent1's exact `max_cnt`, `def_penetrate_ratio`, `magic_resist_penetrate_ratio`, `delay`, `attack@angle`).
2. `sakiko.skill1.unimplemented` — S1「新月的苏醒」(`skchr_oblvns_1`): read exact blackboard/description from `skill_table.json` & `character_table.json`, implement charges / auto-trigger / 8-note tiered arts damage scaling in main battle loop.
3. `sakiko.skill2.unimplemented` — S2「满月的舞会」(`skchr_oblvns_2`): read exact blackboard/description from `skill_table.json` & `character_table.json`, implement timbre/mode effects (piano/organ penetration, ATK/ASPD/multi-hit/Fever bonus) in main battle loop.
4. `sakiko.skill3.unimplemented` — S3「残月的余响」(`skchr_oblvns_3`): read exact blackboard/description from `skill_table.json` & `character_table.json`, implement expanded range (`SkillRangeID`), dual-timbre extreme-stat targeting, note barrage, and Fever death-prevention/invincibility in main battle loop.

## Requirements
1. Read `d:\home\DSH\ak-tactic\data\gamedata\excel\character_table.json` (`char_4182_oblvns`) and `d:\home\DSH\ak-tactic\data\gamedata\excel\skill_table.json` (`skchr_oblvns_1`, `skchr_oblvns_2`, `skchr_oblvns_3`) first so EVERY number, scaling, range, SP cost, charge count, and Fever interaction comes directly from gamedata (zero guessing!).
2. Inspect existing Sakiko files: `rios-sim/sakiko_spec.go`, `rios-sim/sakiko_note_*.go`, `rios-sim/sakiko_prod_regression_test.go`, `rios-sim/operator_handlers_builtin.go` (`sakikoHandler`), `rios-sim/mechanism_gaps.go`.
3. Keep all existing Mod 2/3 non-skill note turn/collision/reentry regression tests passing bit-for-bit!
4. Release `sakiko.talent1.module_required` and `sakiko.skill{1,2,3}.unimplemented` in `sakiko_spec.go` (and `mechanism_gaps.go` whitelist if needed); keep unknown-key auditing if any unrecognized blackboard key appears.
5. Add comprehensive production regression tests in `rios-sim/sakiko_skills_test.go` covering:
   - E0/E1/E2 without module (0 gaps, ranged 80% penalty when no Mod 1+, exact talent1 note count/penetration).
   - S1 charges, auto-activation, tiered arts damage.
   - S2 active timbre buffs, penetration, Fever synergy.
   - S3 expanded range (`SkillRangeID`), dual-timbre targeting, Fever death prevention.
   - Full `BuildSpecFull` -> `Run` for S1/S2/S3 passing with 0 gaps.

## Verification
Run in worktree with `RIOS_DATA=d:\home\DSH\ak-tactic\data\gamedata` and `RIOS_DB=d:\home\DSH\ak-tactic\data`:
`go vet -C rios-sim ./...` and `go test -C rios-sim -count=1 -run "TestSakiko|TestMechanism|TestCount" .`
Stage explicit `.go` files only and commit on `wip/close-sakiko`.
