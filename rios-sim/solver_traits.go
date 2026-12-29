package main

import (
	"encoding/json"
	"regexp"
	"strings"

	"rios-sim/core"
)

var descriptionMarkup = regexp.MustCompile(`<[@$][^>]*>|</>`)

func fastRedeploy(seconds float64) bool { return seconds > 0 && seconds <= 25 }

func rosterCalcConfig(e core.RosterEntry) OperatorCalcConfig {
	cfg := OperatorCalcConfig{CharID: e.CharID, Elite: e.Elite, Level: e.Level, Potential: max(1, e.Potential), ModuleLevel: e.ModuleLevel}
	if e.Trust != nil {
		cfg.Trust = *e.Trust
	}
	if e.Module != nil {
		cfg.Module = *e.Module
	}
	return cfg
}

// Use the same panel as battle setup. A partial roster may only support
// the phase value, which is used for candidate generation only.
func rosterRedeploy(e core.RosterEntry, m matcherCharMeta) float64 {
	if e.CharID != "" && e.Level > 0 {
		cfg := rosterCalcConfig(e)
		if st, err := OperatorStatsFor(cfg, "round"); err == nil {
			if rt, err := totalOrDef(st.Total, "respawnTime", 0); err == nil && rt > 0 {
				return rt
			}
		}
	}
	if e.Elite >= 0 && e.Elite < len(m.Phases) {
		frames := m.Phases[e.Elite].AttributesKeyFrames
		if len(frames) > 0 {
			return frames[0].Data.Respawn
		}
	}
	return 0
}

var controlTypes = []struct{ keyword, tag string }{
	{"眩晕", "stun"}, {"冻结", "freeze"}, {"浮空", "levitate"}, {"沉睡", "sleep"}, {"寒冷", "cold"},
}

func markControls(tags map[string]bool, desc string) {
	for _, c := range controlTypes {
		if strings.Contains(desc, c.keyword) {
			tags[c.tag] = true
			tags["status_control"] = true
		}
	}
}

// Only penalize when every available control faces high immunity.
// Cold alone still slows and cannot be equated to freeze.
func controlsResisted(p StageProfile, tags map[string]bool) bool {
	if p.TotalEnemies <= 0 || tags["cold"] {
		return false
	}
	found := false
	for _, x := range []struct {
		tag   string
		count int
	}{
		{"stun", p.StunImmuneCount}, {"freeze", p.FrozenImmuneCount}, {"levitate", p.LevitateImmuneCount}, {"sleep", p.SleepImmuneCount},
	} {
		if tags[x.tag] {
			found = true
			if x.count*2 < p.TotalEnemies {
				return false
			}
		}
	}
	return found
}

type airModes struct{ basic, active bool }

func airEligibility(e core.RosterEntry, slot int) airModes {
	if !allowsFlyingTarget(e.CharID) || slot > e.Elite+1 {
		return airModes{}
	}
	chars, _ := loadCharTable()
	var meta matcherCharMeta
	if json.Unmarshal(chars[e.CharID], &meta) != nil {
		return airModes{}
	}
	trait := descriptionMarkup.ReplaceAllString(meta.Description, "")
	remote := strings.Contains(trait, "远程攻击") || strings.Contains(trait, "空中")
	basic := (remote || (meta.Position == "RANGED" && meta.Profession != "MEDIC" && meta.SubProfessionID != "bard" && meta.SubProfessionID != "blessing")) && !strings.Contains(trait, "地面敌人") && !strings.Contains(trait, "通常不攻击")
	modes := airModes{basic, basic}
	if slot > 0 && slot <= len(meta.Skills) {
		level, _, err := resolveSlotTraining(e, slot, nil)
		if err != nil {
			return modes
		}
		sk, err := SkillMetaFor(meta.Skills[slot-1].SkillID, level)
		if err != nil {
			return modes
		}
		desc := descriptionMarkup.ReplaceAllString(sk.Description, "")
		switch {
		case strings.Contains(desc, "无法对空") || strings.Contains(desc, "仅攻击地面") || strings.Contains(desc, "只攻击地面"):
			modes.active = false
		case strings.Contains(desc, "可以对空") || strings.Contains(desc, "可对空") || strings.Contains(desc, "可以攻击空中") || strings.Contains(desc, "攻击空中单位"):
			modes.active = true
		case strings.Contains(desc, "停止攻击") && !strings.Contains(desc, "锁定敌人攻击"):
			modes.active = false
		}
	}
	return modes
}

func setAirTag(tags map[string]bool, e core.RosterEntry, slots []int) {
	delete(tags, "anti_air")
	for _, slot := range slots {
		a := airEligibility(e, slot)
		if a.basic || a.active {
			tags["anti_air"] = true
			return
		}
	}
}
