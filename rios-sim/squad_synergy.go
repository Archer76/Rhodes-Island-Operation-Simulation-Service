package main

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

type squadAura struct {
	profession string
	faction    string
	threshold  int
	global     bool
	strength   float64
}

func factionOf(m matcherCharMeta) string {
	if m.GroupID != "" {
		return m.GroupID
	}
	return m.TeamID
}

var classRecipients = regexp.MustCompile("(?:所有友方|所有|全体)【([^】]+)】")
var classProfessions = map[string]string{"先锋": "PIONEER", "近卫": "WARRIOR", "重装": "TANK", "狙击": "SNIPER", "术师": "CASTER", "医疗": "MEDIC", "辅助": "SUPPORT", "特种": "SPECIAL"}

var factionCount = regexp.MustCompile("([0-9]+|[一二三四五六七八九十])名【")

func passiveAuras(c scoredRosterOp) []squadAura {
	var out []squadAura
	for _, tal := range matcherTalents(c.entry, c.meta) {
		t := c.meta.Talents[tal.GroupIndex].Candidates[tal.CandidateIndex]
		d := descriptionMarkup.ReplaceAllString(t.Description, "")
		a := squadAura{threshold: 1}
		if _, prof, ok := tfFindClassAura([]resolvedTalent{tal}); ok {
			a.profession = prof
		} else if m := classRecipients.FindStringSubmatch(d); len(m) > 0 {
			a.profession = classProfessions[m[1]]
		}
		match := factionCount.FindStringSubmatch(d)
		if a.profession == "" && (len(match) > 0 || classRecipients.MatchString(d)) {
			a.faction = factionOf(c.meta)
			if a.faction == "" {
				continue
			}
			if len(match) > 0 {
				n, err := strconv.Atoi(match[1])
				if err != nil {
					n = 1 + len([]rune(strings.Split("一二三四五六七八九十", match[1])[0]))
				}
				a.threshold = n
				d = d[strings.Index(d, match[0]):]
			}
		}
		a.global = a.profession == "" && (strings.Contains(d, "所有干员") || strings.Contains(d, "全体干员") || strings.Contains(d, "所有友方") && !strings.Contains(d, "所有友方【"))
		if !a.global && a.faction == "" && a.profession == "" || strings.Contains(d, "攻击范围内") {
			continue
		}
		for _, kv := range t.Blackboard {
			switch strings.ToLower(kv.Key) {
			case "atk", "def", "damage_resistance", "sp_recovery_per_sec":
				a.strength += kv.Value
			case "max_hp":
				if strings.Contains(d, "生命上限") {
					a.strength += kv.Value
				}
			case "attack_speed":
				if strings.Contains(d, "攻击速度") {
					a.strength += kv.Value / 100
				}
			case "hp_recovery_per_sec_by_max_hp_ratio":
				a.strength += kv.Value * 8
			}
		}
		if a.strength > 0 {
			if strings.Contains(d, "在场") || strings.Contains(d, "场上") {
				a.strength *= 0.7
			}
			a.strength = math.Min(.4, a.strength)
			out = append(out, a)
		}
	}
	return out
}

// Score the marginal benefit, including activation of previously picked
// providers. Only other beneficiaries count toward a squad bonus.
func auraValue(team []scoredRosterOp) float64 {
	total := 0.
	for i, provider := range team {
		for _, a := range provider.auras {
			eligible, beneficiaries := 0, 0
			for j, member := range team {
				factionMatch := a.faction == "" || factionOf(member.meta) == a.faction
				if factionMatch {
					eligible++
				}
				if i != j && (a.global || factionMatch) && (a.profession == "" || member.meta.Profession == a.profession) {
					beneficiaries++
				}
			}
			if eligible >= a.threshold {
				total += float64(beneficiaries) * a.strength * 14
			}
		}
	}
	return total
}

func synergyBonus(team []scoredRosterOp, c scoredRosterOp, p StageProfile) float64 {
	bonus := auraValue(append(team, c)) - auraValue(team)
	if p.DualHighResCount > 0 || p.HighDefCount > 0 && p.HighResCount > 0 {
		if c.tags["true_dmg"] {
			bonus += 18
		}
		if c.tags["elemental"] && p.HighEpResCount == 0 {
			bonus += 12
		}
		if c.tags["summon_blocker"] {
			bonus += 8
		}
	}
	return bonus
}
