package main

import (
	"encoding/json"
	"math"
	"strings"

	"rios-sim/mech"
)

// enemy_act56side.go 实现 SideStory「星星不愿入睡」(act56side) 全部 9 种敌人及 DS-8 首领「邪恶巫婆」机制。

const (
	act56EnemyDctppr = "enemy_10243_dctppr"
	act56EnemyDctdog = "enemy_10244_dctdog"
	act56EnemyDcttur = "enemy_10245_dcttur"
	act56EnemyDcttus = "enemy_10246_dcttus"
	act56EnemyDctles = "enemy_10247_dctles"
	act56EnemyDctapm = "enemy_10248_dctapm"
	act56EnemyDctthf = "enemy_10249_dctthf"
	act56EnemyDctmst = "enemy_10250_dctmst"
	act56EnemyDctpmg = "enemy_10251_dctpmg"
	act56EnemyDctwch = "enemy_1599_dctwch"
)

type act56EnemyState struct {
	kind       string // base enemy ID without _2 suffix
	elite      bool
	deathFired bool

	// dctppr Deathrattle
	pprAtkScale float64
	pprDozeDur  float64

	// dctdog DeathSp
	dogDeathSP float64

	// dcttur DropShell
	shellDropped       bool
	defDelta           float64
	moveSpeedSet       float64 // > 0 时覆盖基础移速
	dropShellDefDelta  float64
	dropShellMoveSpeed float64
	dropShellEnemyKey  string

	// dctles Passive
	hurtStacks      int
	lesDR           float64
	lesStackCap     int
	lesAtkPerStack  float64
	lesMovePerStack float64

	// dctapm ArrowRain
	attackCount    int
	apmAtkCountMax int
	apmAtkScale    float64
	apmDozeNormal  float64
	apmDozeDreamer float64

	// dctthf
	thiefFled        bool
	thfFleeMoveSpeed float64

	// dctmst SleepHeal
	sleepHealTimer  float64
	sleepHealActive bool
	sleepHealLeft   float64
	sleepHealTick   float64
	mstRange        float64
	mstHPRatio      float64
	mstSkillDur     float64
	mstSPCost       float64

	// dctpmg SummonBegin / SummonEnd
	pmgChannelLeft      float64
	pmgSummonTimer      float64
	pmgChannelDone      bool
	pmgSummonInterval   float64
	pmgFirstTrigger     float64
	pmgFirstFired       bool
	pmgSummonCnt        int
	pmgDamageResistance float64
	pmgSummonKey        string

	// 通用护盾/屏障（来自邪恶巫婆光环）
	barrierHP float64

	// 被邪恶巫婆二阶段【“睡吧睡吧——”】绑定的亡语
	witchDeathrattle      bool
	witchDeathrattleScale float64
	witchDozeRadius       float64
	witchDozeDuration     float64

	// 首领「邪恶巫婆」(enemy_1599_dctwch)
	witchFirstHide, witchCycleHide, witchDoom float64
	witchDoomValue, witchRoute                int
	witchBranch                               string
	witchHidden                               bool
	witchPhase                                int // 1 or 2
	witchRebornTimer                          float64
	witchRebornDuration                       float64
	witchInReborn                             bool
	witchSummonTimer                          float64
	witchSummonInterval                       float64
	witchSummonMaxCnt                         int
	witchSummonPerCast                        int
	witchSummonEnemyKey                       string
	witchSummonCount                          int
	witchAuraEnemyCD                          map[*enemy]float64
	witchAuraAllySPCD                         map[*operator]float64
	witchAuraEnemyAtk                         float64
	witchAuraBarrierRatio                     float64
	witchAuraEnemyBarrierCD                   float64
	witchAuraAllySPLoss                       float64
	witchAuraAllySPCDDur                      float64
	witchAuraDRCap                            float64
	witchAbnormalTimer                        float64
	witchAbnormalDur                          float64
	witchControlImmune                        float64
	witchImmuneDur                            float64
	witchBlockTimer                           float64
	witchInAuraAtkBonus                       float64 // 其他敌人吃到光环的攻击力加成
	witchInAuraOuterDR                        float64 // 其他敌人吃到光环的外部减伤
	witchInAuraTimer                          float64 // 光环刷新标记
}

type act56SkillSpec struct {
	PrefabKey    string
	Cooldown     float64
	InitCooldown float64
	SPCost       float64
	Nums         map[string]float64
	Strs         map[string]string
}

func act56BaseKind(enemyID string) (string, bool) {
	if strings.HasSuffix(enemyID, "_2") {
		return strings.TrimSuffix(enemyID, "_2"), true
	}
	if strings.HasPrefix(enemyID, act56EnemyDctpmg+"_") {
		return act56EnemyDctpmg, true
	}
	return enemyID, false
}

func act56UnwrapRawField(raw json.RawMessage) (json.RawMessage, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, false
	}
	var wrap struct {
		Defined *bool           `json:"m_defined"`
		Value   json.RawMessage `json:"m_value"`
	}
	if err := json.Unmarshal(raw, &wrap); err == nil && wrap.Defined != nil {
		if !*wrap.Defined {
			return nil, false
		}
		v := strings.TrimSpace(string(wrap.Value))
		if v == "" || v == "null" {
			return nil, false
		}
		return wrap.Value, true
	}
	return raw, true
}

