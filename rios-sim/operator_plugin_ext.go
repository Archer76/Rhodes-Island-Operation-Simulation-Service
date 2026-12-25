package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"rios-sim/mechanisms"
)

// SkillSpecAdjuster 允许单干员处理器在通用 bindSkillAtLevelWithInputs 之后修正技能时长、弹药数或攻击间隔，
// 避免在 operators.go 中按 CharID 追加分支。
type SkillSpecAdjuster interface {
	OperatorHandler
	AdjustBoundSkill(out *OperatorOut, st *OperatorStats, row DeployRow, meta *SkillMeta, sk *SkillSpec, act *Profile) error
}

// BlockCountModifier 动态修正干员当前的阻挡上限（例如解放者未开技 0 阻挡、技能/模组额外阻挡）。
type BlockCountModifier interface {
	OperatorHandler
	ModifyBlockCount(o *operator, cur int) int
}

// AttackActionOverride 在干员到达出手时刻时可选完全接管当次出手逻辑（如链式治疗、弹射、咒愈师打人回血、多段特判）。
// 返回 handled=true 表示已完成本次出手（含技力结算）；返回 false 则继续走通用出手路径。
type AttackActionOverride interface {
	OperatorHandler
	PerformAttack(op *operator, ops []*operator, enemies []*enemy, power float64, t float64, verdict *Verdict) bool
}

// TargetDamageModifier 在 resolveDamage 计算防御/法抗后，对单次命中目标的伤害进行干员专属乘区或平坦修正。
type TargetDamageModifier interface {
	OperatorHandler
	ModifyDamageToTarget(op *operator, target *enemy, dmgType string, dmg float64, targetCount int) float64
}

// IncomingDamageModifier 在干员承伤（operator.take）时进行干员专属减伤、护盾或屏障吸收。
type IncomingDamageModifier interface {
	OperatorHandler
	ModifyIncomingDamage(op *operator, amount float64) float64
}

// EnemyHitOperatorHook 在敌人单段攻击命中干员结算前后触发（如受击闪避、受击反击、受击寒冷/眩晕）。
// 返回 evade=true 表示该段攻击被闪避/无效化；否则返回修正后的承伤值。
type EnemyHitOperatorHook interface {
	OperatorHandler
	OnEnemyAttackSegment(op *operator, attacker *enemy, dmgType string, rawDmg float64, ops []*operator, enemies []*enemy, t float64, verdict *Verdict) (newDmg float64, evaded bool)
}

// EnemyAtkDebuffHook 允许在场干员对特定敌人的攻击力施加虚弱/降攻乘区（返回 delta，如 -0.2 表示降低 20%）。
type EnemyAtkDebuffHook interface {
	OperatorHandler
	EnemyAtkModifierFor(op *operator, enemyIndex int) float64
}

// KillEnemyHook 在敌人被击倒且最后一击归属于某干员（或全场监听干员）时触发。
type KillEnemyHook interface {
	OperatorHandler
	OnEnemyKilled(listener *operator, killer *operator, victim *enemy, cost *float64, t float64, verdict *Verdict)
}

// CamouflageProvider 报告干员当前是否处于迷彩状态。
type CamouflageProvider interface {
	OperatorHandler
	HasCamouflage(o *operator) bool
}

// EnemySleepHook 允许在场干员拦截敌人被施加「沉睡」的事件（如将沉睡转为噩梦）。
// 返回 intercepted=true 表示本次沉睡已被转换或拦截，不再走常规 sleepTimer 施加逻辑。
type EnemySleepHook interface {
	OperatorHandler
	OnEnemyApplySleep(listener *operator, e *enemy, duration float64, src *operator, t float64, verdict *Verdict) (intercepted bool)
}

// EnemyNightmareWakeHook 在敌人从「噩梦」状态惊醒（计时结束或累计伤害达到惊醒阈值）时触发。
type EnemyNightmareWakeHook interface {
	OperatorHandler
	OnEnemyNightmareWake(owner *operator, e *enemy, atkSnap float64, wakeByDamage bool, t float64, verdict *Verdict)
}

// SleepDamageBypassProvider 报告干员或召唤物的攻击/伤害是否可无视「沉睡」（SharedFlag 8）。
type SleepDamageBypassProvider interface {
	OperatorHandler
	CanDamageSleeping(op *operator) bool
}

