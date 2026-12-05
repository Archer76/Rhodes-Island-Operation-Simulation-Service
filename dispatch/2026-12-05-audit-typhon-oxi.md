# Dispatch: 2026-12-05 Audit & Close Typhon (`char_2012_typhon`) + Oxi (`char_4247_oxi`)

- **Status**: `done` (merged into `main` via `cdfebb0`, full 9-package `go vet` + `go test -count=1 ./...` PASS)
- **Branch / Worktree**: `wip/audit-typhon-oxi` @ `.agents/worktrees/audit-typhon-oxi`
- **Owner**: Subagent (`Typhon and Oxi Auditor`)
- **Scope**:
  1. 对 **提丰 (`char_2012_typhon`)** 与 **塔露拉 (`char_4247_oxi`)** 进行完整的 gamedata（`character_table.json`、`skill_table.json`、`battle_equip_table.json`）与现行实现对照审计。
  2. 将 `typhonRemainingGapsFromSpec` 与 `oxiRemainingGapsFromSpec` 从空切片升级为严格的解码校验 + 未知黑板键审计（参考 `logos_spec.go` / `ulpia_spec.go` / `ascln_spec.go`）。
  3. 逐项补齐审计中发现的任何未实现/漏接子机制（含无模组 / Mod 1–3、T1/T2、S1–S3、特性、范围、元素/控制/状态内核接线、离场清理等），确保零近似、全练度全技能生产规格零缺口直通。
  4. 补充单元测试与生产规格（`BuildSpecFull`）端到端回归测试，并在 worktree 内通过 `go vet` 与定向 `go test`。