func parseAct56SkillsFromRaw(rawSources []EnemyRawSource) map[string]act56SkillSpec {
	out := map[string]act56SkillSpec{}
	type rawSkill struct {
		PrefabKey    string  `json:"prefabKey"`
		Cooldown     float64 `json:"cooldown"`
		InitCooldown float64 `json:"initCooldown"`
		SPCost       float64 `json:"spCost"`
		Blackboard   []struct {
			Key      string  `json:"key"`
			Value    float64 `json:"value"`
			ValueStr *string `json:"valueStr"`
		} `json:"blackboard"`
	}
	for _, src := range rawSources {
		if len(src.Raw) == 0 {
			continue
		}
		var top map[string]json.RawMessage
		if err := json.Unmarshal(src.Raw, &top); err != nil {
			continue
		}
		rawSkillsField, ok := top["skills"]
		if !ok {
			continue
		}
		unwrapped, ok := act56UnwrapRawField(rawSkillsField)
		if !ok {
			continue
		}
		var skills []rawSkill
		if err := json.Unmarshal(unwrapped, &skills); err != nil || len(skills) == 0 {
			continue
		}
		clear(out)
		for _, sk := range skills {
			if sk.PrefabKey == "" {
				continue
			}
			parsed := act56SkillSpec{
				PrefabKey:    sk.PrefabKey,
				Cooldown:     sk.Cooldown,
				InitCooldown: sk.InitCooldown,
				SPCost:       sk.SPCost,
				Nums:         map[string]float64{},
				Strs:         map[string]string{},
			}
			for _, bb := range sk.Blackboard {
				if bb.Key == "" {
					continue
				}
				parsed.Nums[bb.Key] = bb.Value
				if bb.ValueStr != nil && strings.TrimSpace(*bb.ValueStr) != "" {
					parsed.Strs[bb.Key] = strings.TrimSpace(*bb.ValueStr)
				}
			}
			out[sk.PrefabKey] = parsed
		}
	}
	return out
}

func parseAct56TalentBBFromRaw(rawSources []EnemyRawSource) (map[string]float64, map[string]string) {
	nums := map[string]float64{}
	strs := map[string]string{}
	type rawBB struct {
		Key      string  `json:"key"`
		Value    float64 `json:"value"`
		ValueStr *string `json:"valueStr"`
	}
	for _, src := range rawSources {
		if len(src.Raw) == 0 {
			continue
		}
		var top map[string]json.RawMessage
		if err := json.Unmarshal(src.Raw, &top); err != nil {
			continue
		}
		rawBBField, ok := top["talentBlackboard"]
		if !ok {
			continue
		}
		unwrapped, ok := act56UnwrapRawField(rawBBField)
		if !ok {
			continue
		}
		var entries []rawBB
		if err := json.Unmarshal(unwrapped, &entries); err != nil {
			continue
		}
		for _, bb := range entries {
			if bb.Key == "" {
				continue
			}
			nums[bb.Key] = bb.Value
			if bb.ValueStr != nil && strings.TrimSpace(*bb.ValueStr) != "" {
				strs[bb.Key] = strings.TrimSpace(*bb.ValueStr)
			}
		}
	}
	return nums, strs
}

func act56EnemyMatchesSelector(enemyID string, enemies []string) bool {
	if len(enemies) == 0 {
		return true
	}
	for _, eid := range enemies {
		if eid == enemyID {
			return true
		}
	}
	return false
}

func applyAct56SkillBBMuls(enemyID, skillKey string, nums map[string]float64, muls []mech.Act56SkillBBMul) {
	for _, m := range muls {
		if m.Skill != skillKey || !act56EnemyMatchesSelector(enemyID, m.Enemies) {
			continue
		}
		for k, factor := range m.Factors {
			if cur, ok := nums[k]; ok {
				nums[k] = cur * factor
			}
		}
	}
}

func applyAct56TalentBBAdds(enemyID string, nums map[string]float64, adds []mech.Act56TalentBBAdd) {
	for _, a := range adds {
		if !act56EnemyMatchesSelector(enemyID, a.Enemies) {
			continue
		}
		for k, delta := range a.Deltas {
			if cur, ok := nums[k]; ok {
				nums[k] = cur + delta
			}
		}
	}
}

func isAct56EnemyID(enemyID string) bool {
	base, _ := act56BaseKind(enemyID)
	switch base {
	case act56EnemyDctppr, act56EnemyDctdog, act56EnemyDcttur, act56EnemyDcttus,
		act56EnemyDctles, act56EnemyDctapm, act56EnemyDctthf, act56EnemyDctmst,
		act56EnemyDctpmg, act56EnemyDctwch:
		return true
	}
	return false
}

