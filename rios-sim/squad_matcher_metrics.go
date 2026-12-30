package main

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"

	"rios-sim/core"
)

// bossDamageEstimate summarizes an operator's static effective damage against
// the stage's boss (or heaviest elite) defense/resistance profile.
type bossDamageEstimate struct {
	EffectiveDPH float64
	CycleDmg     float64
	EffDPS       float64
	PenRatio     float64
}

// groundDurabilityEstimate summarizes a ground blocker's self-contained
// survivability (HP, DEF, RES, damage reduction/dodge, self-heal, and shields)
// against the stage's incoming physical/arts threat without external medics.
type groundDurabilityEstimate struct {
	EffHP         float64
	EffDEF        float64
	EffRES        float64
	SelfHPS       float64
	ShieldEHP     float64
	IncomingDPS   float64
	SurviveSec    float64
	HardnessScore float64
}

type opBaseStats struct {
	ASPD       float64
	production bool
	MaxHP      float64
	ATK        float64
	DEF        float64
	RES        float64
	BAT        float64
}

func matcherPanel(panel *OperatorStats) opBaseStats {
	get := func(key string, fallback float64) float64 {
		v, _ := totalOrDef(panel.Total, key, fallback)
		return v
	}
	return opBaseStats{production: true, MaxHP: get("maxHp", 0), ATK: get("atk", 0), DEF: get("def", 0), RES: get("magicResistance", 0),
		BAT: get("baseAttackTime", 1), ASPD: get("attackSpeed", 100) + panel.AttackSpeedBonus.Flat}
}

func (c scoredRosterOp) baseStats() opBaseStats {
	if c.panel != nil {
		return matcherPanel(c.panel)
	}
	return interpolateOpBaseStats(c.entry, c.meta)
}

func interpolateOpBaseStats(entry core.RosterEntry, meta matcherCharMeta) opBaseStats {
	if entry.CharID != "" {
		panel, err := OperatorStatsFor(rosterCalcConfig(entry), "round")
		if err != nil {
			return opBaseStats{}
		}
		return matcherPanel(panel)
	}
	// Table-only fixtures without a character ID have no production source.
	st := opBaseStats{ASPD: 100, BAT: 1}
	if len(meta.Phases) == 0 {
		return st
	}
	phaseIdx := entry.Elite
	if phaseIdx < 0 {
		phaseIdx = 0
	}
	if phaseIdx >= len(meta.Phases) {
		phaseIdx = len(meta.Phases) - 1
	}
	kfs := meta.Phases[phaseIdx].AttributesKeyFrames
	if len(kfs) == 0 {
		return st
	}
	lo := kfs[0]
	hi := kfs[len(kfs)-1]
	frac := 1.0
	if entry.Level > 0 && hi.Level > lo.Level {
		frac = float64(entry.Level-lo.Level) / float64(hi.Level-lo.Level)
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
	}
	lerp := func(a, b float64) float64 { return a + (b-a)*frac }
	st.MaxHP = lerp(lo.Data.MaxHP, hi.Data.MaxHP)
	st.ATK = lerp(lo.Data.ATK, hi.Data.ATK)
	st.DEF = lerp(lo.Data.Def, hi.Data.Def)
	st.RES = lerp(lo.Data.MagicResistance, hi.Data.MagicResistance)
	st.BAT = lerp(lo.Data.BaseAttackTime, hi.Data.BaseAttackTime)
	if st.BAT <= 0.1 {
		st.BAT = 1.0
	}

	// Add trust bonus (0..100 display scale, where 100 = 200% in-game trust).
	trustRatio := 0.0
	if entry.Trust != nil {
		trustRatio = *entry.Trust / 100.0
		if trustRatio < 0 {
			trustRatio = 0
		} else if trustRatio > 1 {
			trustRatio = 1
		}
	}
	if len(meta.FavorKeyFrames) >= 2 {
		fHi := meta.FavorKeyFrames[len(meta.FavorKeyFrames)-1].Data
		st.MaxHP += fHi.MaxHP * trustRatio
		st.ATK += fHi.ATK * trustRatio
		st.DEF += fHi.Def * trustRatio
		st.RES += fHi.MagicResistance * trustRatio
	}
	if st.MaxHP <= 0 {
		st.MaxHP = 1800
	}
	if st.ATK <= 0 {
		st.ATK = 500
	}
	return st
}

