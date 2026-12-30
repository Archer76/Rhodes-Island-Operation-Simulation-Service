package main

import (
	"encoding/json"
	"fmt"
	"math"
	"rios-sim/mechanisms"
	"strings"
)

func cloneRawBlackboard(raw []json.RawMessage) []json.RawMessage {
	if raw == nil {
		return nil
	}
	out := make([]json.RawMessage, len(raw))
	for i, b := range raw {
		out[i] = append(json.RawMessage(nil), b...)
	}
	return out
}

// Claims are source-aware: a shared blackboard parser recognizing a key does
// not prove that the selected skill/talent has a battle consumer for it.
func skillMechanismGaps(meta SkillMeta, charID, name string, slot int, baseRange string) []mechanisms.Gap {
	var gaps []mechanisms.Gap
	add := func(id, status, key, reason string) {
		gaps = append(gaps, mechanisms.Gap{ID: id, Status: status, Source: "skill", Operator: name, CharID: charID,
			SourceID: meta.SkillID, SourceName: meta.Name, Key: key, RawValue: meta.Blackboard[key], Reason: reason,
			RawBlackboard: cloneRawBlackboard(meta.RawBlackboard), RawSource: append(json.RawMessage(nil), meta.RawSource...), Description: meta.RawDescription, Slot: slot, Level: meta.Level})
	}
	consumed := map[string]bool{"atk": true, "def": true, "max_hp": true, "attack_speed": true, "base_attack_time": true, "cost": true, "atk_scale": true, "times": true}
	if charID == wangCharID {
		consumed = map[string]bool{}
	}
	if charID == chen3CharID && meta.SkillID == "skchr_chen3_3" {
		consumed["hp_ratio"] = true
		consumed["projectile_min_atk_scale"] = true
		consumed["attack@atk_scale"] = true
		consumed["attack@max_target"] = true
	}
	if charID == chen3CharID && meta.SkillID == "skchr_chen3_2" {
		consumed["chen3_s2[respawn_buff].atk"] = true
		consumed["chen3_s2[respawn_buff].prob"] = true
	}
	if charID == sbell2CharID {
		switch meta.SkillID {
		case "skchr_sbell2_1":
			consumed["force"] = true
			consumed["cold"] = true
			consumed["trig_cnt"] = true
		case "skchr_sbell2_3":
			consumed["magic_resist_penetrate_fixed"] = true
			consumed["attract_time"] = true
			consumed["interval"] = true
			consumed["attack@atk_scale_s3"] = true
		}
	}
	if charID == ulpiaCharID {
		switch meta.SkillID {
		case "skchr_ulpia_1":
			consumed["max_target"] = true
			consumed["force"] = true
		case "skchr_ulpia_3":
			consumed["stun"] = true
			consumed["projectile_range"] = true
		}
	}
	if charID == radianCharID {
		switch meta.SkillID {
		case "skchr_radian_1":
			consumed["hp_ratio"] = true
			consumed["cnt"] = true
		case "skchr_radian_2":
			consumed["cnt"] = true
		case "skchr_radian_3":
			consumed["cnt"] = true
			consumed["sluggish"] = true
			consumed["attack@sluggish"] = true
			consumed["weak[magic][limit]"] = true
			consumed["attack@weak[magic][limit]"] = true
			consumed["damage_scale"] = true
			consumed["attack@damage_scale"] = true
		}
	}
	if _, exact := instantSelfHealRatio(meta); exact {
		consumed["heal_scale"] = true
	}
	dispSpec, dispKeys, dispSemOK := ParseMechDisplacementSpec("skill", meta.RawDescription, meta.Blackboard, meta.Duration)
	if dispSpec.HasEnemyDisp() {
		for _, k := range dispKeys {
			consumed[k] = true
		}
	}
	if _, ok := ParseBlockOverrideRules("skill", meta.RawDescription, meta.Blackboard); ok {
		consumed["block_cnt"] = true
		consumed["block_radius_scale"] = true
		consumed["attack@block_radius_scale"] = true
	}
	missing := map[string]string{"heal_scale": "该来源的治疗、吸血或治疗修正尚无完整战斗消费者", "ability_range_forward_extend": "技能射程前移未接入战斗", "attack@range_scale": "技能溅射范围缩放未接入战斗", "prob": "技能概率事件未完整建模", "attack@prob": "技能概率事件未完整建模", "sp": "技能黑板技力效果未接入战斗", "duration": "黑板持续时间未有来源明确的战斗消费者"}
	for _, k := range mechanisms.Keys(meta.Blackboard) {
		if consumed[k] {
			continue
		}
		if reason, ok := missing[k]; ok {
			add("skill."+k, "unimplemented", k, reason)
		} else {
			add("skill.blackboard."+k, "unidentified", k, "当前技能载荷尚无已认领的战斗机制")
		}
	}
	_, exactRange := exactSkillTargetRange(meta)
	if charID == chen3CharID && meta.SkillID == "skchr_chen3_3" && meta.RangeID != nil && *meta.RangeID == "3-12" {
		exactRange = true
	}
	if charID == chen3CharID && meta.SkillID == "skchr_chen3_2" && meta.RangeID != nil && *meta.RangeID == "x-1" {
		exactRange = true
	}
	if charID == sbell2CharID && meta.SkillID == "skchr_sbell2_3" && meta.RangeID != nil && *meta.RangeID == "x-2" {
		exactRange = true
	}
	if charID == ulpiaCharID && meta.SkillID == "skchr_ulpia_1" && meta.RangeID != nil && *meta.RangeID == "3-2" {
		exactRange = true
	}
	if charID == ulpiaCharID && meta.SkillID == "skchr_ulpia_3" && meta.RangeID != nil && *meta.RangeID == "6-1" {
		exactRange = true
	}
	if meta.RangeID != nil && *meta.RangeID != "" && *meta.RangeID != baseRange && !exactRange {
		add("skill.range_override", "unimplemented", "range_id", "技能期间范围改写尚未接入战斗")
		gaps[len(gaps)-1].RawValue = *meta.RangeID
	}
	if strings.Contains(meta.Description, "弱点伤害") {
		add("damage.weakness", "unimplemented", "description", "弱点伤害尚未完整建模")
	}
	semantic := semanticMechanismGaps("skill", meta.SkillID, meta.Name, charID, name, meta.RawDescription, meta.Blackboard, meta.RawBlackboard, meta.RawSource, meta.OverrideTokenKey, "overrideTokenKey", slot, meta.Level)
	if charID == chen3CharID && meta.SkillID == "skchr_chen3_1" {
		filtered := semantic[:0]
		for _, g := range semantic {
			if g.ID == "skill.hit_count_override" {
				continue
			}
			filtered = append(filtered, g)
		}
		semantic = filtered
	}
	if charID == chen3CharID && meta.SkillID == "skchr_chen3_2" {
		filtered := semantic[:0]
		for _, g := range semantic {
			if g.ID == "skill.displacement" || g.ID == "skill.variant" {
				continue
			}
			filtered = append(filtered, g)
		}
		semantic = filtered
	}
	if charID == sbell2CharID && (meta.SkillID == "skchr_sbell2_1" || meta.SkillID == "skchr_sbell2_3") {
		filtered := semantic[:0]
		for _, g := range semantic {
			if g.ID == "skill.displacement" {
				continue
			}
			filtered = append(filtered, g)
		}
		semantic = filtered
	}
	if charID == ulpiaCharID && (meta.SkillID == "skchr_ulpia_1" || meta.SkillID == "skchr_ulpia_3") {
		filtered := semantic[:0]
		for _, g := range semantic {
			if g.ID == "skill.displacement" {
				continue
			}
			filtered = append(filtered, g)
		}
		semantic = filtered
	}
	if dispSemOK || dispSpec.HasEnemyDisp() || dispSpec.HasSelfDisp() {
		filtered := semantic[:0]
		for _, g := range semantic {
			if MechDisplacementClaimsGap(g, dispSpec, dispKeys, dispSemOK) {
				continue
			}
			filtered = append(filtered, g)
		}
		semantic = filtered
	}
	return mechanisms.Merge(gaps, semantic)
}

