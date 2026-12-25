# Wave-1 Engine Hooks Deduplication & Implementation Plan

> Consolidates and deduplicates all 24 missing engine hooks flagged across the 6 Wave-1 audits:
> - `act52side` (昨日海, 6 items) — [act52side-mechanics.md](act52side-mechanics.md)
> - `act54side` (月行水上, 5 items) — [act54side-mechanics.md](act54side-mechanics.md)
> - `act21mini` (丛林症结, 5 items) — [act21mini-mechanics.md](act21mini-mechanics.md)
> - `act53side` (直到大地变成一颗酸橙, 5 items) — [act53side-mechanics.md](act53side-mechanics.md)
> - `char_4240_roland` (罗兰, 1 item) — [char_4240_roland-mechanics.md](char_4240_roland-mechanics.md)
> - `char_4245_alga` (奥尔佳, 2 items) — [char_4245_alga-mechanics.md](char_4245_alga-mechanics.md)
>
> **Parity Rule**: Every new hook must be a strict no-op when no handler/plugin is registered, and every numeric multiplier/delta must be guarded (`!= 0` / `!= 1.0`) so the 24 golden parity baselines remain bit-for-bit identical.

---

## 1. Deduplication Matrix (24 Raw Items → 13 Unified Primitives)

| Unified Primitive | Target File(s) | Satisfies Raw Audit Items |
|---|---|---|
| **H1. Dynamic Enemy Stat Modifiers** (`ActivityEnemyStatModifier` + `EnemyDefDebuffHook`) | `activity_plugin_ext.go`, `operator_plugin_ext.go`, `element_sim.go`, `sim.go` | `act52side` #1 (ATK delta), `act53side` #1 (ATK/DEF/RES/Weight), `act21mini` #5 (DEF/RES), `roland` #1 (operator DEF debuff mul+flat) |
| **H2. Typed Enemy Damage & Element Hooks** (`ActivityEnemyTypedDamageHook`, `ActivityEnemyElementHook`) | `activity_plugin_ext.go`, `sim.go`, `element_sim.go` | `act54side` #1 (FilterEnemyDamageTyped + OnEnemyDamagedTyped), `act54side` #2 (FilterEnemyElementInjury + OnEnemyElementBurst) |
| **H3. Multi-Block Cost & Activity Operator Block Modifier** (`enemy.blockConsume` / `ActivityEnemyBlockCost` + `ActivityOperatorBlockModifier`) | `activity_plugin_ext.go`, `sim.go` | `act52side` #4 (`klhjd` 2-block), `act21mini` #2 (`cbrush` 3-block, `cbagen` debuff, `BD-6` 4★ block -1) |
| **H4. Operator Exit Activity Hook** (`ActivityOperatorExitHook`) | `activity_plugin_ext.go`, `sim.go` | `act52side` #3 (same-frame death/retreat for Boss【绝罚】& beam drop) |
| **H5. Deploy Validation & Tile Relay Hook** (`ActivityDeployValidator` + relay redeploy scaling) | `activity_plugin_ext.go`, `sim.go` | `act52side` #6a (`trap_332_blkcan` block deploy), `act54side` #4 (`tile_replace_road`/`wall` overlap relay + 0.2× redeploy) |
| **H6. Friendly-Neutral Enemy Flag & Enemy-to-Enemy Damage Helper** (`enemy.friendlyNeutral` + `simCtx.DamageEnemyTrue`) | `sim.go` | `act53side` #2 (`aglina` untargetable neutral ally + `agball` 1000 True enemy friendly-fire) |
| **H7. Forced Downed State, Dynamic Enemy Taunt & Levitate/Unbalanced Helpers** (`enemy.downedTimer`, `enemy.tauntLevel()`, `EnemyTauntModifier`, `applyDowned`, `applyLevitate`, `isLevitated`, `isUnbalanced`, `ActivityEnemyControlExitHook`) | `activity_plugin_ext.go`, `operator_plugin_ext.go`, `sim.go` | `act54side` #5 (P3R【倒地】bypassing Boss `stunImmune` + taunt -1), `act53side` #3 (levitate/unbalanced end trigger + plugin levitate/sluggish), `alga` #2 (S2 dynamic enemy taunt +1) |
| **H7b. Ally ATK Aura Provider** (`AllyATKBuffProvider`) | `operator_plugin_ext.go`, `sim.go` | `alga` #1 (T1 3×3 additive ally ATK% aura; reusable for all future buffer/aura operators) |
| **H8. Operator-Side Elemental Injury & Burst** (`operator.element` + `applyElementDamage` + `tickElementBurst`) | `element_sim.go`, `sim.go` | `act52side` #2 (Burning 1000 EP -> 10s RES -20 + 1200 Magic burst on operators) |
| **H9. Branch Triggering & `WITHDRAW_PREDEFINED` Wave Action** (`simCtx.TriggerBranch(name)` + `Spec.Branches`) | `sim.go`, `wire.go` / `spawns.go` | `act21mini` #1 (`BD-2`/`BD-8` `line_01..08`), `act21mini` #4a (`WITHDRAW_PREDEFINED`), `act53side` (`rabbit_hole_route`, `agbmes_branch`) |
| **H10. Stage Rune Extensions** (`stagemul.go` / `Spec` stage modifiers) | `stagemul.go`, `sim.go` | `act52side` (`enemy_skill_cd_mul`, `enemy_talent_blackb_add`), `act54side` #3 (`global_cost_recovery_mul`, `global_initial_cost_add`, `enemy_attackradius_mul`, global `char_cost_mul`), `act21mini` #4b (`char_blockcnt_add`), `act53side` #5 (`char_attribute_mul`, `global_placable_char_num_add`, `char_skill_cd_add`, `enemy_weight_add`, `enemy_talent_blackb_max`, `enemy_skill_sp_max_init_add`) |
| **H11. Destructible Stage Device / Predefined Manual Skill & LoS Raycast Helper** | `activity_plugin_ext.go`, `sim.go` | `act52side` #5 (`trap_331_spksum` manual skill), `act21mini` #3 (`trap_183_sheltk`/`142_barrel`/`144_ads` LoS + shelter), `act53side` #4 (`trap_334_agmbox` enemy-attackable ally device) |
| **H12. Dynamic Obstacle Rerouting (`trap_001_crate`)** | `sim.go` (or shared BFS path helper) | `act52side` #6b (`YW-EX-3` ×15 crates), `act53side` #5 (`TO-EX-7` ×10 crates) |