func initAct56Enemy(e *enemy) {
	if e == nil || !isAct56EnemyID(e.spec.EnemyID) {
		return
	}
	base, elite := act56BaseKind(e.spec.EnemyID)
	rawSources := e.spec.RawSources
	var skillMuls []mech.Act56SkillBBMul
	var talentAdds []mech.Act56TalentBBAdd
	if e.sim != nil {
		skillMuls = e.sim.act56SkillBBMuls
		talentAdds = e.sim.act56TalentBBAdds
		if ow, ok := e.sim.act56EnemyOverwrites[e.spec.EnemyID]; ok && len(ow) > 0 {
			merged := make([]EnemyRawSource, 0, len(rawSources)+1)
			merged = append(merged, rawSources...)
			merged = append(merged, EnemyRawSource{Kind: "stage_overwrite", EnemyID: e.spec.EnemyID, Level: e.spec.Level, Raw: ow})
			rawSources = merged
		}
	}
	skills := parseAct56SkillsFromRaw(rawSources)
	talentNums, talentStrs := parseAct56TalentBBFromRaw(rawSources)

	st := &act56EnemyState{
		kind:  base,
		elite: elite,
	}
	switch base {
	case act56EnemyDctppr:
		nums := map[string]float64{"atk_scale": 1.0, "doze_duration": 5.0}
		if sk, ok := skills["Deathrattle"]; ok {
			for k, v := range sk.Nums {
				nums[k] = v
			}
		}
		applyAct56SkillBBMuls(e.spec.EnemyID, "Deathrattle", nums, skillMuls)
		st.pprAtkScale = nums["atk_scale"]
		st.pprDozeDur = nums["doze_duration"]
	case act56EnemyDctdog:
		if _, ok := talentNums["DeathSp.sp_gain"]; !ok {
			talentNums["DeathSp.sp_gain"] = 1.0
		}
		applyAct56TalentBBAdds(e.spec.EnemyID, talentNums, talentAdds)
		st.dogDeathSP = talentNums["DeathSp.sp_gain"]
	case act56EnemyDcttur:
		defDelta := -1500.0
		shellKey := act56EnemyDcttus
		if elite {
			defDelta = -1650.0
			shellKey = act56EnemyDcttus + "_2"
		}
		nums := map[string]float64{"def": defDelta, "move_speed": 0.6}
		if sk, ok := skills["DropShell"]; ok {
			for k, v := range sk.Nums {
				nums[k] = v
			}
			if ek := sk.Strs["enemy_key"]; ek != "" {
				shellKey = ek
			}
		}
		applyAct56SkillBBMuls(e.spec.EnemyID, "DropShell", nums, skillMuls)
		st.dropShellDefDelta = nums["def"]
		st.dropShellMoveSpeed = nums["move_speed"]
		st.dropShellEnemyKey = shellKey
	case act56EnemyDctles:
		if e.spec.ApplyWay == "" || e.spec.ApplyWay == "MELEE" {
			e.spec.ApplyWay = "RANGED"
		}
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 1.5
		}
		defaults := map[string]float64{
			"Passive.damage_resistance":    0.8,
			"Passive.stack_cap":            10.0,
			"Passive.atk_per_stack":        80.0,
			"Passive.move_speed_per_stack": 0.1,
		}
		for k, v := range defaults {
			if _, ok := talentNums[k]; !ok {
				talentNums[k] = v
			}
		}
		applyAct56TalentBBAdds(e.spec.EnemyID, talentNums, talentAdds)
		st.lesDR = talentNums["Passive.damage_resistance"]
		st.lesStackCap = int(math.Round(talentNums["Passive.stack_cap"]))
		if st.lesStackCap <= 0 {
			st.lesStackCap = 10
		}
		st.lesAtkPerStack = talentNums["Passive.atk_per_stack"]
		st.lesMovePerStack = talentNums["Passive.move_speed_per_stack"]
	case act56EnemyDctapm:
		if e.spec.ApplyWay == "" || e.spec.ApplyWay == "MELEE" {
			e.spec.ApplyWay = "RANGED"
		}
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 1.8
		}
		nums := map[string]float64{
			"attack_count_max":      3.0,
			"atk_scale":             1.0,
			"doze_duration_normal":  4.0,
			"doze_duration_dreamer": 12.0,
		}
		if sk, ok := skills["ArrowRain"]; ok {
			for k, v := range sk.Nums {
				nums[k] = v
			}
		}
		applyAct56SkillBBMuls(e.spec.EnemyID, "ArrowRain", nums, skillMuls)
		st.apmAtkCountMax = int(math.Round(nums["attack_count_max"]))
		if st.apmAtkCountMax <= 0 {
			st.apmAtkCountMax = 3
		}
		st.apmAtkScale = nums["atk_scale"]
		st.apmDozeNormal = nums["doze_duration_normal"]
		st.apmDozeDreamer = nums["doze_duration_dreamer"]
	case act56EnemyDctthf:
		e.spec.LifeCost = 0
		if _, ok := talentNums["Passive.move_speed"]; !ok {
			talentNums["Passive.move_speed"] = 0.55
		}
		applyAct56TalentBBAdds(e.spec.EnemyID, talentNums, talentAdds)
		st.thfFleeMoveSpeed = talentNums["Passive.move_speed"]
	case act56EnemyDctmst:
		if e.spec.ApplyWay == "" || e.spec.ApplyWay == "MELEE" {
			e.spec.ApplyWay = "RANGED"
		}
		nums := map[string]float64{
			"range_radius":   1.5,
			"hp_ratio":       0.05,
			"skill_duration": 8.0,
		}
		spCost := 10.0
		if sk, ok := skills["SleepHeal"]; ok {
			for k, v := range sk.Nums {
				nums[k] = v
			}
			if sk.SPCost > 0 {
				spCost = sk.SPCost
			}
		}
		applyAct56SkillBBMuls(e.spec.EnemyID, "SleepHeal", nums, skillMuls)
		st.mstRange = nums["range_radius"]
		st.mstHPRatio = nums["hp_ratio"]
		st.mstSkillDur = nums["skill_duration"]
		st.mstSPCost = spCost
	case act56EnemyDctpmg:
		if e.spec.ApplyWay == "" || e.spec.ApplyWay == "MELEE" {
			e.spec.ApplyWay = "RANGED"
		}
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 1.5
		}
		defInterval := 10.0
		defSummonKey := act56EnemyDctdog
		if elite {
			defInterval = 5.0
			defSummonKey = act56EnemyDctdog + "_2"
		}
		nums := map[string]float64{
			"summon_duration":        75.0,
			"interval":               defInterval,
			"cnt":                    1.0,
			"damage_resistance":      0.5,
			"first_trigger_interval": 0.0,
		}
		summonKey := defSummonKey
		if sk, ok := skills["SummonBegin"]; ok {
			for k, v := range sk.Nums {
				nums[k] = v
			}
			if ek := sk.Strs["enemy_key"]; ek != "" {
				summonKey = ek
			}
		}
		applyAct56SkillBBMuls(e.spec.EnemyID, "SummonBegin", nums, skillMuls)
		st.pmgChannelLeft = nums["summon_duration"]
		st.pmgSummonTimer = 0.0
		st.pmgSummonInterval = math.Max(0.1, nums["interval"])
		st.pmgFirstTrigger = nums["first_trigger_interval"]
		st.pmgSummonCnt = int(math.Round(nums["cnt"]))
		if st.pmgSummonCnt <= 0 {
			st.pmgSummonCnt = 1
		}
		st.pmgDamageResistance = math.Min(1.0, math.Max(0.0, nums["damage_resistance"]))
		st.pmgSummonKey = summonKey
	case act56EnemyDctwch:
		e.spec.IsFlying = true
		e.spec.ApplyWay = "RANGED"
		e.spec.DamageType = "magic"
		if e.spec.AttackRange <= 0 {
			e.spec.AttackRange = 2.0
		}
		defaults := map[string]float64{
			"Reborn.disappear_duration":         3.0,
			"SummonController.interval":         8.0,
			"SummonController.summon_max_cnt":   5.0,
			"SummonController.cnt":              1.0,
			"AuraConfig.enemy_atk":              0.2,
			"AuraConfig.barrier_hp_ratio":       0.25,
			"AuraConfig.enemy_barrier_cd":       1.0,
			"AuraConfig.ally_sp_loss":           5.0,
			"AuraConfig.ally_sp_cd":             1.0,
			"AuraConfig.damage_resistance_cap":  0.9,
			"AbnormalCounter.abnormal_duration": 8.0,
			"AbnormalCounter.immune_duration":   10.0,
		}
		for k, v := range defaults {
			if _, ok := talentNums[k]; !ok {
				talentNums[k] = v
			}
		}
		applyAct56TalentBBAdds(e.spec.EnemyID, talentNums, talentAdds)
		st.witchPhase = 1
		st.witchRebornDuration = bossNum(talentNums, "Reborn.duration", 1)
		st.witchFirstHide = bossNum(talentNums, "Reborn.reborn_disappear_duration", 8)
		st.witchCycleHide = talentNums["Reborn.disappear_duration"]
		st.witchDoom = 300
		if sk, ok := skills["Doom"]; ok {
			st.witchDoom = sk.InitCooldown
		}
		st.witchDoomValue = int(bossNum(skills["Doom"].Nums, "value", -100))
		st.witchBranch = talentStrs["Reborn.branch_id"]
		if st.witchBranch == "" {
			st.witchBranch = "dctwch_p2_route"
		}
		st.witchRoute = int(talentNums["Reborn.p2_branch_index"])
		st.witchSummonInterval = math.Max(0.1, talentNums["SummonController.interval"])
		st.witchSummonMaxCnt = int(math.Round(talentNums["SummonController.summon_max_cnt"]))
		if st.witchSummonMaxCnt <= 0 {
			st.witchSummonMaxCnt = 5
		}
		st.witchSummonPerCast = int(math.Round(talentNums["SummonController.cnt"]))
		if st.witchSummonPerCast <= 0 {
			st.witchSummonPerCast = 1
		}
		if ek := talentStrs["SummonController.enemy_key"]; ek != "" {
			st.witchSummonEnemyKey = ek
		} else if elite || e.spec.Level >= 1 {
			st.witchSummonEnemyKey = act56EnemyDcttur + "_2"
		} else {
			st.witchSummonEnemyKey = act56EnemyDcttur
		}
		st.witchAuraEnemyAtk = talentNums["AuraConfig.enemy_atk"]
		st.witchAuraBarrierRatio = talentNums["AuraConfig.barrier_hp_ratio"]
		st.witchAuraEnemyBarrierCD = math.Max(0.1, talentNums["AuraConfig.enemy_barrier_cd"])
		st.witchAuraAllySPLoss = talentNums["AuraConfig.ally_sp_loss"]
		st.witchAuraAllySPCDDur = math.Max(0.1, talentNums["AuraConfig.ally_sp_cd"])
		st.witchAuraDRCap = math.Min(1.0, math.Max(0.0, talentNums["AuraConfig.damage_resistance_cap"]))
		st.witchAbnormalDur = math.Max(0.1, talentNums["AbnormalCounter.abnormal_duration"])
		st.witchImmuneDur = math.Max(0.1, talentNums["AbnormalCounter.immune_duration"])
		st.witchAuraEnemyCD = make(map[*enemy]float64)
		st.witchAuraAllySPCD = make(map[*operator]float64)
	}
	e.act56 = st
}