func talentMechanismGaps(talents []resolvedTalent, charID, name string) []mechanisms.Gap {
	var gaps []mechanisms.Gap
	seenConsumers := map[string]bool{}
	for _, t := range talents {
		bb := t.Blackboard
		claimed := map[string]bool{}
		claim := func(keys ...string) {
			for _, k := range keys {
				claimed[k] = true
			}
		}
		add := func(id, status, key, reason string) {
			gaps = append(gaps, mechanisms.Gap{ID: id, Status: status, Source: "talent", Operator: name, CharID: charID,
				SourceID: fmt.Sprintf("talent:%d:%d", t.GroupIndex, t.CandidateIndex), SourceName: t.Name,
				Key: key, RawValue: bb[key], Reason: reason, RawBlackboard: cloneRawBlackboard(t.RawBlackboard), RawSource: append(json.RawMessage(nil), t.RawSource...), Description: t.RawDescription})
			claim(key)
		}
		firstClaim := func(consumer string, keys ...string) {
			if seenConsumers[consumer] {
				add("talent.additional_"+consumer, "unimplemented", "description", "同类额外来源未被当前首条消费者处理")
				return
			}
			seenConsumers[consumer] = true
			claim(keys...)
		}
		one := []resolvedTalent{t}
		// These finders correspond to existing, separate consumers, not the shared
		// fifteen-key parser. Only this source's recognized mechanism claims keys.
		max, layers, _, _, _ := shieldEffectOf(t)
		if max > 0 || layers > 0 {
			firstClaim("shield", "interval", "max_times", "times", "hp_ratio", "sp")
		}
		if _, ok := tfFindBlessing(one); ok {
			firstClaim("blessing", "c2e_freeze", "freeze")
		}
		if _, ok := tfFindRegen(one); ok {
			firstClaim("regen", "hp_recovery_per_sec", "buff_duration")
			if strings.Contains(t.Description, "护盾") {
				add("talent.regen_shield", "unimplemented", "description", "回血同时授予护盾的行为尚未建模")
			}
		}
		if _, ok := tfFindMedicMonument(one); ok {
			claim("rhodes_bonus")
			add("talent.medic_monument_shield", "unimplemented", "description", "医者丰碑同时授予护盾的行为尚未建模")
		}
		if _, ok, _ := tfFindTeamAura(one); ok {
			firstClaim("team_aura", "atk", "def", "scale_bonus")
		}
		if _, _, ok := tfFindClassAura(one); ok {
			firstClaim("class_aura", "atk", "def")
		}
		if _, ok := tfFindAmmoCovenant(one); ok {
			firstClaim("ammo_covenant", "atk", "def", "mult")
		}
		if _, ok := tfFindAngelBlessing(one); ok {
			firstClaim("angel_blessing", "atk")
		}
		if _, ok := tfFindLimitDispatch(one); ok {
			firstClaim("limit_dispatch", "atk")
		}
		// A pure cost talent is consumed exactly once by the initial squad balance.
		sig := []string{}
		for key := range bb {
			if !strings.HasPrefix(key, "$") {
				sig = append(sig, key)
			}
		}
		if len(sig) == 1 && sig[0] == "cost" {
			if _, ok := toFloat(bb["cost"]); ok {
				claim("cost")
				for key := range bb {
					if strings.HasPrefix(key, "$") {
						claim(key)
					}
				}
			}
		}
		// Baseline panel/redeploy modifiers have dedicated exact consumers.
		claim("atk", "def", "max_hp", "respawn_time", "attack_speed")
		if _, ok := ParseBlockOverrideRules("talent", t.RawDescription, bb); ok {
			claim("block_cnt", "block_radius_scale", "attack@block_radius_scale")
		}
		if charID == chen3CharID && (t.GroupIndex == 1 || t.Name == "寒暑觉知") {
			claim("stack_time", "heal_atk_scale_min", "heal_atk_scale_max")
		}
		if charID == radianCharID && (t.GroupIndex == 0 || t.Name == "卡带里的灵感") {
			claim("cnt")
		}
		if bbValue(bb, "attack_speed_add", 0) != 0 {
			add("talent.conditional_attack_speed", "unimplemented", "attack_speed_add", "高台条件攻速尚未接入战斗")
		}
		if _, ok := findSnow(one); ok {
			firstClaim("snow", "interval", "max_cast_cnt", "talent_magic_scale", "move_speed")
		}
		if strings.Contains(t.Description, "翔虫") {
			add("talent.glider", "unimplemented", "description", "翔虫机动尚未接入战斗")
		}
		if _, ok := bb["sp"]; ok && !claimed["sp"] {
			claim("sp")
		}
		if p, ok := toFloat(bb["prob"]); ok {
			if _, block := tfFindDamageBlock(one); block || bbHas(bb, "duration") || bbHas(bb, "atk_scale") {
				// sampled 是**逐键审计**的第一步：这条载荷的概率是否已被
				// seed 抽样链精确消费。它只决定"prob 这一支算不算闭合"，
				// **不**决定整条天赋放行——剩下的键各自还要过关（博士 b-2）。
				sampled := !block && sampledProcChain(bb)
				if block {
					firstClaim("damage_block", "prob")
				} else if bbHas(bb, "duration") && p != 0 {
					firstClaim("heal_dodge", "prob", "duration")
				} else {
					claim("prob", "duration", "atk_scale")
				}
				if sampled {
					// 抽样链自己消费的键由它认领；`sluggish` 在逻各斯那里是
					// 命中后给目标的停顿秒数，`emit_count` 是命中后的散播数，
					// 都出自同一条链。
					claim(sampledProcChainKeys()...)
				}
				// Bind and debuff talents also carry prob + duration. Only Spot grants dodge on heal.
				dodge := block || (charID == "char_284_spot" && t.Name == "烟雾加装" && bbValue(bb, "duration", 0) > 0)
				if p > 0 && p < 1 && !sampled && !dodge {
					add("talent.probability_event", "unimplemented", "prob", "概率事件当前仅有期望值消费者；精确事件机制待实现")
				}
			}
		}
		if p, ok := toFloat(bb["attack@prob"]); ok && !bbHas(bb, "atk_scale") {
			sampled := sampledExtraHealChain(bb)
			claim("attack@prob")
			if p > 0 && p < 1 && !sampled {
				add("talent.extra_heal_event", "unimplemented", "attack@prob", "额外治疗当前使用期望治疗量；精确事件机制待实现")
			}
		}
		if _, ok := bb["damage_resistance"]; ok {
			// The key alone says nothing about species: Bena's value belongs to
			// her substitute form. Preserve the source without inventing its scope.
			add("talent.damage_resistance", "unimplemented", "damage_resistance", "来源条件减伤尚无完整战斗消费者")
		}
		if strings.Contains(t.Description, "弱点伤害") {
			add("damage.weakness", "unimplemented", "description", "弱点伤害尚未完整建模")
		}
		if strings.Contains(t.Description, "攻击变为物理伤害") {
			add("talent.damage_type_override", "unimplemented", "description", "天赋伤害类型改写未接入战斗")
		}
		semantic := semanticMechanismGaps("talent", fmt.Sprintf("talent:%d:%d", t.GroupIndex, t.CandidateIndex), t.Name, charID, name, t.RawDescription, bb, t.RawBlackboard, t.RawSource, t.TokenKey, "tokenKey", 0, 0)
		// Consumer recognition is source-local, never the generic panel claim.
		// A shield's break SP and an aura's conditional panel are exact consumers.
		_, teamAura, _ := tfFindTeamAura(one)
		_, _, classAura := tfFindClassAura(one)
		_, ammoAura := tfFindAmmoCovenant(one)
		_, angelAura := tfFindAngelBlessing(one)
		_, dispatchAura := tfFindLimitDispatch(one)
		for _, g := range semantic {
			if g.ID == "talent.conditional_panel" && ((teamAura || classAura || ammoAura) && (g.Key == "atk" || g.Key == "def") || (angelAura || dispatchAura) && g.Key == "atk") {
				continue
			}
			if g.ID == "talent.event_sp" && (max > 0 || layers > 0) {
				continue
			}
			gaps = mechanisms.Merge(gaps, []mechanisms.Gap{g})
		}
		for _, k := range mechanisms.Keys(bb) {
			if !claimed[k] {
				add("talent.blackboard."+k, "unidentified", k, "当前天赋载荷尚无已认领的战斗机制")
			}
		}
	}
	return gaps
}