---

## 2. Exact Go Interface & Method Specifications

### 2.1 `rios-sim/operator_plugin_ext.go`

```go
// EnemyDefDebuffHook 允许在场干员对特定敌人的防御力施加乘法/加算减益（对称于 EnemyAtkDebuffHook）。
// mulDelta 为比例增量（如 -0.30 表示防御 -30%），flatDelta 为平坦增量（如 -200）。
type EnemyDefDebuffHook interface {
	OperatorHandler
	EnemyDefModifierFor(op *operator, enemyIndex int) (mulDelta float64, flatDelta float64)
}

// AllyATKBuffProvider 允许在场干员向任意友方干员（含自身）提供直接乘算加算的攻击力百分比光环。
// 在 sim.go::teamAuraTick 中汇总进 target.auraAtkPct，与现有 TeamAuras 同口径。
type AllyATKBuffProvider interface {
	OperatorHandler
	AllyATKPctFor(provider *operator, target *operator) float64
}

// EnemyTauntModifier 允许在场干员动态修正特定敌人的嘲讽等级（如奥尔佳 S2 +1 嘲讽）。
type EnemyTauntModifier interface {
	OperatorHandler
	EnemyTauntDeltaFor(op *operator, e *enemy) float64
}
```

- **Call sites**:
  - `EnemyDefDebuffHook` → `element_sim.go::def()`:
    - Compute base `d := e.spec.DEF + e.act56DefDelta() - e.elemDefDown` (plus `dispatchActivityEnemyDefDelta(e)` if `!= 0`).
    - If `e.sim != nil && e.sim.ops != nil`, accumulate `mulDelta` and `flatDelta` from alive `EnemyDefDebuffHook` operators; **only** multiply/add when `mulDelta != 0` or `flatDelta != 0`:
      ```go
      if flatDelta != 0 {
          d += flatDelta
      }
      if mulDelta != 0 {
          d *= math.Max(0.0, 1.0+mulDelta)
      }
      ```
  - `AllyATKBuffProvider` → `sim.go::teamAuraTick`: inside the `for _, owner := range ops` loop (after `if !owner.alive() { continue }`), check `if p, ok := operatorHandlerFor(owner.spec.CharID).(AllyATKBuffProvider); ok { if x := p.AllyATKPctFor(owner, op); x != 0 { atk += x } }`.
  - `EnemyTauntModifier` → `sim.go::enemy.tauntLevel()` (replaces direct `e.spec.TauntLevel` reads in `pickTargets`): returns `e.spec.TauntLevel + e.tauntDelta` (plus `-1` when `e.downedTimer > 0`, plus sum of alive `EnemyTauntModifier.EnemyTauntDeltaFor(op, e)`).
  - **Parity**: When no operator implements these hooks and no activity modifies DEF/taunt, every expression evaluates identically to existing code.

