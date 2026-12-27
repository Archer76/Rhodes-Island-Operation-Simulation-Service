package main

import (
	"regexp"
	"strings"

	"rios-sim/core"
)

var descriptionMarkup = regexp.MustCompile(`<[@$][^>]*>|</>`)

func fastRedeploy(seconds float64) bool { return seconds > 0 && seconds <= 25 }

// Use the same panel as battle setup. A partial roster may only support
// the phase value, which is used for candidate generation only.
func rosterRedeploy(e core.RosterEntry, m matcherCharMeta) float64 {
	if e.CharID != "" && e.Level > 0 {
		cfg := OperatorCalcConfig{CharID: e.CharID, Elite: e.Elite, Level: e.Level, Potential: max(1, e.Potential), ModuleLevel: e.ModuleLevel}
		if e.Trust != nil {
			cfg.Trust = *e.Trust
		}
		if e.Module != nil {
			cfg.Module = *e.Module
		}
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