// sampledProcChain 报告这条天赋的「概率强化当次攻击」是否由 **seed 抽样链**
// 精确消费（不是期望值）。
//
// 判据只看**载荷本身**：键与值。不看 charID、也不看干员名单——名单表下次就要
// 加人，而且会绕过"逐键审计"（博士 (b-1)）。
//
//   - 必须有 `prob` ∈ (0,1] 与正的 `atk_scale`：这是那两个离散结果集
//     （原值 / ×M）与它们的概率，缺一就谈不上"精确事件"；
//   - 不能带 `duration`：那是"治疗授闪避"那一支（`prob`+`duration`），
//     由另一个消费者接走，见 `talentEffectsFrom` 的 case 顺序；
//   - `damage_block`（按天赋名识别）另外排除，由调用方判——那一支是抵挡，
//     它的 `prob` 有自己的消费者。
//
// ⚠ **与运行期同源**：`buildOperatorOut` 用同一个函数决定是否送
// `talent_proc_*`，`sim.go` 只在拿到这对数时才逐击抽签。两边分叉的那天，
// 闸门放行的东西会跟真正跑的不是一回事。
func sampledProcChain(bb map[string]any) bool {
	if bbHas(bb, "duration") {
		return false
	}
	p, ok := toFloat(bb["prob"])
	if !ok || p <= 0 || p > 1 {
		return false
	}
	s, ok := toFloat(bb["atk_scale"])
	if !ok || s <= 0 {
		return false
	}
	return true
}