---

### 2.2 `rios-sim/activity_plugin_ext.go`

#### H1 — Dynamic Enemy Stats
```go
type ActivityEnemyStatModifier interface {
	ActivityBattleHook
	EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64)
}
```
- Dispatchers (each guarded `!= 0` at call site):
  - `dispatchActivityEnemyAtkDelta(e *enemy) float64` → `element_sim.go::atk()` (added before multiplication, matching `e.act56AtkDelta()`)
  - `dispatchActivityEnemyDefDelta(e *enemy) float64` → `element_sim.go::def()`
  - `dispatchActivityEnemyResDelta(e *enemy) float64` → `sim.go::enemy.res()`
  - `dispatchActivityEnemyWeightDelta(e *enemy) float64` → `sim.go::enemy.weight()`

#### H2 — Typed Enemy Damage & Element Hooks
```go
type ActivityEnemyTypedDamageHook interface {
	ActivityBattleHook
	// FilterEnemyDamageTyped 在扣血前按伤害类型拦截/修正伤害（dmgType: "PHYSICAL","MAGIC","TRUE","ELEMENT",""）。
	FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64
	// OnEnemyDamagedTyped 在实际扣血 dealt > 0 后回调（供 P3R 弱点击破值累计等使用）。
	OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64)
}

type ActivityEnemyElementHook interface {
	ActivityBattleHook
	// FilterEnemyElementInjury 在 applyElementDamage 写入 EP 前拦截/缩放元素损伤（返回 <=0 取消本次损伤）。
	FilterEnemyElementInjury(e *enemy, kind elementKind, amount float64, attacker *operator, now float64) float64
	// OnEnemyElementBurst 在 triggerElementBurst 触发时回调。
	OnEnemyElementBurst(e *enemy, kind elementKind, attacker *operator, now float64)
}
```
- **Call sites**:
  - `sim.go`: add `e.takeTyped(amount float64, dmgType string, src *operator, ignoresSleep bool) float64`; `e.take` and `e.takeWithFlags` delegate to it with `dmgType = ""`. Update `operatorsAttackMode`, `splashHit`, `HitEnemy`, and `applyElementBurstHP` to pass their exact `dmgType`.
  - `element_sim.go`: call `dispatchActivityFilterEnemyElementInjury` before `el.damage(kind, amount)` and `dispatchActivityOnEnemyElementBurst` inside `triggerElementBurst`.