func (e *enemy) act56DefDelta() float64 {
	if e == nil || e.act56 == nil {
		return 0
	}
	return e.act56.defDelta
}

func (e *enemy) act56AtkDelta() float64 {
	if e == nil || e.act56 == nil {
		return 0
	}
	if e.act56.kind == act56EnemyDctles {
		perStack := e.act56.lesAtkPerStack
		if perStack == 0 {
			perStack = 80.0
		}
		return float64(e.act56.hurtStacks) * perStack
	}
	return 0
}

func (e *enemy) act56AtkMul() float64 {
	if e == nil || e.act56 == nil {
		return 1.0
	}
	if e.act56.witchInAuraTimer > 0 && e.act56.witchInAuraAtkBonus > 0 {
		return 1.0 + e.act56.witchInAuraAtkBonus
	}
	return 1.0
}

func (e *enemy) act56MoveSpeedMul() float64 {
	if e == nil || e.act56 == nil {
		return 1.0
	}
	st := e.act56
	if st.moveSpeedSet > 0 && e.spec.MoveSpeed > 0 {
		return st.moveSpeedSet / e.spec.MoveSpeed
	}
	if st.kind == act56EnemyDctles && st.hurtStacks > 0 {
		perStack := st.lesMovePerStack
		if perStack == 0 {
			perStack = 0.1
		}
		return 1.0 + float64(st.hurtStacks)*perStack
	}
	if st.kind == act56EnemyDctwch && st.witchInReborn {
		return 0
	}
	if st.kind == act56EnemyDctwch && st.witchPhase == 2 && e.spec.MoveSpeed > 0 {
		return 1 + 1/e.spec.MoveSpeed
	}
	return 1.0
}