// sampledProcChainKeys 是"概率强化当次攻击"这条链**自己消费**的键。
//
// `sluggish` / `emit_count` 是命中后才生效的附带量，消费者是同一处，
// 所以一并认领。**除此以外一个都不许认领**：认了就等于放过一个没有精确
// 消费者的键（例如 `element_atk_scale`、`stun`、`force`、`defdown_duration`）。
func sampledProcChainKeys() []string {
	return []string{"prob", "atk_scale", "sluggish", "emit_count"}
}

// sampledExtraHealChain 报告这条天赋的「附加治疗」是否由 **seed 抽样链**精确
// 消费。荷载是 `attack@prob`（治疗时 N% 几率额外再治一名），
// 结果集是两名 / 一名——同样只看键与值。
func sampledExtraHealChain(bb map[string]any) bool {
	if bbHas(bb, "atk_scale") {
		return false
	}
	p, ok := toFloat(bb["attack@prob"])
	if !ok || p <= 0 || p > 1 {
		return false
	}
	return true
}

// specMechanismGaps 是**规格级**闸门：非空即整场拒跑（`sim.go` 的 `runSimContext`）。
//
// Raw/prebuilt specs are guarded too: callers cannot bypass the no-approximation
// policy by omitting the producer's placeholder list.
// Production enemies carry the raw database rows. Report missing keys before
// starting combat, including missing routes on a serialized stage.
func bossMechanismGaps(sp *SpawnSpec) []mechanisms.Gap {
	if len(sp.RawSources) == 0 {
		return nil
	}
	var talents, skills, branches []string
	switch sp.EnemyID {
	case "enemy_1554_lrtsia":
		talents = []string{"Doom.lrccon_count", "Doom.value", "HpCounter.hp_ratio", "HpCounterP2.hp_ratio"}
		skills = []string{"DuplicateLrcconP2", "DuplicateLrcconP3"}
	case "enemy_1553_lrdead_2":
		talents = []string{"CtrlGuns.reborn_interval", "CtrlGuns.second_interval"}
		branches = []string{"enemy_1553_lrdead"}
	case "enemy_1572_folchr":
		talents = []string{"M1Passive.interval", "M1Passive.m1_revive_duration"}
		skills = []string{"SummonFearpj"}
	case "enemy_1593_musnake":
		talents = []string{"StepKill.hp_ratio"}
		skills = []string{"Injured"}
	case "enemy_1595_agbmes":
		talents = []string{"Reborn.duration", "Reborn.hp_ratio", "T0M1Land.fly_duration", "T0M2DropAgpack.each_attack_cnt", "AgpackCarry.init_agpack_num"}
		skills = []string{"T0Fly", "T1Fly", "T0Swallow", "T1Swallow", "T1Bombard"}
		branches = []string{"agbmes_branch", "enemy_1597_agbbms"}
	case act56EnemyDctwch:
		talents = []string{"Reborn.duration", "Reborn.reborn_disappear_duration", "Reborn.disappear_duration"}
		skills = []string{"Doom"}
	default:
		return nil
	}
	nums, strs := parseAct56TalentBBFromRaw(sp.RawSources)
	parsed := parseAct56SkillsFromRaw(sp.RawSources)
	var gaps []mechanisms.Gap
	missing := func(key string) {
		gaps = append(gaps, mechanisms.Gap{ID: "boss." + sp.EnemyID + "." + key, Status: "unimplemented", Source: "enemyDbRefs/branches", Key: key, Reason: sp.EnemyID + " missing " + key})
	}
	for _, key := range talents {
		if _, ok := nums[key]; !ok {
			missing(key)
		}
	}
	for _, key := range skills {
		if _, ok := parsed[key]; !ok {
			missing(key)
		}
	}
	switch sp.EnemyID {
	case "enemy_1572_folchr":
		branches = []string{strs["M1Passive.branch_id"], parsed["SummonFearpj"].Strs["branch_id"]}
	case act56EnemyDctwch:
		branches = []string{strs["Reborn.branch_id"]}
		if _, ok := parsed["Doom"].Nums["value"]; !ok {
			missing("Doom.value")
		}
	case "enemy_1593_musnake":
		if _, ok := parsed["Injured"].Nums["hp_ratio"]; !ok {
			missing("Injured.hp_ratio")
		}
	}
	for _, key := range branches {
		if key == "" {
			missing("branch_id")
		} else if len(sp.BossBranches[key]) == 0 {
			missing(key)
		}
	}
	return gaps
}