// FatalDamageHook 在干员或召唤物即将受到致命伤害（hp - dealt <= 0）前触发，
// 允许插件拦截本次致死（例如锁血、堆叠降级或概率/条件重生）。
// 返回 prevented=true 表示本次致命伤害已被拦截并处理，不再继续扣血或记阵亡。
type FatalDamageHook interface {
	OperatorHandler
	OnPreFatalDamage(o *operator, amount float64, dmgType string, srcOp *operator, fromSkillSlot int) (prevented bool)
}

// TypedIncomingDamageModifier 在干员承伤（operator.takeWithMeta）时按伤害类型进行专属减伤、护盾、屏障或伤害转移。
// dmgType 取值为 "PHYSICAL"、"MAGIC"、"TRUE"、"ELEMENTAL"、"LIFE_LOSS" 等；无类型旧路径传入 ""。
type TypedIncomingDamageModifier interface {
	OperatorHandler
	ModifyIncomingDamageTyped(op *operator, amount float64, dmgType string, ops []*operator, t float64, verdict *Verdict) float64
}

// FriendlyHealFilter 允许干员或召唤物声明「禁疗」（无法成为友方治疗目标且受治疗量为 0），
// 不影响自身自然回血与重生/堆叠满血恢复。
type FriendlyHealFilter interface {
	OperatorHandler
	AcceptsFriendlyHealing(o *operator) bool
}

// TileOperatorDeployHook 在任意干员部署成功落地到目标格时触发，
// 允许在场干员/召唤物响应同格部署事件（如踩踏击倒同格召唤物）。
type TileOperatorDeployHook interface {
	OperatorHandler
	OnTileOperatorDeployed(listener *operator, cell [2]int, deployed *operator, ops []*operator, t float64, verdict *Verdict)
}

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

// EnemyResDebuffHook 允许在场干员对特定敌人的法术抗性施加乘法/加算减益（对称于 EnemyDefDebuffHook）。
type EnemyResDebuffHook interface {
	OperatorHandler
	EnemyResModifierFor(op *operator, enemyIndex int) (mulDelta float64, flatDelta float64)
}

// OperatorCostGenerator 允许在场干员（如先锋投锋/战术家）在主循环推进时产出部署费用。
type OperatorCostGenerator interface {
	OperatorHandler
	GenerateCost(ops []*operator, dt, t float64, spec *Spec) float64
}

// AllyBlockCountProvider 允许在场干员向其他友方干员提供动态阻挡数修正（如桃金娘 BEA-X 模组身前干员阻挡 +1）。
type AllyBlockCountProvider interface {
	OperatorHandler
	AllyBlockDeltaFor(provider *operator, target *operator) int
}

// SPRateModifier 允许在场干员动态修正自身技力自然回复速度（如模组条件性 +0.25/秒）。
type SPRateModifier interface {
	OperatorHandler
	ModifySPRate(op *operator, curRate float64) float64
}

// EnemyMoveSpeedModifier 允许在场干员对特定敌人的移动速度施加乘算修正（返回 delta，如 -0.5 表示移速 -50%，0 表示无影响）。
type EnemyMoveSpeedModifier interface {
	OperatorHandler
	EnemyMoveSpeedDeltaFor(op *operator, e *enemy) float64
}

// EnemyHitRateModifier 允许在场干员对特定敌人的物理/法术命中率施加修正（返回 delta，如 -0.15 表示命中率 -15%，0 表示无影响）。
type EnemyHitRateModifier interface {
	OperatorHandler
	EnemyHitRateDeltaFor(op *operator, attacker *enemy, dmgType string) float64
}

// AllyEnemyAttackDamageModifier 允许在场干员对友方干员受到特定敌人的攻击伤害施加乘区修正（如可露希尔模组援军受阻挡敌人伤害 -15%、对空庇护等）。
type AllyEnemyAttackDamageModifier interface {
	OperatorHandler
	ModifyAllyDamageFromEnemy(provider *operator, target *operator, attacker *enemy, dmgType string, dmg float64) float64
}

