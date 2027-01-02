package main

import (
	"encoding/json"
	"fmt"
	"math"
)

// First transitions only. The activity and skill gaps remain mandatory.
const (
	rathalosEnemy  = "enemy_1537_mhrors"
	witchKingEnemy = "enemy_1548_ltniak"
	carnivalEnemy  = "enemy_1560_cnvlap"
	popeEnemy      = "enemy_1567_pope"
)

type activityFirstRebirth struct {
	ID                                         string
	Duration, HealRatio                        float64
	HP, Attack, Defense, Resistance, MoveScale float64
	AttackSpeed, RangeDelta, Recovery          float64
}

func buildActivityFirstRebirth(st *Stage, raw map[string]json.RawMessage, activity string) (*activityFirstRebirth, error) {
	var id string
	switch activity {
	case "act24sre":
		id = rathalosEnemy
	case "act29sre":
		id = witchKingEnemy
	case "act38sre":
		id = carnivalEnemy
	case "act42sre":
		id = popeEnemy
	default:
		return nil, nil
	}
	var refs []victoriaRef
	if len(raw["enemyDbRefs"]) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(raw["enemyDbRefs"], &refs); err != nil {
		return nil, err
	}
	for _, ref := range refs {
		if ref.ID != id {
			continue
		}
		lib, err := LoadEnemyLibrary()
		if err != nil {
			return nil, err
		}
		es, err := lib.At(id, ref.Level)
		if err != nil {
			return nil, err
		}
		b := make(map[string]any)
		for k, v := range es.TalentBlackboard {
			b[k] = v
		}
		for _, v := range ref.OverwrittenData.TalentBlackboard {
			b[v.Key] = v.Value
		}
		copyStats := *es
		copyStats.TalentBlackboard = b
		adjusted, _ := ApplyBBMuls(&copyStats, ParseRuneMuls(st.Runes, st.Difficulty))
		var missing string
		read := func(key string) float64 {
			v, ok := toFloat(adjusted.TalentBlackboard[key])
			if !ok {
				missing = key
			}
			return v
		}
		r := &activityFirstRebirth{ID: id, HealRatio: 1}
		if id == popeEnemy {
			r.Duration = read("M0Reborn.duration")
			r.HealRatio = read("M0Reborn.hp_ratio")
			r.HP = read("AttributeMinus.max_hp")
			r.Attack = read("AttributeMinus.atk")
			r.Defense = read("AttributeMinus.def")
			r.Resistance = read("AttributeMinus.magic_resistance")
			r.MoveScale = read("AttributeMinus.move_speed")
			r.Recovery = read("R1Passive.hp_recovery_per_sec_by_max_hp_ratio")
		} else {
			r.Duration = read("Reborn.duration")
		}
		switch id {
		case rathalosEnemy:
			r.HP = read("Reborn.max_hp")
			r.Attack = read("Reborn.atk")
		case witchKingEnemy:
			r.Attack = read("AttributeUP.atk")
			r.Defense = read("AttributeUP.def")
		case carnivalEnemy:
			r.Attack = read("p2passive.atk")
			r.AttackSpeed = read("p2passive.attack_speed")
			r.RangeDelta = read("p2passive.ability_range_forward_extend")
		}
		if missing != "" || r.Duration <= 0 || (id == popeEnemy && r.MoveScale <= 0) {
			return nil, fmt.Errorf("%s: invalid first rebirth blackboard %q", id, missing)
		}
		return r, nil
	}
	return nil, nil
}

func (r *activityFirstRebirth) popeFirstForm(e *enemy, sign float64) {
	e.spec.HP += sign * r.HP
	e.spec.ATK += sign * r.Attack
	e.spec.DEF += sign * r.Defense
	e.spec.RES += sign * r.Resistance
	if sign > 0 {
		e.spec.MoveSpeed *= r.MoveScale
		e.hp += r.HP
	} else {
		e.spec.MoveSpeed /= r.MoveScale
	}
}

func (s *wave3BossState) tickFirstRebirth(e *enemy, dt float64) {
	r := s.FirstRebirth
	if s.ArrivalRem > 0 {
		s.ArrivalRem -= dt
		e.hp = math.Min(e.spec.HP, e.hp+r.Recovery*dt*e.spec.HP)
		if s.ArrivalRem > 1e-9 {
			return
		}
		r.popeFirstForm(e, -1)
	} else {
		s.RebornRem -= dt
		if s.RebornRem > 1e-9 {
			return
		}
		switch r.ID {
		case rathalosEnemy:
			e.spec.HP += r.HP
			e.spec.ATK += r.Attack
			e.spec.IsFlying = true
		case witchKingEnemy:
			e.spec.ATK *= 1 + r.Attack
			e.spec.DEF *= 1 + r.Defense
		case carnivalEnemy:
			e.spec.IsFlying = false
			e.spec.ATK += r.Attack
			e.spec.Interval /= 1 + r.AttackSpeed
			e.spec.AttackRange = math.Max(0, e.spec.AttackRange+r.RangeDelta)
		case popeEnemy:
			// PRTS 圣徒：第一形态重生后仍无敌，8.96 秒后进入第二形态。
			e.hp = e.spec.HP * r.HealRatio
			s.ArrivalRem = 8.96
			return
		}
	}
	s.BossPhase = 2
	s.Reborning = false
	e.invincible = false
	e.routePaused, e.spec.Unblockable = s.WasPaused, s.WasUnblockable
	e.hp = e.spec.HP
	e.attackTimer = 0
	e.attackClock.Reset()
}
