# Dispatch: 2026-12-05 Audit & Close Tocka (`char_4244_tocka`) + Dminon (`char_4246_dminon`)

- **Status**: `done` (merged into `main` via `bb80bca`, full 9-package `go vet` + `go test -count=1 ./...` PASS)
- **Branch / Worktree**: `wip/audit-tocka-dminon` @ `.agents/worktrees/audit-tocka-dminon`
- **Owner**: Subagent (`Tocka and Dminon Auditor`)
- **Scope**:
  1. 对 **冻河 (`char_4244_tocka`)** 与 **国度 (`char_4246_dminon`)** 进行完整的 gamedata（`character_table.json`、`skill_table.json`、`battle_equip_table.json`）与现行实现对照审计。
  2. 将 `tockaRemainingGapsFromSpec` 与 `dminonRemainingGapsFromSpec` 从空切片升级为严格的解码校验 + 未知黑板键审计（参考 `logos_spec.go` / `ulpia_spec.go` / `ascln_spec.go`）。
  3. 逐项补齐审计中发现的任何未实现/漏接子机制（含无模组 / Mod 1–3、T1/T2、S1–S3、特性、范围、控制/状态内核接线、离场清理等），确保零近似、全练度全技能生产规格零缺口直通。
  4. 补充单元测试与生产规格（`BuildSpecFull`）端到端回归测试，并在 worktree 内通过 `go vet` 与定向 `go test`。
