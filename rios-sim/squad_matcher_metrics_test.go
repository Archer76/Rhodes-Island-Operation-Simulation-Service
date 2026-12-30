package main

import (
	"encoding/json"
	"strings"
	"testing"

	"rios-sim/core"
)

func makeMatcherTestChar(hp, atk, def, res, bat float64, sub string, skillID string) matcherCharMeta {
	var m matcherCharMeta
	m.SubProfessionID = sub
	m.Phases = make([]struct {
		AttributesKeyFrames []struct {
			Level int `json:"level"`
			Data  struct {
				MaxHP           float64 `json:"maxHp"`
				Cost            int     `json:"cost"`
				ATK             float64 `json:"atk"`
				Def             float64 `json:"def"`
				MagicResistance float64 `json:"magicResistance"`
				BaseAttackTime  float64 `json:"baseAttackTime"`
				BlockCnt        int     `json:"blockCnt"`
				Respawn         float64 `json:"respawnTime"`
			} `json:"data"`
		} `json:"attributesKeyFrames"`
	}, 3)
	for p := range m.Phases {
		m.Phases[p].AttributesKeyFrames = make([]struct {
			Level int `json:"level"`
			Data  struct {
				MaxHP           float64 `json:"maxHp"`
				Cost            int     `json:"cost"`
				ATK             float64 `json:"atk"`
				Def             float64 `json:"def"`
				MagicResistance float64 `json:"magicResistance"`
				BaseAttackTime  float64 `json:"baseAttackTime"`
				BlockCnt        int     `json:"blockCnt"`
				Respawn         float64 `json:"respawnTime"`
			} `json:"data"`
		}, 1)
		m.Phases[p].AttributesKeyFrames[0].Level = 1
		m.Phases[p].AttributesKeyFrames[0].Data.MaxHP = hp
		m.Phases[p].AttributesKeyFrames[0].Data.ATK = atk
		m.Phases[p].AttributesKeyFrames[0].Data.Def = def
		m.Phases[p].AttributesKeyFrames[0].Data.MagicResistance = res
		m.Phases[p].AttributesKeyFrames[0].Data.BaseAttackTime = bat
		m.Phases[p].AttributesKeyFrames[0].Data.BlockCnt = 3
	}
	if skillID != "" {
		m.Skills = []struct {
			SkillID string `json:"skillId"`
		}{{SkillID: skillID}}
	}
	return m
}

func TestEstimateOpBossDamage_PenetrationAndTrueVsScratch(t *testing.T) {
	skillTable := map[string]json.RawMessage{
		"sk_phys_fast": json.RawMessage(`{"levels":[{"duration":20,"description":"攻击力+20%，攻速+50","spData":{"initSp":10,"spCost":30},"blackboard":[{"key":"atk","value":0.2},{"key":"attack_speed","value":50}]}]}`),
		"sk_true_dmg":  json.RawMessage(`{"levels":[{"duration":20,"description":"攻击力+120%，造成真实伤害","spData":{"initSp":15,"spCost":40},"blackboard":[{"key":"atk","value":1.2}]}]}`),
		"sk_res_pen":   json.RawMessage(`{"levels":[{"duration":25,"description":"攻击力+100%，攻击无视目标40点法术抗性","spData":{"initSp":15,"spCost":40},"blackboard":[{"key":"atk","value":1.0},{"key":"magic_resist_penetrate_fixed","value":40}]}]}`),
		"sk_high_dph":  json.RawMessage(`{"levels":[{"duration":20,"description":"攻击力+250%","spData":{"initSp":15,"spCost":40},"blackboard":[{"key":"atk","value":2.5}]}]}`),
	}

	extremeBoss := StageProfile{
		BossCount:  2,
		BossMaxHP:  60000,
		BossMaxDEF: 3000,
		BossMaxRES: 75,
	}
	physScratch := scoredRosterOp{
		entry: core.RosterEntry{Name: "fast_sniper", Elite: 2, Level: 90},
		meta:  makeMatcherTestChar(1600, 650, 150, 0, 1.0, "fastshot", "sk_phys_fast"),
		tags:  map[string]bool{"dps": true, "phys_dps": true},
	}
	trueCarry := scoredRosterOp{
		entry: core.RosterEntry{Name: "true_carry", Elite: 2, Level: 90},
		meta:  makeMatcherTestChar(2000, 800, 200, 10, 1.3, "corecaster", "sk_true_dmg"),
		tags:  map[string]bool{"dps": true, "true_dmg": true},
	}
	resPenCarry := scoredRosterOp{
		entry: core.RosterEntry{Name: "res_pen_caster", Elite: 2, Level: 90},
		meta:  makeMatcherTestChar(1800, 820, 130, 20, 1.6, "corecaster", "sk_res_pen"),
		tags:  map[string]bool{"dps": true, "arts_dps": true},
	}

	estScratch := estimateOpBossDamage(physScratch, extremeBoss, skillTable)
	estTrue := estimateOpBossDamage(trueCarry, extremeBoss, skillTable)
	estResPen := estimateOpBossDamage(resPenCarry, extremeBoss, skillTable)

	if estScratch.PenRatio > 0.12 {
		t.Fatalf("expected low-DPH physical attacker to fall into scratch zone vs 3000 DEF, got pen=%.3f", estScratch.PenRatio)
	}
	if estTrue.PenRatio < 0.99 || estTrue.CycleDmg <= estScratch.CycleDmg*5 {
		t.Fatalf("expected true damage carry to dominate vs 3000 DEF/75 RES: true=%+v scratch=%+v", estTrue, estScratch)
	}
	if estResPen.PenRatio < 0.60 || estResPen.CycleDmg <= estScratch.CycleDmg*3 {
		t.Fatalf("expected flat RES-penetration caster to bypass 75 RES: resPen=%+v scratch=%+v", estResPen, estScratch)
	}

	// Against moderate DEF (800, e.g. H8-4 Black Snake), a high-DPH physical burst should penetrate cleanly.
	modBoss := StageProfile{BossCount: 1, BossMaxHP: 60000, BossMaxDEF: 800, BossMaxRES: 50}
	highDPH := scoredRosterOp{
		entry: core.RosterEntry{Name: "high_dph", Elite: 2, Level: 90},
		meta:  makeMatcherTestChar(2200, 900, 300, 0, 1.5, "heavyshooter", "sk_high_dph"),
		tags:  map[string]bool{"dps": true, "phys_dps": true},
	}
	estHighDPH := estimateOpBossDamage(highDPH, modBoss, skillTable)
	if estHighDPH.PenRatio < 0.70 || estHighDPH.CycleDmg < 25000 {
		t.Fatalf("expected high-DPH physical burst to penetrate 800 DEF cleanly, got %+v", estHighDPH)
	}
}