#### H3 — Multi-Block Cost & Activity Operator Block Modifier
```go
type ActivityEnemyBlockCost interface {
	ActivityBattleHook
	EnemyBlockCost(e *enemy) int // <= 0 表示沿用默认 (e.blockConsume 或 1)
}

type ActivityOperatorBlockModifier interface {
	ActivityBattleHook
	ModifyOperatorBlockCount(o *operator, cur int) int
}
```
- **Call sites** (`sim.go`):
  - Add `enemy.blockConsume int` (default `0` treated as `1`) and helper `func (e *enemy) blockCost() int` checking `dispatchActivityEnemyBlockCost(e)` then `e.blockConsume` (default `1`).
  - Add helper `func (o *operator) blockedWeight() int` summing `e.blockCost()` across `o.blocking` (returns `len(o.blocking)` when all costs are 1).
  - In `operator.canBlock(e *enemy)`: apply `dispatchActivityOperatorBlockCount(o, limit)` and check `o.blockedWeight()+e.blockCost() <= limit`.

#### H4 — Operator Exit Activity Hook
```go
type ActivityOperatorExitHook interface {
	ActivityBattleHook
	// reason: "death" | "retreat"
	OnOperatorExit(op *operator, reason string, ctx *simCtx, t float64)
}
```
- **Call sites** (`sim.go`):
  - In `operator.retreat()` → `dispatchActivityOperatorExit(o, "retreat", o.sim, tm)`
  - In `operator.hurtWithMeta()` when `!o.alive() && !o.retreated && !o.deathLogged` → `dispatchActivityOperatorExit(o, "death", o.sim, tm)`

#### H5 — Deploy Validation & Tile Relay Hook
```go
type ActivityDeployDecision struct {
	RejectReason   string    // 非空则拒绝本次部署
	ReplaceOp      *operator // 非空则先撤退该同格干员（如「交接！」）
	RedeployMul    float64   // >0 时对 ReplaceOp 的本次再部署冷却乘以该倍率（如 0.2）
}

type ActivityDeployValidator interface {
	ActivityBattleHook
	ValidateOperatorDeploy(ctx *simCtx, op *operator, cell [2]int, t float64) ActivityDeployDecision
}
```
- **Call site** (`sim.go::runSimContext` deploy loop):
  - Check `dispatchActivityValidateOperatorDeploy(ctx, op, op.spec.Cell, t)` before committing deploy.
  - If `RejectReason != ""`: append to `verdict.DeployRejected` and `continue`.
  - If `ReplaceOp != nil`: retreat `ReplaceOp` first and record `redeployMul` in `lastLeft`/cooldown calculation (e.g., `lastLeftRedeployMul map[string]float64`).

#### H7 — Control Exit Callback
```go
type ActivityEnemyControlExitHook interface {
	ActivityBattleHook
	// kind: "levitate" | "unbalanced" | "downed"
	OnEnemyControlExit(e *enemy, kind string, ctx *simCtx, t float64)
}
```

---

### 2.3 `rios-sim/sim.go` & `rios-sim/element_sim.go` Core Primitives

1. **H6 — Friendly-Neutral Enemy & Enemy-to-Enemy True Damage**:
   - Add `enemy.friendlyNeutral bool`; update `(e *enemy) isNeutralAlly() bool` (or add check in `pickTargets` / `inRangeOf` / `splashHit` / `anyActive` / `verdict.Kills` / `resolve` leak check) so `e.friendlyNeutral` reuses the exact same neutral-ally exclusions as `act55` civilians.
   - Add `(c *simCtx) DamageEnemyTrue(e *enemy, amount float64, t float64) float64` for enemy-to-enemy true damage (e.g., `agball` fall 1000 True damage to nearby enemies without attributing `lastHitBy` to an operator).