func specMechanismGaps(spec *Spec) []mechanisms.Gap {
	gaps := mechanisms.Merge(spec.Placeholders, countTimingGaps(spec))
	for i := range spec.Spawns {
		sp := &spec.Spawns[i]
		gaps = append(gaps, bossMechanismGaps(sp)...)
		for _, child := range sp.BossBranches["boss"] {
			gaps = append(gaps, bossMechanismGaps(&child)...)
		}
	}
	if spec.Stage == "H11-4" {
		var cfg mainVictoriaConfig
		if err := json.Unmarshal(spec.MechConfig[mainVictoriaID], &cfg); err != nil || cfg.H11.missing() != "" {
			gaps = append(gaps, mechanisms.Gap{ID: "victoria.h11_4.config", Status: "unimplemented", Source: "enemyDbRefs/predefines", Key: "h11_4", Reason: "H11-4 missing " + cfg.H11.missing()})
		}
	}
	for _, reason := range spec.Unsupported {
		gaps = mechanisms.Merge(gaps, []mechanisms.Gap{{ID: "spec.unsupported." + reason, Status: "unimplemented", Source: "spec", Key: "unsupported", RawValue: reason, Reason: reason}})
	}
	for i, op := range spec.Operators {
		opPlaceholders := op.Placeholders
		if len(op.CustomSources) > 0 && len(opPlaceholders) > 0 {
			var caps SummonFormGapCapabilities
			if sc, ok, err := getOperatorSpecCustomSource[MechSummonConfig](op, mechSummonCustomSourceKey); err == nil && ok && sc != nil && sc.ConsumerReady() {
				caps.Summon = sc
			}
			if fc, ok, err := getOperatorSpecCustomSource[MechFormConfig](op, mechFormCustomSourceKey); err == nil && ok && fc != nil && fc.ConsumerReady() {
				caps.Form = fc
			}
			if caps.Summon != nil || caps.Form != nil {
				opPlaceholders = FilterSummonFormConsumedGaps(opPlaceholders, caps)
			}
		}
		gaps = mechanisms.Merge(gaps, opPlaceholders, hpTimingGaps(op), exactModuleTalentGaps(op, i))
		// 逻各斯（char_4133_logos）：全机制已闭环接入主战斗循环
		// （天赋一精确抽样与模组X 凋亡爆发追加元素伤害、天赋二「剜魂具辞」、
		// 模组X 凋亡损伤、模组Y 精英/领袖回技力、技能一/二/三含敌方弹道减速与清空），
		// 仅由 logosRemainingGapsFromSpec 审计配置解码错误与未知黑板键。
		if sgc, ok := operatorHandlerFor(op.CharID).(SpecGapCollector); ok {
			gaps = mechanisms.Merge(gaps, sgc.RemainingGapsForSpec(spec, op, i))
		} else if gc, ok := operatorHandlerFor(op.CharID).(GapCollector); ok {
			gaps = mechanisms.Merge(gaps, gc.RemainingGaps(op, i))
		}
		add := func(key string, value float64, reason string) {
			gaps = mechanisms.Merge(gaps, []mechanisms.Gap{{ID: "runtime." + key, Status: "unimplemented", Source: "operator_spec", Operator: op.Name, CharID: op.CharID, Key: key, RawValue: value, Reason: reason, Instance: i}})
		}
		if r := op.FriendlyHealRestriction; r != nil {
			if !validFriendlyHealRestriction(op.CharID, r) {
				add("friendly_heal_restriction", 0, "禁止友方治疗缺少精确特性来源")
			} else if op.CharID == "char_4010_etlchi" && op.EntelechiaSource != nil && op.EntelechiaSource.ConsumerImplemented {
				// 隐德来希收割者特性、群攻与逐伤自愈已在主战斗循环真行使
			} else {
				present := false
				for _, g := range op.Placeholders {
					if g.ID == "trait.blackboard.value" && g.CharID == op.CharID && g.SourceID == "trait:0" && g.Key == "value" {
						present = true
						break
					}
				}
				if !present {
					gaps = mechanisms.Merge(gaps, []mechanisms.Gap{friendlyHealRestrictionGap(op, i)})
				}
				for _, pending := range entelechiaRemainingTraitGaps(op.CharID, op.Name, r.Trait, i) {
					found := false
					for _, g := range op.Placeholders {
						if g.ID == pending.ID && g.CharID == pending.CharID && g.SourceID == pending.SourceID && g.Key == pending.Key {
							found = true
							break
						}
					}
					if !found {
						gaps = mechanisms.Merge(gaps, []mechanisms.Gap{pending})
					}
				}
			}
		}
		if r := op.SkillRangedExemption; r != nil {
			if !validSkillRangedExemption(op.CharID, r) {
				add("skill_ranged_exemption", 0, "技能远程倍率豁免缺少精确模组来源")
			} else if op.CharID == "char_4182_oblvns" && op.SakikoSource != nil && op.SakikoSource.ConsumerImplemented {
				// 祥子模组特性、音符发射、正弦运动与穿透伤害已在主战斗循环真行使
			} else {
				// A valid exemption source still contains unimplemented notes and
				// penetration. Raw callers must not erase that source's gaps.
				var part struct {
					Talent struct {
						Candidates []json.RawMessage `json:"candidates"`
					} `json:"addOrOverrideTalentDataBundle"`
				}
				_ = json.Unmarshal(r.Part, &part)
				var c struct {
					Description string            `json:"upgradeDescription"`
					Blackboard  []json.RawMessage `json:"blackboard"`
					Name        string            `json:"name"`
				}
				_ = json.Unmarshal(part.Talent.Candidates[0], &c)
				// Only this operator's own same-source gap can suppress synthesis;
				// another deployment's matching gap must never hide a missing one.
				present := false
				for _, g := range op.Placeholders {
					if g.ID == "module.talent_override" && g.CharID == op.CharID && g.SourceID == r.ModuleID && g.Level == r.ModuleLevel && g.Slot == 1 && g.Key == "parts[1].addOrOverrideTalentDataBundle.candidates[0]" {
						present = true
						break
					}
				}
				if !present {
					gaps = mechanisms.Merge(gaps, []mechanisms.Gap{{ID: "module.talent_override", Status: "unimplemented", Source: "module", CharID: op.CharID, Operator: op.Name, SourceID: r.ModuleID, SourceName: c.Name, Key: "parts[1].addOrOverrideTalentDataBundle.candidates[0]", Slot: 1, Level: r.ModuleLevel, Instance: i, Description: c.Description, RawBlackboard: cloneRawBlackboard(c.Blackboard), RawSource: append(json.RawMessage(nil), r.Part...), RawSlot: append(json.RawMessage(nil), part.Talent.Candidates[0]...), Reason: "仅技能远程倍率豁免已消费；该模组来源的持续攻击、音符与穿透仍未完成"}})
				}
			}
		}
		if op.AttackSpeedWhenFree != 0 {
			if math.IsNaN(op.AttackSpeedWhenFree) || math.IsInf(op.AttackSpeedWhenFree, 0) || op.AttackSpeedWhenFree < 0 || !validAttackTiming(op.AttackTiming) {
				add("conditional_attack_speed", op.AttackSpeedWhenFree, "条件攻速缺少有效原始计算上下文")
			}
			if op.Active != nil && !validAttackTiming(op.Active.AttackTiming) {
				add("active.conditional_attack_speed", op.AttackSpeedWhenFree, "技能条件攻速缺少有效原始计算上下文")
			}
		}
		if (op.TalentProcFactor != 0 && op.TalentProcFactor != 1) || len(op.TalentProcProbabilities) > 0 || len(op.TalentProcScales) > 0 {
			exact := len(op.TalentProcProbabilities) > 0 && len(op.TalentProcProbabilities) == len(op.TalentProcScales)
			expected := 1.0
			for j, p := range op.TalentProcProbabilities {
				if j < len(op.TalentProcScales) {
					expected *= 1 + p*(op.TalentProcScales[j]-1)
				}
			}
			if math.Abs(expected-op.TalentProcFactor) > 1e-9 || (expected == 0 && len(op.TalentProcProbabilities) > 0) {
				exact = false
			}
			if !exact {
				add("talent_proc_factor", op.TalentProcFactor, "仅有概率攻击期望倍率，缺少原始精确事件来源")
			}
		}
		if op.Active != nil {
			for _, f := range []struct {
				key   string
				value float64
			}{{"active.dodge_phys", op.Active.DodgePhys}, {"active.dodge_arts", op.Active.DodgeArts}} {
				if f.value > 0 && f.value < 1 {
					add(f.key, f.value, "技能闪避尚无精确概率事件消费者")
				}
			}
		}
		if op.TalentDodgeOnHeal > 0 && op.TalentDodgeSeconds <= 0 {
			add("talent_dodge_seconds", op.TalentDodgeSeconds, "治疗闪避缺少有效持续时间")
		}
	}
	return gaps
}