func TestEstimateGroundSelfDurability_ShieldHealAndTankVsFragile(t *testing.T) {
	skillTable := map[string]json.RawMessage{
		"sk_def_buff": json.RawMessage(`{"levels":[{"duration":30,"description":"防御力+90%","spData":{"initSp":10,"spCost":30},"blackboard":[{"key":"def","value":0.9}]}]}`),
		"sk_heal":     json.RawMessage(`{"levels":[{"duration":0,"description":"恢复自身生命","spData":{"initSp":0,"spCost":4},"blackboard":[{"key":"heal_scale","value":1.8}]}]}`),
	}
	prof := StageProfile{
		HasGlobalHazard: true,
		MaxEnemyATK:     1200,
		ThreatPhysATK:   1200,
		ThreatArtsATK:   1000,
	}

	// Fragile 1-block guard (low DEF, no self-heal/shield).
	fragile := scoredRosterOp{
		entry: core.RosterEntry{Name: "fragile_guard", Elite: 2, Level: 60},
		meta:  makeMatcherTestChar(2000, 700, 320, 0, 1.0, "fearless", ""),
		block: 1,
		tags:  map[string]bool{"melee": true},
	}
	// Pure DEF/dodge protector (Hoshiguma-like).
	protectorMeta := makeMatcherTestChar(3800, 490, 780, 0, 1.2, "protector", "sk_def_buff")
	protectorMeta.Talents = []matcherTalent{{Candidates: []matcherTalentRank{{
		Description: "获得25%的物理和法术抵挡",
		Blackboard: []struct {
			Key   string  `json:"key"`
			Value float64 `json:"value"`
		}{{Key: "prob", Value: 0.25}},
	}},
	}}
	protector := scoredRosterOp{
		entry: core.RosterEntry{Name: "protector_tank", Elite: 2, Level: 60},
		meta:  protectorMeta,
		block: 3,
		tags:  map[string]bool{"melee": true, "tank": true, "main_tank": true},
	}

	// Juggernaut with periodic shield + 20% HP heal on break (Mudrock-like).
	juggMeta := makeMatcherTestChar(4000, 820, 620, 10, 1.6, "unyield", "")
	juggMeta.Talents = []matcherTalent{{Candidates: []matcherTalentRank{{
		Description: "每隔9秒获得一层护盾，抵挡一次伤害，护盾被打破时恢复20%最大生命",
		Blackboard: []struct {
			Key   string  `json:"key"`
			Value float64 `json:"value"`
		}{{Key: "interval", Value: 9.0}, {Key: "hp_ratio", Value: 0.20}},
	}},
	}}
	jugg := scoredRosterOp{
		entry: core.RosterEntry{Name: "jugg_tank", Elite: 2, Level: 60},
		meta:  juggMeta,
		block: 3,
		tags:  map[string]bool{"melee": true, "tank": true, "main_tank": true, "self_sustain_tank": true},
	}

	dFragile := estimateGroundSelfDurability(fragile, prof, skillTable)
	dProtector := estimateGroundSelfDurability(protector, prof, skillTable)
	dJugg := estimateGroundSelfDurability(jugg, prof, skillTable)

	if dProtector.SurviveSec <= dFragile.SurviveSec*2 || dProtector.HardnessScore <= dFragile.HardnessScore {
		t.Fatalf("expected protector to far outlast fragile guard: protector=%+v fragile=%+v", dProtector, dFragile)
	}
	if dJugg.SurviveSec <= dProtector.SurviveSec || dJugg.ShieldEHP <= 0 || dJugg.SelfHPS <= 0 {
		t.Fatalf("expected shield+self-heal juggernaut to outlast pure DEF protector under high arts hazard: jugg=%+v protector=%+v", dJugg, dProtector)
	}
}