func (e *enemy) act56EffectiveMoveSpeed() float64 {
	if e == nil || e.sim == nil {
		return 0
	}
	return e.spec.MoveSpeed * e.sim.spec.SpeedScale * e.haste * e.sluggishFactor() * e.act56MoveSpeedMul()
}

func act56IsCellInDream(c *simCtx, cell [2]int) bool {
	if c == nil || c.dreamCells == nil {
		return false
	}
	return c.dreamCells[cell]
}

func act56OperatorCell(op *operator) [2]int {
	return [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
}

func act56Dist(a, b [2]float64) float64 {
	return math.Hypot(a[0]-b[0], a[1]-b[1])
}

func act56WitchAuraRadius(phase int) float64 {
	if phase >= 2 {
		return 1.8
	}
	return 2.8
}

// act56FilterDamage 处理 act56side 敌人的受击减伤、屏障吸收与受击触发（DropShell / hurt_stack）。
func act56FilterDamage(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if e == nil || amount <= 0 {
		return amount
	}
	st := e.act56
	if st == nil {
		return amount
	}
	if st.kind == act56EnemyDctwch && st.witchInReborn {
		return 0
	}
	// 1. 邪恶巫婆光环的外部减伤（自身及光环内敌人对光环外伤害减免，随巫婆移速提高，上限 0.9）
	if isPhysOrArtsDamage(dmgType) {
		if st.witchInAuraTimer > 0 && st.witchInAuraOuterDR > 0 && src != nil {
			// 判断来源是否在光环内（若未在光环内则吃减伤）
			dr := math.Min(0.9, math.Max(0, st.witchInAuraOuterDR))
			amount *= (1.0 - dr)
		}
		// 2. dctles 正面减伤（默认 80%）
		if st.kind == act56EnemyDctles {
			if src != nil && e.blockedBy == src {
				dr := st.lesDR
				if dr <= 0 {
					dr = 0.8
				}
				amount *= (1.0 - math.Min(1.0, dr))
			}
		}
		// 3. dctpmg 引导召唤期间减伤（默认 50%，EX-7 FOUR_STAR 经 enemy_skill_blackb_mul 提升至 90%）
		if st.kind == act56EnemyDctpmg && st.pmgChannelLeft > 0 {
			dr := math.Min(1.0, math.Max(0.0, st.pmgDamageResistance))
			amount *= (1.0 - dr)
		}
		// 4. 屏障吸收
		if st.barrierHP > 0 {
			if st.barrierHP >= amount {
				st.barrierHP -= amount
				return 0
			}
			amount -= st.barrierHP
			st.barrierHP = 0
		}
	}
	// 5. dctles 受击叠层 (cap 10)
	if st.kind == act56EnemyDctles {
		capCnt := st.lesStackCap
		if capCnt <= 0 {
			capCnt = 10
		}
		if st.hurtStacks < capCnt {
			st.hurtStacks++
		}
	}
	// 6. dcttur 首次受击脱壳 (DropShell)
	if st.kind == act56EnemyDcttur && !st.shellDropped && e.sim != nil {
		st.shellDropped = true
		st.defDelta = st.dropShellDefDelta
		if st.defDelta == 0 {
			if st.elite {
				st.defDelta = -1650
			} else {
				st.defDelta = -1500
			}
		}
		st.moveSpeedSet = st.dropShellMoveSpeed
		if st.moveSpeedSet <= 0 {
			st.moveSpeedSet = 0.6
		}
		shellID := st.dropShellEnemyKey
		if shellID == "" {
			shellID = act56EnemyDcttus
			if st.elite {
				shellID = act56EnemyDcttus + "_2"
			}
		}
		e.sim.spawnAct56EnemyAt(shellID, e.position, e.spec.Legs, e.legIndex, false)
	}
	return amount
}

// spawnAct56EnemyAt 在指定位置与路径进度召唤一只 act56side 敌人（供 DropShell / dctpmg / dctwch 使用）。
func (c *simCtx) spawnAct56EnemyAt(enemyID string, pos [2]float64, legs []LegSpec, legIdx int, bindWitchDeathrattle bool) *enemy {
	if c == nil || c.enemies == nil {
		return nil
	}
	base, elite := act56BaseKind(enemyID)
	sp := SpawnSpec{
		Name:       enemyID,
		EnemyID:    enemyID,
		DamageType: "physical",
		ApplyWay:   "MELEE",
		LifeCost:   1,
		Legs:       legs,
	}
	matchedFromStage := false
	if c.spec != nil {
		for _, cand := range c.spec.Spawns {
			if cand.EnemyID == enemyID {
				sp = cand
				sp.Legs = legs
				sp.RawSources = cloneEnemySources(cand.RawSources)
				matchedFromStage = true
				break
			}
		}
	}
	if !matchedFromStage {
		switch base {
		case act56EnemyDcttus:
			sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.Weight, sp.LifeCost, sp.TauntLevel = 10000, 0, 1500, 0, 0, 3.0, 2, 0, 1
			if elite {
				sp.HP, sp.DEF = 12000, 1650
			}
		case act56EnemyDctdog:
			sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.Weight = 4500, 300, 100, 10, 1.5, 1.4, 0
			if elite {
				sp.HP, sp.ATK, sp.DEF = 6500, 350, 150
			}
		case act56EnemyDcttur:
			sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.Weight = 15000, 600, 1500, 30, 0.5, 3.0, 3
			if elite {
				sp.HP, sp.ATK, sp.DEF = 18000, 650, 1650
			}
		case act56EnemyDctles:
			sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.AttackRange, sp.Weight, sp.ApplyWay = 10000, 150, 120, 15, 0.75, 3.0, 1.5, 2, "RANGED"
			if elite {
				sp.HP, sp.ATK, sp.DEF = 12000, 250, 150
			}
		case act56EnemyDctthf:
			sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.AttackRange, sp.Weight, sp.ApplyWay, sp.LifeCost = 9000, 650, 320, 30, 0.75, 2.5, 1.2, 2, "RANGED", 0
			if elite {
				sp.HP, sp.ATK = 11000, 750
			}
		case act56EnemyDctpmg:
			sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.AttackRange, sp.Weight, sp.ApplyWay = 10000, 400, 350, 50, 0.65, 3.5, 1.5, 2, "RANGED"
			if elite {
				sp.HP, sp.ATK, sp.DEF = 15000, 480, 390
			}
		default:
			sp.HP, sp.ATK, sp.DEF, sp.RES, sp.MoveSpeed, sp.Interval, sp.Weight = 3000, 300, 200, 10, 0.8, 2.0, 1
		}
	}
	idx := c.nextEnemyIndex
	c.nextEnemyIndex++
	ne := newEnemy(sp, idx, pos, c)
	ne.legIndex = legIdx
	initAct56Enemy(ne)
	if bindWitchDeathrattle && ne.act56 != nil {
		ne.act56.witchDeathrattle = true
		ne.act56.witchDeathrattleScale = 1.0
		ne.act56.witchDozeRadius = 1.3
		ne.act56.witchDozeDuration = 4.0
	}
	*c.enemies = append(*c.enemies, ne)
	return ne
}

// Intercept lethal damage before resolve can award a kill or end the stage.
func startWitchRebirth(e *enemy) bool {
	st := e.act56
	if st.kind != act56EnemyDctwch || st.witchPhase != 1 || st.witchInReborn {
		return false
	}
	st.witchInReborn = true
	st.witchRebornTimer = st.witchRebornDuration
	e.hp = 1
	setBossImmunity(e, true)
	e.spec.SkillAtkNoNormal = true
	releaseEnemyBlock(e)
	return true
}

func witchRouteEnd(e *enemy) bool {
	st := e.act56
	if st.kind != act56EnemyDctwch {
		return false
	}
	if st.witchInReborn {
		return true
	}
	if st.witchPhase != 2 {
		return false
	}
	st.witchRoute++
	st.witchInReborn = true
	st.witchHidden = true
	st.witchRebornTimer = st.witchCycleHide
	e.offMap = true
	setBossImmunity(e, true)
	e.spec.SkillAtkNoNormal = true
	releaseEnemyBlock(e)
	return true
}

// tickAct56Enemies 每帧推进所有 act56side 敌人的技能、召唤、光环与Boss转阶段。
func (c *simCtx) tickAct56Enemies(dt, t float64) {
	if c == nil || c.enemies == nil || c.ops == nil {
		return
	}
	enemies := *c.enemies
	ops := *c.ops
	for _, e := range enemies {
		if e == nil || e.leaked || (e.offMap && (e.act56 == nil || !e.act56.witchHidden)) {
			continue
		}
		st := e.act56
		if st == nil {
			continue
		}
		if st.witchInAuraTimer > 0 {
			st.witchInAuraTimer = math.Max(0, st.witchInAuraTimer-dt)
		}

		if st.kind == act56EnemyDctwch {
			if !e.alive() && startWitchRebirth(e) {
				continue
			}
			if st.witchPhase == 2 && e.alive() {
				st.witchDoom -= dt
				if st.witchDoom <= 1e-9 {
					c.addLife(st.witchDoomValue)
					releaseEnemyBlock(e)
					e.hp = 0
					e.offMap = true
					e.costAwarded = true
					st.witchHidden = false
					continue
				}
			}
			if st.witchInReborn {
				st.witchRebornTimer -= dt
				if st.witchRebornTimer > 1e-9 {
					continue
				}
				if !st.witchHidden {
					e.hp = e.spec.HP
					st.witchHidden = true
					e.offMap = true
					st.witchRebornTimer += st.witchFirstHide
					if st.witchRebornTimer > 1e-9 {
						continue
					}
				}
				st.witchInReborn = false
				st.witchHidden = false
				e.offMap = false
				setBossImmunity(e, false)
				e.spec.SkillAtkNoNormal = false
				routes := e.spec.BossBranches[st.witchBranch]
				if len(routes) > 0 {
					switchBossRoute(e, routes[st.witchRoute%len(routes)])
				} else {
					switchBossRoute(e, e.spec)
				}
				if st.witchPhase == 1 {
					st.witchPhase = 2
					if c.verdict != nil {
						c.verdict.Events = append(c.verdict.Events, Event{T: t, Kind: "reborn", Who: e.spec.Name})
					}
				}
				continue
			}
		}
		if !e.alive() {
			continue
		}

		switch st.kind {
		case act56EnemyDctpmg:
			if st.pmgChannelLeft > 0 {
				st.pmgChannelLeft -= dt
				st.pmgSummonTimer += dt
				interval := st.pmgSummonInterval
				if interval <= 0 {
					interval = 10.0
					if st.elite {
						interval = 5.0
					}
				}
				summonKey := st.pmgSummonKey
				if summonKey == "" {
					summonKey = act56EnemyDctdog
					if st.elite {
						summonKey += "_2"
					}
				}
				cnt := st.pmgSummonCnt
				if cnt <= 0 {
					cnt = 1
				}
				if !st.pmgFirstFired && st.pmgFirstTrigger > 0 {
					if st.pmgSummonTimer >= st.pmgFirstTrigger {
						st.pmgSummonTimer -= st.pmgFirstTrigger
						st.pmgFirstFired = true
						for i := 0; i < cnt; i++ {
							c.spawnAct56EnemyAt(summonKey, e.position, e.spec.Legs, e.legIndex, false)
						}
					}
				} else {
					for st.pmgSummonTimer >= interval {
						st.pmgSummonTimer -= interval
						for i := 0; i < cnt; i++ {
							c.spawnAct56EnemyAt(summonKey, e.position, e.spec.Legs, e.legIndex, false)
						}
					}
				}
			}
		case act56EnemyDctmst:
			mstRange := st.mstRange
			if mstRange <= 0 {
				mstRange = 1.5
			}
			hpRatio := st.mstHPRatio
			if hpRatio <= 0 {
				hpRatio = 0.05
			}
			if st.sleepHealActive {
				st.sleepHealLeft -= dt
				st.sleepHealTick += dt
				for st.sleepHealTick >= 1.0 {
					st.sleepHealTick -= 1.0
					for _, op := range ops {
						if op.alive() && act56Dist(e.position, op.cell) <= mstRange {
							op.hp = math.Min(op.maxHP(), op.hp+op.maxHP()*hpRatio)
						}
					}
				}
				if st.sleepHealLeft <= 0 {
					st.sleepHealActive = false
				}
			} else {
				st.sleepHealTimer += dt
				spCost := st.mstSPCost
				if spCost <= 0 {
					spCost = 10.0
				}
				if st.sleepHealTimer >= spCost {
					st.sleepHealTimer = 0
					st.sleepHealActive = true
					dur := st.mstSkillDur
					if dur <= 0 {
						dur = 8.0
					}
					st.sleepHealLeft = dur
					st.sleepHealTick = 0
					for _, op := range ops {
						if op.alive() && act56Dist(e.position, op.cell) <= mstRange {
							c.SetOperatorDoze(op.slot, dur)
						}
					}
				}
			}
		case act56EnemyDctwch:
			// 异常解除与免疫计数
			if st.witchControlImmune > 0 {
				st.witchControlImmune = math.Max(0, st.witchControlImmune-dt)
				e.stunTimer = 0
				e.freezeTimer = 0
			} else if e.stunTimer > 0 || e.frozen() {
				st.witchAbnormalTimer += dt
				abnDur := st.witchAbnormalDur
				if abnDur <= 0 {
					abnDur = 8.0
				}
				if st.witchAbnormalTimer >= abnDur {
					st.witchAbnormalTimer = 0
					immDur := st.witchImmuneDur
					if immDur <= 0 {
						immDur = 10.0
					}
					st.witchControlImmune = immDur
					e.stunTimer = 0
					e.freezeTimer = 0
				}
			} else {
				st.witchAbnormalTimer = 0
			}
			// 阻挡计数触发（BlockCounterParams）
			if e.blockedBy != nil {
				st.witchBlockTimer += dt
			}

			// 召唤小弟（SummonController: 默认 interval=8, max=5；EX-8 覆盖 interval=16，突袭 += -4 -> 12）
			st.witchSummonTimer += dt
			summonInterval := st.witchSummonInterval
			if summonInterval <= 0 {
				summonInterval = 8.0
			}
			maxCnt := st.witchSummonMaxCnt
			if maxCnt <= 0 {
				maxCnt = 5
			}
			perCast := st.witchSummonPerCast
			if perCast <= 0 {
				perCast = 1
			}
			if st.witchSummonTimer >= summonInterval && st.witchSummonCount < maxCnt {
				st.witchSummonTimer -= summonInterval
				summonKey := st.witchSummonEnemyKey
				if summonKey == "" {
					summonKey = act56EnemyDcttur
					if st.elite || e.spec.Level >= 1 {
						summonKey += "_2"
					}
				}
				for i := 0; i < perCast && st.witchSummonCount < maxCnt; i++ {
					st.witchSummonCount++
					c.spawnAct56EnemyAt(summonKey, e.position, e.spec.Legs, e.legIndex, st.witchPhase >= 2)
				}
			}

			// 光环生效（AuraConfig）
			radius := act56WitchAuraRadius(st.witchPhase)
			bossSpeed := e.act56EffectiveMoveSpeed()
			drCap := st.witchAuraDRCap
			if drCap <= 0 {
				drCap = 0.9
			}
			outerDR := math.Min(drCap, 0.35*bossSpeed)
			st.witchInAuraTimer = dt * 1.5
			st.witchInAuraOuterDR = outerDR
			atkBonus := st.witchAuraEnemyAtk
			if atkBonus <= 0 {
				atkBonus = 0.2
			}
			barrierRatio := st.witchAuraBarrierRatio
			if barrierRatio <= 0 {
				barrierRatio = 0.25
			}
			barrierCD := st.witchAuraEnemyBarrierCD
			if barrierCD <= 0 {
				barrierCD = 1.0
			}
			spLoss := st.witchAuraAllySPLoss
			if spLoss <= 0 {
				spLoss = 5.0
			}
			spCD := st.witchAuraAllySPCDDur
			if spCD <= 0 {
				spCD = 1.0
			}
			for _, other := range enemies {
				if other == nil || !other.alive() || other == e {
					continue
				}
				if act56Dist(e.position, other.position) <= radius {
					if other.act56 == nil {
						other.act56 = &act56EnemyState{}
					}
					other.act56.witchInAuraTimer = dt * 1.5
					other.act56.witchInAuraAtkBonus = atkBonus
					other.act56.witchInAuraOuterDR = outerDR
					cd := st.witchAuraEnemyCD[other] - dt
					if cd <= 0 {
						other.act56.barrierHP = math.Max(other.act56.barrierHP, other.spec.HP*barrierRatio)
						st.witchAuraEnemyCD[other] = barrierCD
					} else {
						st.witchAuraEnemyCD[other] = cd
					}
				}
			}
			for _, op := range ops {
				if op == nil || !op.alive() {
					continue
				}
				if act56Dist(e.position, op.cell) <= radius {
					cd := st.witchAuraAllySPCD[op] - dt
					if cd <= 0 {
						c.OperatorAddSP(op.slot, -spLoss)
						st.witchAuraAllySPCD[op] = spCD
					} else {
						st.witchAuraAllySPCD[op] = cd
					}
				}
			}
		}
	}
}

// act56OnEnemyAttackHit 处理敌人命中干员时的特殊效果（dctapm 箭雨 / dctthf 窃技力并逃跑）。
func act56OnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	if e == nil || e.act56 == nil || op == nil {
		return
	}
	st := e.act56
	switch st.kind {
	case act56EnemyDctapm:
		st.attackCount++
		maxCnt := st.apmAtkCountMax
		if maxCnt <= 0 {
			maxCnt = 3
		}
		if st.attackCount >= maxCnt {
			st.attackCount = 0
			atkScale := st.apmAtkScale
			if atkScale <= 0 {
				atkScale = 1.0
			}
			dozeNorm := st.apmDozeNormal
			if dozeNorm <= 0 {
				dozeNorm = 4.0
			}
			dozeDream := st.apmDozeDreamer
			if dozeDream <= 0 {
				dozeDream = 12.0
			}
			for _, target := range ops {
				if target == nil || !target.alive() {
					continue
				}
				if act56Dist(op.cell, target.cell) <= 1.2 {
					raw := e.atk()
					dmg := resolveDamage(raw, "PHYSICAL", atkScale, target.defense(), target.res(), target.dodgeVs("PHYSICAL"))
					target.take(dmg)
					doze := dozeNorm
					if e.sim != nil && act56IsCellInDream(e.sim, act56OperatorCell(target)) {
						doze = dozeDream
					}
					if e.sim != nil {
						e.sim.SetOperatorDoze(target.slot, doze)
					}
				}
			}
		}
	case act56EnemyDctthf:
		if !st.thiefFled {
			st.thiefFled = true
			op.sp = 0
			op.spClock.Reset()
			if e.sim != nil {
				e.sim.SetOperatorDoze(op.slot, 12.0)
			}
			fleeMS := st.thfFleeMoveSpeed
			if fleeMS <= 0 {
				fleeMS = 0.55
			}
			st.moveSpeedSet = fleeMS
			e.spec.LifeCost = 0
		}
	}
}