// AllyTauntLevelProvider 允许在场干员向任意友方干员（含自身）提供动态嘲讽等级修正（如佩德洛 S2 -1 嘲讽）。
type AllyTauntLevelProvider interface {
	OperatorHandler
	AllyTauntDeltaFor(provider *operator, target *operator) float64
}

// EnemyDamagedHook 在任意敌人实际受到伤害（enemy.takeTyped, dealt > 0）后触发，
// 允许在场干员响应跨来源的伤害事件（如佩德洛 S1 标记在敌人受到法术伤害时触发追加法伤）。
type EnemyDamagedHook interface {
	OperatorHandler
	OnEnemyDamaged(listener *operator, e *enemy, dealt float64, dmgType string, src *operator, t float64, verdict *Verdict)
}

// OperatorElementDamageModifier 在干员受到元素损伤（operator.applyElementDamage）前修正损伤量
// （如裂响第一天赋「劣质溶剂耐受」的元素损伤与侵蚀损伤减免）。
type OperatorElementDamageModifier interface {
	OperatorHandler
	ModifyIncomingElementDamage(op *operator, kind elementKind, amount float64) float64
}

// ---- CustomSources (OperatorOut <-> JSON <-> OperatorSpec) 通用证据载荷存取 ----

func setOperatorOutCustomSource(out *OperatorOut, key string, val any) error {
	if out == nil || key == "" {
		return fmt.Errorf("invalid custom source target or empty key")
	}
	raw, err := json.Marshal(val)
	if err != nil {
		return err
	}
	if out.CustomSources == nil {
		out.CustomSources = map[string]json.RawMessage{}
	}
	out.CustomSources[key] = raw
	return nil
}

func getOperatorOutCustomSource[T any](out *OperatorOut, key string) (*T, bool, error) {
	if out == nil || len(out.CustomSources) == 0 {
		return nil, false, nil
	}
	raw, ok := out.CustomSources[key]
	if !ok || len(raw) == 0 {
		return nil, false, nil
	}
	var parsed T
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, true, err
	}
	return &parsed, true, nil
}

func getOperatorSpecCustomSource[T any](op OperatorSpec, key string) (*T, bool, error) {
	if len(op.CustomSources) == 0 {
		return nil, false, nil
	}
	raw, ok := op.CustomSources[key]
	if !ok || len(raw) == 0 {
		return nil, false, nil
	}
	var parsed T
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, true, err
	}
	return &parsed, true, nil
}

// ---- operator.handlerState 通用运行态存取 ----

func setOperatorState(o *operator, state any) {
	if o != nil {
		o.handlerState = state
	}
}

func getOperatorState[T any](o *operator) (*T, bool) {
	if o == nil || o.handlerState == nil {
		return nil, false
	}
	st, ok := o.handlerState.(*T)
	return st, ok
}

// ---- PluginSourceSpec: 标准化干员原始证据提取与严格黑板键审计底座 ----

type PluginSourceLevel struct {
	ID    string          `json:"id"`
	Level int             `json:"level"`
	Raw   json.RawMessage `json:"raw"`
}

type PluginTalentSource struct {
	Group     int             `json:"group"`
	Candidate int             `json:"candidate"`
	Name      string          `json:"name,omitempty"`
	Raw       json.RawMessage `json:"raw"`
}

type PluginSourceSpec struct {
	CharID                string                     `json:"char_id"`
	ConsumerImplemented   bool                       `json:"consumer_implemented"`
	Elite                 int                        `json:"elite"`
	Level                 int                        `json:"level"`
	Potential             int                        `json:"potential"`
	Slot                  int                        `json:"slot"`
	SkillID               string                     `json:"skill_id,omitempty"`
	SkillLevel            int                        `json:"skill_level"`
	Direction             string                     `json:"direction,omitempty"`
	Position              [2]int                     `json:"position"`
	AdjacentHighground    bool                       `json:"adjacent_highground,omitempty"`
	OperatorSkill         *PluginSourceLevel         `json:"operator_skill,omitempty"`
	Talents               []PluginTalentSource       `json:"talents,omitempty"`
	TraitCandidate        json.RawMessage            `json:"trait_candidate,omitempty"`
	ModuleID              string                     `json:"module_id,omitempty"`
	ModuleLevel           int                        `json:"module_level,omitempty"`
	Module                *PluginSourceLevel         `json:"module,omitempty"`
	ModuleTraitOverride   json.RawMessage            `json:"module_trait_override,omitempty"`
	ModuleTalentOverrides []json.RawMessage          `json:"module_talent_overrides,omitempty"`
	SkillRangeID          string                     `json:"skill_range_id,omitempty"`
	SkillRangeAbsCells    [][2]int                   `json:"skill_range_abs_cells,omitempty"`
	WalkableCells         [][2]int                   `json:"walkable_cells,omitempty"`
	DeployableMeleeCells  [][2]int                   `json:"deployable_melee_cells,omitempty"`
	DeployableRangedCells [][2]int                   `json:"deployable_ranged_cells,omitempty"`
	DeployableAllCells    [][2]int                   `json:"deployable_all_cells,omitempty"`
	Evidence              map[string]json.RawMessage `json:"evidence,omitempty"`
}