2. **H7 — Forced Downed State & Levitate Helper**:
   - Add `enemy.downedTimer float64`, `enemy.levitateTimer float64` (ticked in `sim.go` step 3 alongside `tickSleepAndNightmare`, firing `dispatchActivityOnEnemyControlExit` on positive→zero edge).
   - `e.applyDowned(duration float64)`: bypasses `stunImmune`, sets `downedTimer`, releases block, adds `flagStun` to `abnormalFlags()`, blocks movement & blocking, and reduces effective `TauntLevel` by `1` in `pickTargets`.
   - `e.applyLevitate(duration float64)`: respects `levitateImmune`, sets `levitateTimer`, adds `flagLevitate` to `abnormalFlags()`, releases block.
   - Expose `e.isLevitated() bool` and `e.isDowned() bool` (note `e.isUnbalanced()` already exists).

3. **H8 — Operator-Side Elemental Injury & Burst (`element_sim.go`, `sim.go`)**:
   - Add `operator.element *elementState`, `operator.elemBursts [numElements + 1]elemBurstRuntime`, `operator.elemResDown float64`, `operator.elemDefDown float64` (all reset to nil/0 on deploy).
   - Add `(o *operator) applyElementDamage(kind elementKind, amount float64, now float64) bool` (max EP `1000`, `burstOnOperator[elemFire]`: 10s duration, `ResDown = 20`, `Direct = 1200` Magic damage via `o.takeWithMeta(..., "MAGIC", nil, 0)`).
   - Add `(o *operator) tickElementBurst(dt, now float64)` called in `runSimContext` step 5.6 (zero-cost early return `if o.element == nil { return }`).
   - Apply `-o.elemResDown` in `operator.res()` (only when `o.elemResDown != 0`).

---

## 3. Execution Split (Batching Strategy)

### Batch 1 (Core Zero-Risk Hook Batch — execute immediately after `morphs` & `renatu` verify)
Files: `rios-sim/operator_plugin_ext.go`, `rios-sim/activity_plugin_ext.go`, `rios-sim/element_sim.go`, `rios-sim/sim.go`
- Implements **H1, H2, H3, H4, H5, H6, H7, H7b, H8** completely.
- Unlocks:
  - `char_4240_roland` (100% ready immediately)
  - `char_4245_alga` (100% ready immediately)
  - `act52side` (all P0 hooks + P1 block cost & deploy block)
  - `act54side` (all P0 hooks + P1 relay deploy + P2 downed state)
  - `act53side` (all P0 hooks)
  - `act21mini` (P0 block cost/modifier + P2 DEF/RES)

### Batch 2 (Stage/Rune/Entity Extensions — next wave)
Files: `rios-sim/stagemul.go`, `rios-sim/wire.go`, `rios-sim/spawns.go`, `rios-sim/stage_pack_loader.go`, `rios-sim/sim.go`
- Implements **H9** (`simCtx.TriggerBranch` + `WITHDRAW_PREDEFINED`), **H10** (extended runes in `stagemul.go` & spec builder), **H11** (destructible shelter/device LoS + predefined manual device skill), and **H12** (`trap_001_crate` dynamic BFS rerouting).

---

## 4. Verification Plan (for Batch 1)
1. `go vet -C rios-sim ./...` (clean, exit 0)
2. `go test -C rios-sim -count=1 -run "TestOperatorHandlerRegistry|TestImplementedOperatorsBuildZeroPlaceholders|TestMorphs|TestRenatu|TestSqliteResourcePack|TestAct55|TestAct56|TestControl|TestStatus|TestFriendlyHeal|TestSakiko|TestParity|TestGolden" . ./cmd/rios-tui/...` (100% pass, bit-for-bit parity preserved)
3. Unit tests covering H1–H8 edge cases (Roland DEF debuff mul+flat, P3R typed filter + element burst, multi-block weight, operator burning burst, forced downed bypassing `stunImmune`, tile relay 0.2× redeploy).