func matcherTalents(entry core.RosterEntry, meta matcherCharMeta) []resolvedTalent {
	groups := make([]json.RawMessage, len(meta.Talents))
	for i, group := range meta.Talents {
		groups[i] = mustJSON(group)
	}
	return resolveTalents(groups, entry.Elite, max(1, entry.Level), entry.Potential)
}

func collectTalentBlackboard(entry core.RosterEntry, meta matcherCharMeta) (map[string]float64, string) {
	bb := map[string]float64{}
	var desc strings.Builder
	for _, tal := range matcherTalents(entry, meta) {
		desc.WriteString(" ")
		desc.WriteString(descriptionMarkup.ReplaceAllString(tal.Description, ""))
		for key, raw := range tal.Blackboard {
			k := strings.ToLower(strings.TrimSpace(key))
			if value, ok := toFloat(raw); ok && math.Abs(value) > math.Abs(bb[k]) {
				bb[k] = value
			}
		}
	}
	return bb, desc.String()
}

func bbMap(items []struct {
	Key   string  `json:"key"`
	Value float64 `json:"value"`
}) map[string]float64 {
	m := make(map[string]float64, len(items))
	for _, kv := range items {
		m[strings.ToLower(strings.TrimSpace(kv.Key))] = kv.Value
	}
	return m
}

func normPct(v float64) float64 {
	if v > 1.0 && v <= 100.0 {
		return v / 100.0
	}
	return v
}

func rosterSlotMastery(mastery map[string]int, slot1 int, skID string) int {
	if len(mastery) == 0 {
		return 0
	}
	if skID != "" {
		if m, ok := mastery[skID]; ok && m > 0 {
			return m
		}
	}
	for _, key := range []string{
		string(rune('0' + slot1)),
		"s" + string(rune('0'+slot1)),
		"S" + string(rune('0'+slot1)),
	} {
		if m, ok := mastery[key]; ok && m > 0 {
			return m
		}
	}
	return 0
}

var (
	burstPlaceholder = regexp.MustCompile(`\{([^{}:]+)(?::([^{}]+))?\}`)
	burstAdd         = regexp.MustCompile(`攻击力\s*\+\s*(\d+(?:\.\d+)?)%`)
	burstScale       = regexp.MustCompile(`(?:攻击力提升至|相当于攻击力的?)\s*(\d+(?:\.\d+)?)%`)
	burstAmmo        = regexp.MustCompile(`(\d+)\s*发弹药`)
)