func operatorMechanismGaps(r DeployRow, st *OperatorStats, talents []resolvedTalent) ([]mechanisms.Gap, error) {
	return operatorMechanismGapsWithInputs(r, st, talents, nil)
}
func operatorMechanismGapsWithInputs(r DeployRow, st *OperatorStats, talents []resolvedTalent, inputs *buildInputs) ([]mechanisms.Gap, error) {
	gaps, err := traitMechanismGaps(r.Entry.CharID, st.Name, r.Entry.Elite, r.Entry.Level, r.Entry.Potential)
	if err != nil {
		return nil, err
	}
	gaps = mechanisms.Merge(gaps, talentMechanismGaps(talents, r.Entry.CharID, st.Name))
	exactFree, moduleGaps, err := conditionalModuleSpeed(st)
	if err != nil {
		return nil, err
	}
	gaps = mechanisms.Merge(gaps, moduleGaps)
	characterModuleGaps, err := countCharacterModuleGaps(st)
	if err != nil {
		return nil, err
	}
	gaps = mechanisms.Merge(gaps, characterModuleGaps)
	wangModuleGaps, err := wangModuleMechanismGaps(st)
	if err != nil {
		return nil, err
	}
	gaps = mechanisms.Merge(gaps, wangModuleGaps)
	if st.AttackSpeedBonus.WhenFree != exactFree {
		gaps = append(gaps, mechanisms.Gap{ID: "module.attack_speed_when_free", Status: "unimplemented", Source: "module", Operator: st.Name, CharID: r.Entry.CharID, SourceID: st.Module, Key: "aspd_when_free", RawValue: st.AttackSpeedBonus.WhenFree, Reason: "未阻挡条件攻速尚未接入战斗"})
	}
	id, slot, err := selectedSkillID(r.Entry.CharID, r.Skill)
	if err != nil {
		return nil, err
	}
	level, err := deployRowSkillLevel(r)
	if err != nil {
		return nil, err
	}
	if id != "" {
		meta, err := inputs.skillMeta(id, level)
		if err != nil {
			return nil, err
		}
		baseRange, err := operatorRangeCode(r.Entry.CharID, r.Entry.Elite)
		if err != nil {
			return nil, err
		}
		// A shared skill level is not its character slot: token overrides live
		// on character_table.skills[]. Never mutate the shared cached metadata.
		selected, err := selectedSkillSource(meta, r.Entry.CharID, slot)
		if err != nil {
			return nil, err
		}
		skillGaps := skillMechanismGaps(selected, r.Entry.CharID, st.Name, slot, baseRange)
		for i := range skillGaps {
			skillGaps[i].RawSlot = append(json.RawMessage(nil), selected.RawSlot...)
		}
		gaps = mechanisms.Merge(gaps, skillGaps)
	}
	return filterConsumedOperatorGaps(r.Entry.CharID, st.Module, slot, gaps), nil
}