func loadExcelTableCached(tableName string) (map[string]json.RawMessage, error) {
	switch tableName {
	case "character_table":
		return loadCharTable()
	}
	p := filepath.Join(DataRoot(), "raw.githubusercontent.com", "excel", tableName+".json")
	blob, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(blob, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// buildPluginSourceSpec 从真实 gamedata 表提取任意干员的完整原始证据、解锁天赋、特性、技能与模组阶段。
func buildPluginSourceSpec(st *OperatorStats, row DeployRow, skillLevel int) (*PluginSourceSpec, error) {
	if st == nil || st.CharID == "" {
		return nil, fmt.Errorf("plugin source: nil OperatorStats")
	}
	charTbl, err := loadCharTable()
	if err != nil {
		return nil, err
	}
	rawChar, ok := charTbl[st.CharID]
	if !ok || len(rawChar) == 0 {
		// Check char_patch_table for patch operators (e.g. char_1001_amiya2, char_1037_amiya3)
		patchTbl, perr := loadExcelTableCached("char_patch_table")
		if perr == nil {
			if rawPatchChars, has := patchTbl["patchChars"]; has {
				var pm map[string]json.RawMessage
				if json.Unmarshal(rawPatchChars, &pm) == nil {
					rawChar, ok = pm[st.CharID]
				}
			}
		}
		if !ok || len(rawChar) == 0 {
			return nil, fmt.Errorf("plugin source: %s not found in character_table or char_patch_table", st.CharID)
		}
	}

	var charFields struct {
		Phases []json.RawMessage `json:"phases"`
		Skills []struct {
			SkillID string `json:"skillId"`
		} `json:"skills"`
		Talents []struct {
			Candidates []json.RawMessage `json:"candidates"`
		} `json:"talents"`
		Trait *struct {
			Candidates []json.RawMessage `json:"candidates"`
		} `json:"trait"`
	}
	if err := json.Unmarshal(rawChar, &charFields); err != nil {
		return nil, fmt.Errorf("plugin source %s unmarshal char: %w", st.CharID, err)
	}
	maxElite := len(charFields.Phases) - 1
	if st.Elite < 0 || st.Elite > maxElite {
		return nil, fmt.Errorf("plugin source %s: elite %d out of range [0, %d]", st.CharID, st.Elite, maxElite)
	}
	if st.Potential < 1 || st.Potential > 6 {
		return nil, fmt.Errorf("plugin source %s: potential %d out of range [1, 6]", st.CharID, st.Potential)
	}

	slot := row.Skill
	if len(charFields.Skills) == 0 {
		slot = 0
	} else if slot == 0 {
		slot = 1
	}
	if len(charFields.Skills) > 0 && (slot < 1 || slot > len(charFields.Skills)) {
		return nil, fmt.Errorf("plugin source %s: slot %d out of range [1, %d]", st.CharID, slot, len(charFields.Skills))
	}

	evidence := map[string]json.RawMessage{
		"character": append(json.RawMessage(nil), rawChar...),
	}

	src := &PluginSourceSpec{
		CharID:                st.CharID,
		ConsumerImplemented:   true,
		Elite:                 st.Elite,
		Level:                 st.Level,
		Potential:             st.Potential,
		Slot:                  slot,
		SkillLevel:            skillLevel,
		Direction:             row.Direction,
		Position:              row.Position,
		AdjacentHighground:    row.AdjacentHighground,
		WalkableCells:         row.WalkableCells,
		DeployableMeleeCells:  row.DeployableMeleeCells,
		DeployableRangedCells: row.DeployableRangedCells,
		DeployableAllCells:    row.DeployableAllCells,
		Evidence:              evidence,
	}

	// 1. Skill evidence & optional skill range
	if slot > 0 {
		skID := charFields.Skills[slot-1].SkillID
		src.SkillID = skID
		if skillLevel < 1 || skillLevel > 10 {
			return nil, fmt.Errorf("plugin source %s: skill level %d out of range [1, 10]", st.CharID, skillLevel)
		}
		skTbl, err := loadExcelTableCached("skill_table")
		if err != nil {
			return nil, err
		}
		rawSk, ok := skTbl[skID]
		if !ok {
			return nil, fmt.Errorf("plugin source %s: skill %s missing in skill_table", st.CharID, skID)
		}
		evidence["skill"] = append(json.RawMessage(nil), rawSk...)
		var skObj struct {
			Levels []json.RawMessage `json:"levels"`
		}
		if err := json.Unmarshal(rawSk, &skObj); err != nil {
			return nil, err
		}
		lvlIdx := skillLevel - 1
		if lvlIdx >= len(skObj.Levels) {
			lvlIdx = len(skObj.Levels) - 1
		}
		if lvlIdx < 0 {
			return nil, fmt.Errorf("plugin source %s: skill %s has 0 levels", st.CharID, skID)
		}
		lvlRaw := append(json.RawMessage(nil), skObj.Levels[lvlIdx]...)
		src.OperatorSkill = &PluginSourceLevel{ID: skID, Level: lvlIdx + 1, Raw: lvlRaw}

		var lvlMeta struct {
			RangeID *string `json:"rangeId"`
		}
		if json.Unmarshal(lvlRaw, &lvlMeta) == nil && lvlMeta.RangeID != nil && *lvlMeta.RangeID != "" {
			src.SkillRangeID = *lvlMeta.RangeID
			dir := row.Direction
			if dir == "" {
				dir = "Right"
			}
			coversSelf, _ := operatorCoversSelfCell(st.CharID)
			if cells, _, _, rerr := operatorRange(src.SkillRangeID, dir, row.Position, coversSelf); rerr == nil {
				src.SkillRangeAbsCells = cells
			}
		}
	}

	// Helper to match unlockCondition + requiredPotentialRank
	potIdx := st.Potential - 1
	matchesUnlock := func(candRaw json.RawMessage) (bool, int) {
		var cond struct {
			UnlockCondition struct {
				Phase any `json:"phase"`
				Level int `json:"level"`
			} `json:"unlockCondition"`
			RequiredPotentialRank int `json:"requiredPotentialRank"`
		}
		if err := json.Unmarshal(candRaw, &cond); err != nil {
			return false, 0
		}
		reqPhase := 0
		switch v := cond.UnlockCondition.Phase.(type) {
		case string:
			switch v {
			case "PHASE_1", "1":
				reqPhase = 1
			case "PHASE_2", "2":
				reqPhase = 2
			}
		case float64:
			reqPhase = int(v)
		}
		ok := (st.Elite > reqPhase || (st.Elite == reqPhase && st.Level >= cond.UnlockCondition.Level)) &&
			potIdx >= cond.RequiredPotentialRank
		return ok, cond.RequiredPotentialRank
	}

	// 2. Trait candidate
	if charFields.Trait != nil {
		for _, cRaw := range charFields.Trait.Candidates {
			if ok, _ := matchesUnlock(cRaw); ok {
				src.TraitCandidate = append(json.RawMessage(nil), cRaw...)
			}
		}
	}

	// 3. Talents
	for gIdx, tg := range charFields.Talents {
		var matched json.RawMessage
		matchedIdx := -1
		matchedName := ""
		for cIdx, cRaw := range tg.Candidates {
			if ok, _ := matchesUnlock(cRaw); ok {
				matched = cRaw
				matchedIdx = cIdx
				var nm struct {
					Name string `json:"name"`
				}
				_ = json.Unmarshal(cRaw, &nm)
				matchedName = nm.Name
			}
		}
		if matched != nil {
			src.Talents = append(src.Talents, PluginTalentSource{
				Group:     gIdx,
				Candidate: matchedIdx,
				Name:      matchedName,
				Raw:       append(json.RawMessage(nil), matched...),
			})
		}
	}

	// 4. Module
	if st.Module != "" && st.ModuleLevel > 0 {
		beTbl, err := loadExcelTableCached("battle_equip_table")
		if err != nil {
			return nil, err
		}
		modRaw, ok := beTbl[st.Module]
		if !ok {
			return nil, fmt.Errorf("plugin source %s: module %s missing in battle_equip_table", st.CharID, st.Module)
		}
		src.ModuleID = st.Module
		src.ModuleLevel = st.ModuleLevel
		evidence["module"] = append(json.RawMessage(nil), modRaw...)

		var modObj struct {
			Phases []json.RawMessage `json:"phases"`
		}
		if err := json.Unmarshal(modRaw, &modObj); err != nil {
			return nil, err
		}
		mIdx := st.ModuleLevel - 1
		if mIdx < 0 || mIdx >= len(modObj.Phases) {
			return nil, fmt.Errorf("plugin source %s: module %s level %d unavailable (max %d)", st.CharID, st.Module, st.ModuleLevel, len(modObj.Phases))
		}
		phaseRaw := append(json.RawMessage(nil), modObj.Phases[mIdx]...)
		src.Module = &PluginSourceLevel{ID: st.Module, Level: st.ModuleLevel, Raw: phaseRaw}

		var phaseFields struct {
			Parts []struct {
				ValidInGameTag          string `json:"validInGameTag"`
				IsToken                 bool   `json:"isToken"`
				OverrideTraitDataBundle struct {
					Candidates []json.RawMessage `json:"candidates"`
				} `json:"overrideTraitDataBundle"`
				AddOrOverrideTalentDataBundle struct {
					Candidates []json.RawMessage `json:"candidates"`
				} `json:"addOrOverrideTalentDataBundle"`
			} `json:"parts"`
		}
		if json.Unmarshal(phaseRaw, &phaseFields) == nil {
			for _, part := range phaseFields.Parts {
				if part.ValidInGameTag != "" {
					// 集成战略/生息演算等特殊模式词条在常规关卡中不激活
					continue
				}
				if len(part.OverrideTraitDataBundle.Candidates) > 0 {
					var best json.RawMessage
					for _, cRaw := range part.OverrideTraitDataBundle.Candidates {
						if ok, _ := matchesUnlock(cRaw); ok {
							best = cRaw
						}
					}
					if best != nil {
						src.ModuleTraitOverride = append(json.RawMessage(nil), best...)
					}
				}
				if len(part.AddOrOverrideTalentDataBundle.Candidates) > 0 {
					var best json.RawMessage
					for _, cRaw := range part.AddOrOverrideTalentDataBundle.Candidates {
						if ok, _ := matchesUnlock(cRaw); ok {
							best = cRaw
						}
					}
					if best != nil {
						src.ModuleTalentOverrides = append(src.ModuleTalentOverrides, append(json.RawMessage(nil), best...))
					}
				}
			}
		}
	}

	return src, nil
}

// extractRawBlackboardMap 从含有 `blackboard: [{key, value, valueStr}]` 的原始 JSON 对象提取键值映射。
func extractRawBlackboardMap(raw json.RawMessage) (map[string]float64, map[string]string, []json.RawMessage) {
	if len(raw) == 0 {
		return nil, nil, nil
	}
	var obj struct {
		Blackboard []json.RawMessage `json:"blackboard"`
	}
	if json.Unmarshal(raw, &obj) != nil || len(obj.Blackboard) == 0 {
		return nil, nil, nil
	}
	nums := make(map[string]float64, len(obj.Blackboard))
	strs := make(map[string]string)
	for _, entryRaw := range obj.Blackboard {
		var item struct {
			Key      string  `json:"key"`
			Value    float64 `json:"value"`
			ValueStr *string `json:"valueStr"`
		}
		if json.Unmarshal(entryRaw, &item) == nil && item.Key != "" {
			nums[item.Key] = item.Value
			if item.ValueStr != nil {
				strs[item.Key] = *item.ValueStr
			}
		}
	}
	return nums, strs, obj.Blackboard
}

// PluginClaimSpec 声明单干员处理器已精确消费的黑板键集合与允许的模组集合。
// 任何出现在原始 gamedata 中但未在对应集合里认领的键，都会被 pluginAuditGaps 自动转成具名 Gap 拦截。
type PluginClaimSpec struct {
	AllowedModules map[string]bool         // 允许的非特限模组 ID（ISW 特限模组自动允许基础面板）
	TraitKeys      map[string]bool         // 特性与模组特性覆写中已消费的黑板键
	TalentKeys     map[string]bool         // 天赋与模组天赋覆写中已消费的黑板键
	SkillKeys      map[int]map[string]bool // 按槽号 (1..3) 区分已消费的技能黑板键
}

func pluginAuditGaps(src *PluginSourceSpec, opName string, instance int, skillActivates bool, claim PluginClaimSpec) []mechanisms.Gap {
	if src == nil {
		return []mechanisms.Gap{{
			ID: "plugin.missing_source", Status: "unimplemented", Source: "operator_spec",
			Operator: opName, Key: "custom_sources", Instance: instance,
			Reason: "缺少干员专属 PluginSourceSpec 证据载荷",
		}}
	}
	var gaps []mechanisms.Gap
	checkBB := func(sourceKind, sourceID, gapPrefix string, raw json.RawMessage, allowed map[string]bool) {
		nums, _, rawBB := extractRawBlackboardMap(raw)
		if len(nums) == 0 {
			return
		}
		var keys []string
		for k := range nums {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if allowed != nil && allowed[k] {
				continue
			}
			gaps = append(gaps, mechanisms.Gap{
				ID:            gapPrefix + "." + k,
				Status:        "unidentified",
				Source:        sourceKind,
				Operator:      opName,
				CharID:        src.CharID,
				SourceID:      sourceID,
				Key:           k,
				RawValue:      nums[k],
				RawBlackboard: cloneRawBlackboard(rawBB),
				RawSource:     append(json.RawMessage(nil), raw...),
				Instance:      instance,
				Reason:        fmt.Sprintf("%s (%s) 未认领黑板键 %s", opName, sourceID, k),
			})
		}
	}

	if len(src.TraitCandidate) > 0 {
		checkBB("trait", "trait", "trait.blackboard", src.TraitCandidate, claim.TraitKeys)
	}
	if len(src.ModuleTraitOverride) > 0 {
		checkBB("module_trait", src.ModuleID, "module.trait.blackboard", src.ModuleTraitOverride, claim.TraitKeys)
	}
	for _, tal := range src.Talents {
		checkBB("talent", fmt.Sprintf("talent:%d:%d", tal.Group, tal.Candidate), "talent.blackboard", tal.Raw, claim.TalentKeys)
	}
	for idx, mTal := range src.ModuleTalentOverrides {
		checkBB("module_talent", fmt.Sprintf("%s:part:%d", src.ModuleID, idx), "module.talent.blackboard", mTal, claim.TalentKeys)
	}
	if src.ModuleID != "" && claim.AllowedModules != nil && !claim.AllowedModules[src.ModuleID] {
		// 若是 ISW 特限模组（无常规战斗 ModuleTraitOverride / ModuleTalentOverrides），允许面板直通；否则报未识别模组
		if len(src.ModuleTraitOverride) > 0 || len(src.ModuleTalentOverrides) > 0 {
			gaps = append(gaps, mechanisms.Gap{
				ID:       "module.unrecognized." + src.ModuleID,
				Status:   "unimplemented",
				Source:   "module",
				Operator: opName,
				CharID:   src.CharID,
				SourceID: src.ModuleID,
				Key:      "module_id",
				Instance: instance,
				Reason:   fmt.Sprintf("%s 尚未认领专属模组 %s", opName, src.ModuleID),
			})
		}
	}
	if skillActivates && src.Slot > 0 && src.OperatorSkill != nil {
		var allowedSk map[string]bool
		if claim.SkillKeys != nil {
			allowedSk = claim.SkillKeys[src.Slot]
		}
		checkBB("skill", src.SkillID, "skill.blackboard", src.OperatorSkill.Raw, allowedSk)
	}
	return gaps
}