func TestBurstAmmoAndCounter(t *testing.T) {
	add, scale, ammo := burstModifiers(nil, "攻击力+100%，相当于攻击力300%，装有6发弹药")
	if add != 1 || scale != 3 || ammo != 6 {
		t.Fatalf("literal modifiers: %v %v %v", add, scale, ammo)
	}
	c := scoredRosterOp{meta: makeMatcherTestChar(1000, 1000, 0, 0, 1, "", "burst"), tags: map[string]bool{"dps": true}}
	table := map[string]json.RawMessage{"burst": json.RawMessage(`{"levels":[{"duration":0,"blackboard":[{"key":"attack_power","value":1},{"key":"blast_scale","value":3},{"key":"ammo","value":6}]}]}`)}
	est := estimateOpBossDamage(c, StageProfile{BossCount: 1, BossMaxDEF: 3000}, table)
	if est.CycleDmg != 18000 || est.PenRatio != 0.5 {
		t.Fatalf("ammo estimate %+v", est)
	}
	fast := scoredRosterOp{meta: makeMatcherTestChar(1000, 300, 0, 0, 0.25, "", ""), tags: c.tags}
	prof := StageProfile{BossCount: 1}
	if estimateOpBossDamage(fast, prof, nil).CycleDmg <= estimateOpBossDamage(c, prof, nil).CycleDmg {
		t.Fatal("expected uncapped rapid attacks to win")
	}
	prof.BossHasOnHitCounter = bossHasOnHitCounter(EnemyStats{RawSources: []EnemyRawSource{{Raw: json.RawMessage(`{"spData":{"spType":"INCREASE_WHEN_TAKEN_DAMAGE"}}`)}}})
	if estimateOpBossDamage(fast, prof, nil).CycleDmg != 40*300 || estimateOpBossDamage(c, prof, nil).CycleDmg != 20000 {
		t.Fatal("counter should favor high DPH")
	}
}

func TestBurstAmmoProduction(t *testing.T) {
	chars, err := loadCharTable()
	if err != nil {
		t.Skip(err)
	}
	skills, err := LoadSkillTable()
	if err != nil {
		t.Skip(err)
	}
	// Discover physical burst fixtures by the raw third skill's stats.
	found := false
	for id, raw := range chars {
		var m matcherCharMeta
		if json.Unmarshal(raw, &m) != nil || len(m.Skills) < 3 || m.Profession != "SNIPER" {
			continue
		}
		sk := m.Skills[2].SkillID
		var b skillTableBrief
		if json.Unmarshal(skills[sk], &b) != nil || len(b.Levels) < 10 {
			continue
		}
		lv := b.Levels[9]
		if !strings.Contains(lv.Description, "发弹药") || !strings.Contains(lv.Description, "攻击力提升至") || bbMap(lv.Blackboard)["atk"] < 1.5 {
			continue
		}
		c := scoredRosterOp{entry: core.RosterEntry{CharID: id, Name: m.Name, Elite: 2, Level: 90, Mastery: map[string]int{sk: 3}}, meta: m, tags: map[string]bool{"phys_dps": true}}
		est := estimateOpBossDamage(c, StageProfile{BossCount: 1, BossMaxDEF: 3000}, map[string]json.RawMessage{sk: skills[sk]})
		t.Logf("%s S3: %+v", id, est)
		if est.PenRatio <= 0.25 || est.CycleDmg <= 10000 {
			t.Fatal("high multiplier ammo skill undervalued")
		}
		found = true
	}
	if !found {
		t.Skip("no high multiplier ammo skill in this snapshot")
	}
}