func filterConsumedOperatorGaps(charID, module string, slot int, gaps []mechanisms.Gap) []mechanisms.Gap {
	if len(gaps) == 0 {
		return gaps
	}
	if f, ok := operatorHandlerFor(charID).(ConsumedGapFilter); ok {
		return f.FilterConsumedGaps(module, slot, gaps)
	}
	return gaps
}

func mcnistConsumedGap(g mechanisms.Gap) bool {
	if g.CharID != mcnistCharID {
		return false
	}
	switch g.ID {
	case "talent.summon_entity":
		return true
	case "talent.blackboard.hp_ratio":
		return true
	case "skill.hit_count_override":
		return g.SourceID == "skchr_mcnist_1"
	}
	switch g.SourceID {
	case "skchr_mcnist_1":
		switch g.ID {
		case "skill.blackboard.attack@atk_scale",
			"skill.blackboard.attack@times",
			"skill.blackboard.attack@interval",
			"skill.blackboard.attack@trigger_time",
			"skill.blackboard.attack@projectile_delay_time",
			"skill.blackboard.attack@projectile_range":
			return true
		}
	case "skchr_mcnist_2":
		switch g.ID {
		case "skill.blackboard.hp_ratio",
			"skill.blackboard.trigger_time",
			"skill.blackboard.range_radius",
			"skill.blackboard.not_combat":
			return true
		}
	case "skchr_mcnist_3":
		switch g.ID {
		case "skill.blackboard.attack@atk_scale",
			"skill.blackboard.projectile_range",
			"skill.blackboard.attack@projectile_range",
			"skill.blackboard.$attack@projectile_range":
			return true
		}
	}
	return false
}