// act56OnEnemyDeath 处理 act56side 敌人被击倒时的亡语与击杀回费/回技力。
func act56OnEnemyDeath(e *enemy, ops []*operator, t float64) {
	if e == nil || e.act56 == nil || e.act56.deathFired {
		return
	}
	st := e.act56
	st.deathFired = true
	switch st.kind {
	case act56EnemyDctppr:
		if e.lastHitBy != nil && e.lastHitBy.alive() {
			scale := st.pprAtkScale
			if scale <= 0 {
				scale = 1.0
			}
			dozeDur := st.pprDozeDur
			if dozeDur <= 0 {
				dozeDur = 5.0
			}
			dmg := resolveDamage(e.atk(), "PHYSICAL", scale, e.lastHitBy.defense(), e.lastHitBy.res(), e.lastHitBy.dodgeVs("PHYSICAL"))
			e.lastHitBy.take(dmg)
			if e.sim != nil {
				e.sim.SetOperatorDoze(e.lastHitBy.slot, dozeDur)
			}
		}
	case act56EnemyDctdog:
		if e.lastHitBy != nil && e.lastHitBy.alive() && e.sim != nil {
			spGain := st.dogDeathSP
			if spGain <= 0 {
				spGain = 1.0
			}
			e.sim.OperatorAddSP(e.lastHitBy.slot, spGain)
		}
	}
	if st.witchDeathrattle && ops != nil {
		for _, op := range ops {
			if op != nil && op.alive() && act56Dist(e.position, op.cell) <= st.witchDozeRadius {
				dmg := resolveDamage(e.atk()*st.witchDeathrattleScale, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
				op.take(dmg)
				if e.sim != nil {
					e.sim.SetOperatorDoze(op.slot, st.witchDozeDuration)
				}
			}
		}
	}
}
