package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"rios-sim/mech"
	"rios-sim/mechanisms"
)

// These activities only have wave3BattleHook's single phase transition.
// In particular, its timer is not the Witch King's separate revive_duration,
// and its phase number is not either of the Pope's wave/respawn counters.
const bossOverwriteGapsID = "enemy.overwrittenData"

func init() {
	registerActivityMechSpecBuilder(bossOverwriteGapsID, buildBossOverwriteGaps)
	// MechOut has no placeholder field. Fail before battle via mech.Load,
	// which preserves the IncompleteError for errors.As.
	mech.RegisterFactory(bossOverwriteGapsID, func(raw json.RawMessage) (mech.Mechanism, error) {
		var gaps []mechanisms.Gap
		if err := json.Unmarshal(raw, &gaps); err != nil {
			return nil, err
		}
		if len(gaps) == 0 {
			return nil, fmt.Errorf("empty %s gap list", bossOverwriteGapsID)
		}
		return nil, &mechanisms.IncompleteError{Placeholders: gaps}
	})
}

func buildBossOverwriteGaps(st *Stage, raw map[string]json.RawMessage, _ string, out *MechOut) error {
	if st == nil || out == nil || len(raw["enemyDbRefs"]) == 0 {
		return nil
	}
	activity, _, _ := strings.Cut(st.LevelID, "_")
	var boss string
	switch activity {
	case "act24side", "act24sre":
		boss = "enemy_1537_mhrors"
	case "act29side", "act29sre":
		boss = "enemy_1548_ltniak"
	case "act38side", "act38sre":
		boss = "enemy_1560_cnvlap"
	case "act42side", "act42sre":
		boss = "enemy_1567_pope"
	default:
		return nil
	}
	var refs []victoriaRef
	if err := json.Unmarshal(raw["enemyDbRefs"], &refs); err != nil {
		return err
	}
	var gaps []mechanisms.Gap
	for _, ref := range refs {
		if ref.ID != boss {
			continue
		}
		add := func(key string, v h11Value) {
			var value any = v.Value
			if v.ValueStr != "" {
				value = v.ValueStr
			}
			gaps = append(gaps, mechanisms.Gap{
				ID: bossOverwriteGapsID + "." + boss + "." + key, Status: "unimplemented",
				Source: "enemyDbRefs.overwrittenData", SourceID: boss, SourceName: st.Code,
				Key: key, Level: ref.Level, RawValue: value,
				Reason: "boss mechanic missing from generic phase transition",
			})
		}
		for _, v := range ref.OverwrittenData.TalentBlackboard {
			switch v.Key {
			case "SleepListener.check_point", "Reborn.revive_duration", "Supervision.damage_value",
				"M1Reborn.max_respawn_cnt", "M2Reborn.max_respawn_cnt":
				add(v.Key, v)
			default:
				if strings.HasPrefix(v.Key, "passive.") {
					add(v.Key, v)
				}
			}
		}
		for _, skill := range ref.OverwrittenData.Skills {
			switch skill.PrefabKey {
			case "BlinkS1", "BlinkS2", "DeathmarkS1", "DeathmarkS2", "RebuildS1", "RebuildS2",
				"SwitchAudioType", "blink", "lock", "mute":
				for _, v := range skill.Blackboard {
					add(skill.PrefabKey+"."+v.Key, v)
				}
			}
		}
	}
	if len(gaps) == 0 {
		return nil
	}
	blob, err := json.Marshal(gaps)
	if err != nil {
		return err
	}
	if out.MechConfig == nil {
		out.MechConfig = map[string]json.RawMessage{}
	}
	out.Mechanisms = append(out.Mechanisms, bossOverwriteGapsID)
	out.MechConfig[bossOverwriteGapsID] = blob
	return nil
}