func wisdelConsumedGap(g mechanisms.Gap) bool {
	if g.CharID != wisdelCharID {
		return false
	}
	switch g.ID {
	case "trait.blackboard.attack@append_atk_scale",
		"trait.blackboard.attack@enable_third_attack",
		"talent.blackboard.attack@main_atk_scale",
		"talent.blackboard.attack@bomb_atk_scale",
		"talent.blackboard.attack@stun",
		"talent.blackboard.attack@range_radius",
		"talent.summon_entity",
		"talent.camouflage":
		return true
	}
	switch g.SourceID {
	case "skchr_wisdel_1":
		switch g.ID {
		case "skill.blackboard.append_atk_scale",
			"skill.blackboard.stun_duration":
			return true
		}
	case "skchr_wisdel_2":
		if g.ID == "skill.blackboard.attack@atk_scale_ol" {
			return true
		}
	case "skchr_wisdel_3":
		switch g.ID {
		case "skill.summon_entity",
			"skill.attack@prob",
			"skill.sp",
			"skill.blackboard.attack@atk_scale_3",
			"skill.blackboard.attack@trigger_time",
			"skill.blackboard.max_cnt":
			return true
		}
	}
	return false
}

func operatorSkillCanActivate(spec *Spec, op OperatorSpec, instance int) bool {
	if op.Skill != nil && (op.Skill.AutoTrigger || op.Skill.Passive) {
		return true
	}
	if spec != nil && len(spec.Deploys) > 0 {
		for idx, d := range spec.Deploys {
			if (d.Index == instance || (d.Index == 0 && idx == instance)) && d.CharID == op.CharID && d.AutoSkill {
				return true
			}
		}
		for _, u := range spec.SkillUses {
			if u.Cell == op.Cell {
				return true
			}
		}
		return false
	}
	return op.Skill != nil || (spec != nil && len(spec.SkillUses) > 0)
}