// Resolve only values referenced by the text. Namespaced keys can describe
// unrelated effects, so matching arbitrary blackboard suffixes is unsafe.
func burstModifiers(bb map[string]float64, desc string) (add, scale, ammo float64) {
	desc = burstPlaceholder.ReplaceAllStringFunc(desc, func(token string) string {
		m := burstPlaceholder.FindStringSubmatch(token)
		v, ok := bb[strings.ToLower(m[1])]
		if !ok {
			return token
		}
		if strings.Contains(m[2], "%") {
			return strconv.FormatFloat(v*100, 'f', -1, 64) + "%"
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	})
	number := func(re *regexp.Regexp) float64 {
		m := re.FindStringSubmatch(desc)
		if m == nil {
			return 0
		}
		v, _ := strconv.ParseFloat(m[1], 64)
		return v
	}
	for _, key := range []string{"atk", "atk_up", "attack_power"} {
		if v := bb[key]; v > 0 && v <= 5 {
			add = v
			break
		}
	}
	if v := number(burstAdd) / 100; add == 0 && v > 0 && v <= 5 {
		add = v
	}
	for _, key := range []string{"atk_scale", "attack_scale", "atk_scale_main", "damage_scale", "attack_scale_1", "blast_scale", "atk_to_damage"} {
		if v := bb[key]; v >= 0.8 && v <= 8 {
			scale = v
			break
		}
	}
	if scale == 0 {
		scale = 1
		if v := number(burstScale) / 100; v >= 0.8 && v <= 8 {
			scale = v
		}
	}
	ammo = bb["ammo"]
	if ammo <= 0 {
		ammo = number(burstAmmo)
	}
	return
}

// estimateOpBossDamage computes an operator's best unlocked skill's effective
// single-cycle damage and penetration ratio against the stage's boss (or heavy
// elite) defense and magic resistance.
func estimateOpBossDamage(
	c scoredRosterOp,
	prof StageProfile,
	skillTable map[string]json.RawMessage,
) bossDamageEstimate {
	if !c.tags["dps"] && !c.tags["true_dmg"] && !c.tags["elemental"] && !c.tags["arts_dps"] && !c.tags["phys_dps"] {
		return bossDamageEstimate{}
	}
	if len(prof.BossProfiles) > 0 {
		var best bossDamageEstimate
		for _, b := range prof.BossProfiles {
			target := StageProfile{BossCount: 1, BossMaxDEF: b.DEF, BossMaxRES: b.RES, BossMaxEpRes: b.EpRes, BossHasOnHitCounter: b.HasOnHitCounter}
			if dmg := estimateOpBossDamage(c, target, skillTable); dmg.CycleDmg > best.CycleDmg {
				best = dmg
			}
		}
		return best
	}
	targetDEF := prof.BossMaxDEF
	targetRES := prof.BossMaxRES
	targetEpRes := prof.BossMaxEpRes
	if prof.BossCount <= 0 {
		targetDEF = prof.HeavyEnemyMaxDEF
		targetRES = prof.HeavyEnemyMaxRES
	}

	base := c.baseStats()
	talBB, talDesc := collectTalentBlackboard(c.entry, c.meta)

	// Talent-level flat/percent penetration & fragility baselines.
	talDefIgnoreFlat := math.Max(0, talBB["def_penetrate_fixed"])
	talDefIgnorePct := math.Max(0, normPct(talBB["def_penetrate"]))
	talResIgnoreFlat := math.Max(0, talBB["magic_resist_penetrate_fixed"])
	talResIgnorePct := math.Max(0, normPct(talBB["magic_resist_penetrate"]))
	if strings.Contains(talDesc, "无视") && strings.Contains(talDesc, "法术抗性") {
		if v := talBB["magic_resistance"]; v < 0 {
			talResIgnoreFlat = math.Max(talResIgnoreFlat, -v)
		}
	}
	if strings.Contains(talDesc, "无视") && strings.Contains(talDesc, "防御") {
		if v := talBB["def"]; v < 0 {
			talDefIgnoreFlat = math.Max(talDefIgnoreFlat, -v)
		}
	}
	talAtkMult := 1.0
	if v := talBB["atk"]; !base.production && v > 0 && v <= 1.5 {
		talAtkMult += v
	}

	// Main-target talent multipliers apply to the hit, independently of additive ATK buffs.
	mainScale := 1.0
	for key, v := range talBB {
		if (key == "main_atk_scale" || strings.HasSuffix(key, "@main_atk_scale")) && v > 1 && v <= 8 {
			mainScale = max(mainScale, v)
		}
	}

	evalWindow := func(effATK, bat, aspd, hits, dur, ammo, defIgnFlat, defIgnPct, resIgnFlat, resIgnPct, vulnMult float64, isTrue, isArts, isElem bool) bossDamageEstimate {
		if effATK <= 0 {
			return bossDamageEstimate{}
		}
		if bat < 0.25 {
			bat = 0.25
		}
		if aspd < 20 {
			aspd = 20
		}
		if hits < 1 {
			hits = 1
		}
		if hits > 6 {
			hits = 6
		}
		if dur <= 0 {
			dur = 20.0
		}
		if vulnMult < 1.0 {
			vulnMult = 1.0
		} else if vulnMult > 1.75 {
			vulnMult = 1.75
		}

		effATK *= mainScale
		var effDPH float64
		switch {
		case isTrue:
			effDPH = effATK * vulnMult
		case isArts:
			effRES := math.Max(0, targetRES*(1.0-math.Min(0.95, resIgnPct))-resIgnFlat)
			effDPH = effATK * math.Max(0.05, 1.0-effRES/100.0) * vulnMult
		default:
			effDEF := math.Max(0, targetDEF*(1.0-math.Min(0.95, defIgnPct))-defIgnFlat)
			effDPH = math.Max(0.05*effATK, effATK-effDEF) * vulnMult
		}

		interval := bat * (100.0 / aspd)
		if interval < 0.15 {
			interval = 0.15
		}
		attacks := dur / interval
		if ammo > 0 {
			attacks = ammo
			dur = ammo * interval
		}
		totalHits := hits * attacks
		if prof.BossHasOnHitCounter {
			totalHits = min(totalHits, 40)
		}
		cycleDmg := effDPH * totalHits

		penRatio := math.Min(1.0, effDPH/math.Max(1.0, effATK))
		if isElem {
			// Elemental damage bursts bypass DEF/RES and scale with (1 - epDamageRes).
			epFactor := math.Max(0.1, 1.0-targetEpRes/100.0)
			elemBurst := 12000.0 * epFactor * math.Min(1.6, math.Max(0.7, base.ATK/700.0))
			cycleDmg += elemBurst
			penRatio = math.Max(penRatio, 0.60*epFactor)
		}
		return bossDamageEstimate{
			EffectiveDPH: effDPH,
			CycleDmg:     cycleDmg,
			EffDPS:       cycleDmg / dur,
			PenRatio:     penRatio,
		}
	}

	// Baseline (auto-attack / talent only over 20s).
	best := evalWindow(
		base.ATK*talAtkMult, base.BAT, base.ASPD, 1, 20.0, 0,
		talDefIgnoreFlat, talDefIgnorePct, talResIgnoreFlat, talResIgnorePct, 1.0,
		false, c.tags["arts_dps"], c.tags["elemental"],
	)

	maxSlot := len(c.meta.Skills)
	if c.entry.Elite == 0 && maxSlot > 1 {
		maxSlot = 1
	} else if c.entry.Elite == 1 && maxSlot > 2 {
		maxSlot = 2
	}
	for slot := 0; slot < maxSlot; slot++ {
		skID := c.meta.Skills[slot].SkillID
		if skID == "" || skillTable == nil {
			continue
		}
		rawSk, ok := skillTable[skID]
		if !ok || len(rawSk) == 0 {
			continue
		}
		var brief skillTableBrief
		if json.Unmarshal(rawSk, &brief) != nil || len(brief.Levels) == 0 {
			continue
		}
		lvIdx := 6
		if m := rosterSlotMastery(c.entry.Mastery, slot+1, skID); m > 0 {
			lvIdx = 6 + m
		}
		if lvIdx >= len(brief.Levels) {
			lvIdx = len(brief.Levels) - 1
		}
		lv := brief.Levels[lvIdx]
		desc := descriptionMarkup.ReplaceAllString(lv.Description, "")
		bb := bbMap(lv.Blackboard)

		add, scale, ammo := burstModifiers(bb, desc)
		atkMult := (talAtkMult + add) * scale

		aspd := base.ASPD
		if v := bb["attack_speed"]; v != 0 && v > -80 && v <= 300 {
			aspd += v
		}
		bat := base.BAT
		if v := bb["base_attack_time"]; v != 0 && math.Abs(v) < 3.0 {
			if v < 0 {
				bat = math.Max(0.25, base.BAT+v)
			} else if v < base.BAT {
				bat = math.Max(0.25, v)
			} else {
				bat = base.BAT + v
			}
		}
		hits := 1.0
		if v := bb["times"]; v >= 2 && v <= 6 {
			hits = v
		} else if v := bb["hit_count"]; v >= 2 && v <= 6 {
			hits = v
		} else if strings.Contains(desc, "二连击") || strings.Contains(desc, "两次伤害") {
			hits = 2.0
		} else if strings.Contains(desc, "三连击") || strings.Contains(desc, "三次伤害") {
			hits = 3.0
		}

		dur := lv.Duration
		if dur <= 0 && ammo <= 0 {
			// Passive / infinite duration or instant power-strike skill.
			dur = 25.0
			if lv.SpData.SpCost > 0 && lv.Duration == 0 && !strings.Contains(desc, "持续时间无限") {
				// Instant strike: blend burst with normal attacks over 20s.
				procInterval := math.Max(2.0, float64(lv.SpData.SpCost)*base.BAT)
				procs := 20.0 / procInterval
				atkMult = talAtkMult + (atkMult-talAtkMult)*math.Min(1.0, procs/10.0)
				dur = 20.0
			}
		} else if dur > 45.0 {
			dur = 45.0
		}

		defIgnFlat := math.Max(talDefIgnoreFlat, bb["def_penetrate_fixed"])
		defIgnPct := math.Max(talDefIgnorePct, normPct(bb["def_penetrate"]))
		resIgnFlat := math.Max(talResIgnoreFlat, bb["magic_resist_penetrate_fixed"])
		resIgnPct := math.Max(talResIgnorePct, normPct(bb["magic_resist_penetrate"]))
		if strings.Contains(desc, "防御") && (strings.Contains(desc, "无视") || strings.Contains(desc, "下降") || strings.Contains(desc, "降低")) {
			if v := bb["def"]; v < 0 {
				if v >= -1.0 {
					defIgnPct = math.Max(defIgnPct, -v)
				} else {
					defIgnFlat = math.Max(defIgnFlat, -v)
				}
			}
		}
		if strings.Contains(desc, "法术抗性") && (strings.Contains(desc, "无视") || strings.Contains(desc, "下降") || strings.Contains(desc, "降低")) {
			if v := bb["magic_resistance"]; v < 0 {
				if v >= -1.0 {
					resIgnPct = math.Max(resIgnPct, -v)
				} else {
					resIgnFlat = math.Max(resIgnFlat, -v)
				}
			}
		}

		vulnMult := 1.0
		if bb["damage_scale"] == 0 && (strings.Contains(desc, "脆弱") || strings.Contains(desc, "受到的伤害提高") || strings.Contains(desc, "受到的法术伤害提高") || strings.Contains(desc, "受到的物理伤害提高")) {
			vulnMult = 1.25
		}

		isTrue := strings.Contains(desc, "真实伤害")
		isArts := c.tags["arts_dps"] || strings.Contains(desc, "法术伤害")
		isElem := strings.Contains(desc, "元素损伤") || strings.Contains(desc, "元素伤害") ||
			strings.Contains(desc, "凋亡损伤") || strings.Contains(desc, "灼燃损伤") || strings.Contains(desc, "神经损伤")

		est := evalWindow(
			base.ATK*atkMult, bat, aspd, hits, dur, ammo,
			defIgnFlat, defIgnPct, resIgnFlat, resIgnPct, vulnMult,
			isTrue, isArts, isElem,
		)
		if est.CycleDmg > best.CycleDmg {
			best = est
		}
	}
	return best
}

// estimateGroundSelfDurability computes a ground blocker's self-contained
// hardness (HP, DEF, RES, damage reduction/dodge, self-heal, and self-shields)
// against the stage's incoming physical/arts threat before external healing.
func estimateGroundSelfDurability(
	c scoredRosterOp,
	prof StageProfile,
	skillTable map[string]json.RawMessage,
) groundDurabilityEstimate {
	if !c.tags["melee"] || c.block <= 0 {
		return groundDurabilityEstimate{}
	}
	base := c.baseStats()
	talBB, talDesc := collectTalentBlackboard(c.entry, c.meta)
	sub := strings.ToLower(c.meta.SubProfessionID)

	effHP := base.MaxHP
	effDEF := base.DEF
	effRES := base.RES
	dr := 0.0
	selfHPS := 0.0
	shieldEHP := 0.0

	// 1. Talent passive durability (DEF/HP/RES buffs, dodge/DR, regen, shields).
	if v := talBB["max_hp"]; !base.production && v > 0 && v <= 1.5 {
		effHP *= (1.0 + v)
	}
	if v := talBB["def"]; !base.production && v > 0 && v <= 1.5 {
		effDEF *= (1.0 + v)
	}
	if v := talBB["magic_resistance"]; v > 0 && v <= 60 {
		effRES += v
	}
	if v := talBB["damage_resistance"]; v > 0 && v < 0.8 {
		dr = math.Max(dr, v)
	}
	if strings.Contains(talDesc, "抵挡") || strings.Contains(talDesc, "闪避") {
		if p := talBB["prob"]; p > 0 && p <= 0.6 {
			dr = math.Max(dr, p*0.9)
		}
	}
	if v := talBB["hp_recovery_per_sec"]; v > 0 && v <= 500 {
		selfHPS += v
	}
	if v := talBB["hp_recovery_per_sec_by_max_hp_ratio"]; v > 0 && v <= 0.25 {
		selfHPS += effHP * v
	}

	physATK := math.Max(500.0, prof.ThreatPhysATK)
	artsATK := prof.ThreatArtsATK
	if prof.HasGlobalHazard {
		artsATK = math.Max(artsATK, math.Max(800.0, prof.MaxEnemyATK*0.8))
	}
	peakThreat := math.Max(physATK, artsATK)

	// Juggernaut (unyield) periodic shield / barrier sustain (e.g. Mudrock, Penance).
	if sub == "unyield" {
		if strings.Contains(talDesc, "护盾") || strings.Contains(talDesc, "抵挡") {
			interval := 9.0
			if iv := talBB["interval"]; iv >= 4.0 && iv <= 20.0 {
				interval = iv
			}
			healRatio := 0.20
			if hr := talBB["hp_ratio"]; hr > 0.05 && hr <= 0.5 {
				healRatio = hr
			}
			shieldEHP += peakThreat
			selfHPS += (peakThreat + effHP*healRatio) / interval
		} else if strings.Contains(talDesc, "屏障") {
			shieldEHP += effHP * 0.6
			selfHPS += effHP * 0.05
		}
	} else if sub == "musha" || sub == "reaper" {
		// Enmity guard / Reaper attack-on-hit self-heal.
		selfHPS += 85.0
	}

	// 2. Best defensive skill contribution (uptime-weighted).
	bestSkillHP := effHP
	bestSkillDEF := effDEF
	bestSkillRES := effRES
	bestSkillDR := dr
	bestSkillHPS := selfHPS
	bestSkillShield := shieldEHP
	bestScore := -1.0

	evalSurvival := func(hp, def, res, dRed, hps, shEHP float64) (float64, float64, float64) {
		if dRed > 0.65 {
			dRed = 0.65
		}
		physDPS := math.Max(0.05*physATK, physATK-def) / 2.5 * (1.0 - dRed)
		incDPS := physDPS
		if artsATK > 0 {
			artsDPS := artsATK * math.Max(0.05, 1.0-math.Min(95.0, res)/100.0) / 2.5 * (1.0 - dRed)
			if prof.HasGlobalHazard {
				incDPS = 0.45*physDPS + 0.55*artsDPS
			} else {
				incDPS = 0.65*physDPS + 0.35*artsDPS
			}
		}
		netDrain := math.Max(25.0, incDPS-hps)
		surv := math.Min(120.0, (hp+shEHP)/netDrain)
		hardness := surv*1.2 + float64(min(c.block, 3))*12.0
		return incDPS, surv, hardness
	}

	_, _, baseH := evalSurvival(effHP, effDEF, effRES, dr, selfHPS, shieldEHP)
	bestScore = baseH

	maxSlot := len(c.meta.Skills)
	if c.entry.Elite == 0 && maxSlot > 1 {
		maxSlot = 1
	} else if c.entry.Elite == 1 && maxSlot > 2 {
		maxSlot = 2
	}
	for slot := 0; slot < maxSlot; slot++ {
		skID := c.meta.Skills[slot].SkillID
		if skID == "" || skillTable == nil {
			continue
		}
		rawSk, ok := skillTable[skID]
		if !ok || len(rawSk) == 0 {
			continue
		}
		var brief skillTableBrief
		if json.Unmarshal(rawSk, &brief) != nil || len(brief.Levels) == 0 {
			continue
		}
		lvIdx := 6
		if m := rosterSlotMastery(c.entry.Mastery, slot+1, skID); m > 0 {
			lvIdx = 6 + m
		}
		if lvIdx >= len(brief.Levels) {
			lvIdx = len(brief.Levels) - 1
		}
		lv := brief.Levels[lvIdx]
		desc := descriptionMarkup.ReplaceAllString(lv.Description, "")
		bb := bbMap(lv.Blackboard)

		uptime := 1.0
		if lv.Duration > 0 && lv.SpData.SpCost > 0 {
			uptime = lv.Duration / (lv.Duration + float64(lv.SpData.SpCost))
		} else if lv.Duration == 0 && lv.SpData.SpCost > 0 && !strings.Contains(desc, "持续时间无限") {
			uptime = 0.45
		}

		sHP, sDEF, sRES, sDR, sHPS, sShield := effHP, effDEF, effRES, dr, selfHPS, shieldEHP
		if v := bb["max_hp"]; v > 0 && v <= 2.0 {
			sHP *= (1.0 + v*uptime)
		}
		if v := bb["def"]; v > 0 && v <= 3.0 {
			sDEF *= (1.0 + v*uptime)
		}
		if v := bb["magic_resistance"]; v > 0 && v <= 60 {
			sRES += v * uptime
		}
		if v := bb["damage_resistance"]; v > 0 && v < 0.8 {
			sDR = math.Max(sDR, v*uptime)
		}
		if v := bb["hp_recovery_per_sec"]; v > 0 && v <= 600 {
			sHPS += v * uptime
		}
		if v := bb["hp_recovery_per_sec_by_max_hp_ratio"]; v > 0 && v <= 0.3 {
			sHPS += sHP * v * uptime
		}
		if sub == "guardian" && (strings.Contains(desc, "恢复") || strings.Contains(desc, "治疗")) {
			scale := 1.0
			if hs := bb["heal_scale"]; hs > 0.5 && hs <= 5.0 {
				scale = hs
			}
			cd := math.Max(4.0, float64(lv.SpData.SpCost))
			sHPS += (base.ATK * scale) / cd
		} else if strings.Contains(desc, "恢复自身") || strings.Contains(desc, "回复自身") {
			if hr := bb["hp_ratio"]; hr > 0.05 && hr <= 0.8 {
				cd := math.Max(5.0, float64(lv.SpData.SpCost))
				sHPS += (sHP * hr) / cd
			} else {
				sHPS += sHP * 0.04 * uptime
			}
		}
		if strings.Contains(desc, "护盾") || strings.Contains(desc, "屏障") {
			sShield += sHP * 0.35 * uptime
		}

		_, _, sc := evalSurvival(sHP, sDEF, sRES, sDR, sHPS, sShield)
		if sc > bestScore {
			bestScore = sc
			bestSkillHP, bestSkillDEF, bestSkillRES = sHP, sDEF, sRES
			bestSkillDR, bestSkillHPS, bestSkillShield = sDR, sHPS, sShield
		}
	}

	incDPS, surv, hardness := evalSurvival(bestSkillHP, bestSkillDEF, bestSkillRES, bestSkillDR, bestSkillHPS, bestSkillShield)
	return groundDurabilityEstimate{
		EffHP:         bestSkillHP,
		EffDEF:        bestSkillDEF,
		EffRES:        bestSkillRES,
		SelfHPS:       bestSkillHPS,
		ShieldEHP:     bestSkillShield,
		IncomingDPS:   incDPS,
		SurviveSec:    surv,
		HardnessScore: hardness,
	}
}
