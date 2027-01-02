package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestActivityFirstRebirth(t *testing.T) {
	for _, tc := range []struct {
		level, id, boss string
		duration        float64
	}{
		{"act24side_09", "act24sre", rathalosEnemy, 7.6},
		{"act29side_10", "act29sre", witchKingEnemy, 10},
		{"act38side_10", "act38sre", carnivalEnemy, 10},
		{"act42side_10", "act42sre", popeEnemy, .767},
	} {
		t.Run(tc.level, func(t *testing.T) {
			in := newBuildInputs(tc.level, "", "")
			spec := overwriteSpec(t, in, nil, 1)
			var cfg wave2SimpleMechConfig
			if err := json.Unmarshal(spec.MechConfig[tc.id], &cfg); err != nil {
				t.Fatal(err)
			}
			if cfg.FirstRebirth == nil || cfg.FirstRebirth.ID != tc.boss || cfg.FirstRebirth.Duration != tc.duration {
				t.Fatalf("bad config %+v", cfg.FirstRebirth)
			}
			if len(spec.MechConfig[bossOverwriteGapsID]) == 0 {
				t.Fatal("incomplete activity must still be gated")
			}
			ctx := &simCtx{}
			e := &enemy{sim: ctx, hp: 10000, spec: SpawnSpec{EnemyID: tc.boss, HP: 10000, DEF: 400, ATK: 1000, MoveSpeed: 1, Interval: 3, AttackRange: 5, IsFlying: tc.boss == carnivalEnemy}}
			enemies := []*enemy{e}
			ctx.enemies = &enemies
			h := wave3BattleHook{def: wave3ActivityDef{id: tc.id, bossPrefix: []string{tc.boss}}}
			h.OnBattleStart(ctx, &spec)
			h.OnEnemyInit(e)
			if h.FilterEnemyDamage(e, e.hp, nil) != 0 || !e.invincible || !e.routePaused || !e.spec.Unblockable {
				t.Fatal("lethal hit did not start transition")
			}
			frames := int(math.Ceil(tc.duration * 30))
			for i := 1; i < frames; i++ {
				h.TickEnemies(ctx, gameLogicDT, float64(i)/30)
			}
			if !e.invincible || h.FilterEnemyDamage(e, 2000, nil) != 0 {
				t.Fatal("short transition")
			}
			h.TickEnemies(ctx, gameLogicDT, tc.duration)
			if tc.boss == popeEnemy {
				if e.hp != 200 || !e.invincible {
					t.Fatalf("initial revival hp=%v", e.hp)
				}
				for i := 1; i <= 269; i++ {
					h.TickEnemies(ctx, gameLogicDT, tc.duration+float64(i)/30)
				}
			}
			if e.invincible || e.routePaused || e.spec.Unblockable || e.hp != e.spec.HP {
				t.Fatal("transition not finished")
			}
			switch tc.boss {
			case rathalosEnemy:
				if !e.spec.IsFlying || e.hp != 330000 || e.spec.ATK != 1300 {
					t.Fatal(e.hp, e.spec.ATK)
				}
			case witchKingEnemy:
				if e.spec.ATK != 500 || e.spec.DEF != 600 {
					t.Fatal(e.spec.ATK, e.spec.DEF)
				}
			case carnivalEnemy:
				if e.spec.IsFlying || e.spec.Interval != 2 || e.spec.ATK != 1300 || e.spec.AttackRange != 2.5 {
					t.Fatal(e.spec.Interval, e.spec.ATK, e.spec.AttackRange)
				}
			case popeEnemy:
				if e.hp != 10000 || e.spec.ATK != 1000 || e.spec.DEF != 400 || e.spec.MoveSpeed != 1 {
					t.Fatal(e.hp, e.spec.ATK, e.spec.DEF)
				}
			}
		})
	}
}
