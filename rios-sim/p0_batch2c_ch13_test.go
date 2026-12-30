package main

import (
	"encoding/json"
	"math"
	"testing"
)

func batch2CContext(t *testing.T, cfg mainVictoriaConfig) (*simCtx, *victoriaCtxState) {
	cfg.Enabled = true
	cfg.Chapter = 13
	s := &Spec{FPS: 30, MechConfig: map[string]json.RawMessage{mainVictoriaID: mustMarshalVictoriaCfg(t, cfg)}}
	c := &simCtx{spec: s, verdict: &Verdict{}, ops: &[]*operator{}, enemies: &[]*enemy{}, time: new(float64), cost: new(float64)}
	dispatchActivityBattleStart(c, s)
	cs, _ := getCtxActState[victoriaCtxState](c, mainVictoriaID)
	return c, cs
}
func batch2CUnit(c *simCtx, id string, x float64) *enemy {
	return c.spawnBossUnit(SpawnSpec{EnemyID: id, HP: 30000, Interval: 2}, [2]float64{x, 0})
}
func TestBatch2CFog(t *testing.T) {
	c, cs := batch2CContext(t, mainVictoriaConfig{})
	boss := batch2CUnit(c, "enemy_1547_blord", 0)
	st, _ := getEnemyActState[victoriaEnemyState](boss, mainVictoriaID)
	op := &operator{sim: c, hp: 5000, cell: [2]float64{6.2, 0}}
	*c.ops = append(*c.ops, op)
	amber := batch2CUnit(c, victoriaCh13Dseed, 7.7)
	amber.spec.Legs = []LegSpec{{Kind: "walk", Points: [][2]float64{{7, 0}, {9, 0}}, Length: 2}}
	amber.legU, amber.progress = 0.7, 0.7
	far := batch2CUnit(c, victoriaCh13Dseed, 7.71)
	tickVictoriaBlord(c, cs, boss, st, 10, 10)
	if st.BloodFogCenter != ([2]float64{6, 0}) || amber.alive() || amber.leaked || amber.spec.LifeCost != 0 || !far.alive() {
		t.Fatal("fog placement or amber removal")
	}
	boss.position[0] = 15
	hook := victoriaCh13BattleHook{}
	hook.TickEnemies(c, 0.99, 10.99)
	if len(*c.enemies) != 3 {
		t.Fatal("early conversion")
	}
	hook.TickEnemies(c, 0.01, 11)
	if len(*c.enemies) != 4 {
		t.Fatal("missing conversion")
	}
	child := (*c.enemies)[3]
	if child.spec.EnemyID != victoriaCh13Dfello || child.position != amber.position || child.legU != 0.7 || child.progress != 0.7 || child.spec.Legs[0].Length != 2 {
		t.Fatal("lost remaining path")
	}
	tickVictoriaBlord(c, cs, boss, st, 9.99, 19.99)
	if op.hp >= 5000 || !st.BloodFogActive || !far.alive() {
		t.Fatal("stationary fog")
	}
	tickVictoriaBlord(c, cs, boss, st, 0.01, 20)
	if st.BloodFogActive || len(ensureVictoriaCh13Ctx(c).PendingSpawns) != 0 {
		t.Fatal("duration or duplicate spawn")
	}
}
func TestBatch2CFogOverlap(t *testing.T) {
	c, _ := batch2CContext(t, mainVictoriaConfig{})
	op := &operator{sim: c, hp: 5000, cell: [2]float64{6, 0}}
	*c.ops = append(*c.ops, op)
	for range 2 {
		batch2CUnit(c, "enemy_1547_blord", 0)
	}
	h := mainVictoriaBattleHook{}
	h.TickEnemies(c, 10, 10)
	h.TickEnemies(c, 1, 11)
	if op.hp != 4935 {
		t.Fatalf("overlapping fog hp %v", op.hp)
	}
	h.TickEnemies(c, 1, 12)
	if op.hp != 4855 {
		t.Fatalf("next fog tick hp %v", op.hp)
	}
}
func TestBatch2CCrown(t *testing.T) {
	c, cs := batch2CContext(t, mainVictoriaConfig{})
	b := batch2CUnit(c, blord2ID, 0)
	near := batch2CUnit(c, "near", 1.7)
	far := batch2CUnit(c, "far", 1.71)
	st, _ := getEnemyActState[victoriaEnemyState](b, mainVictoriaID)
	for _, typ := range []string{"PHYSICAL", "ARTS", "MAGIC", "TRUE"} {
		want := 10.
		if typ == "TRUE" {
			want = 100
		}
		if got := b.takeTyped(100, typ, nil, true); math.Abs(got-want) > 1e-6 {
			t.Fatalf("%s %v", typ, got)
		}
		if near.takeTyped(100, typ, nil, true) != 100 {
			t.Fatal("ally shelter")
		}
	}
	far.hp -= 500
	tickVictoriaBlord(c, cs, b, st, 1, 1)
	if near.hp != 29900 || far.hp != 29500 || b.hp != 29870 {
		t.Fatalf("heal %v %v %v", near.hp, far.hp, b.hp)
	}
	b.spec.DmgResRatio = .95
	if math.Abs(b.takeTyped(100, "MAGIC", nil, true)-5) > 1e-6 {
		t.Fatal("stacked shelter")
	}
	b.spec.DmgResRatio = 0
	b.hp = 20
	b.takeTyped(100, "PHYSICAL", nil, true)
	if !b.alive() {
		t.Fatal("late shelter")
	}
}
func TestBatch2CFountain(t *testing.T) {
	c, cs := batch2CContext(t, mainVictoriaConfig{Outsets: [][2]int{{3, 0}, {10, 0}}})
	b := batch2CUnit(c, blord2ID, 0)
	st, _ := getEnemyActState[victoriaEnemyState](b, mainVictoriaID)
	tick := func(dt float64) { tickVictoriaBlord(c, cs, b, st, dt, 0) }
	tick(20)
	if st.BloodFountain2Cnt != 0 {
		t.Fatal("autonomous cast")
	}
	b.position[0] = 1
	tick(.1)
	p := cs.Outsets[0]
	if !p.Marked || st.BloodFountain2Cnt != 2 {
		t.Fatal("radius trigger")
	}
	tick(5)
	if st.BloodFountain2Cnt != 1 {
		t.Fatal("first pulse")
	}
	tick(1.99)
	if p.Destroyed {
		t.Fatal("early destruction")
	}
	tick(.01)
	if !p.Destroyed || cs.Outsets[1].Destroyed {
		t.Fatal("wrong destruction")
	}
	tick(3)
	if st.BloodFountain2Cnt != 0 {
		t.Fatal("channel duration")
	}
}
func TestBatch2CBomb(t *testing.T) {
	c, _ := batch2CContext(t, mainVictoriaConfig{})
	b := batch2CUnit(c, victoriaCh13Bmbcar1, 0)
	st := ensureVictoriaCh13Ctx(c).Enemies[b]
	dispatchActivityTickEnemies(c, 20, 20)
	if st.BmbSP != 0 || !dispatchActivityCustomEnemyMove(b, .1) || dispatchActivityEnemyMoveSpeedMul(b) != 0 {
		t.Fatal("passive regen or movement")
	}
	hit := func() { (victoriaCh13BattleHook{}).FilterEnemyDamage(st.BmbSub, 100, &operator{}) }
	for range 5 {
		hit()
	}
	dispatchActivityTickEnemies(c, .05, 20.05)
	if dispatchActivityEnemyMoveSpeedMul(b) != 0 {
		t.Fatal("early update")
	}
	dispatchActivityTickEnemies(c, .05, 20.1)
	if dispatchActivityCustomEnemyMove(b, .1) || dispatchActivityEnemyMoveSpeedMul(b) != .5 {
		t.Fatal("double scaling")
	}
	for range 8 {
		hit()
	}
	dispatchActivityTickEnemies(c, .1, 20.2)
	if st.BmbSP != 10 || dispatchActivityEnemyMoveSpeedMul(b) != 1 {
		t.Fatal("SP cap")
	}
}
func TestBatch2CSummons(t *testing.T) {
	for _, tc := range [][2]string{{victoriaCh13Dthrow, victoriaCh13Dzoms}, {victoriaCh13Dthrow2, victoriaCh13Dzoms2}, {victoriaCh13Dfat, victoriaCh13Dzomg}, {victoriaCh13Dfat2, victoriaCh13Dzomg2}} {
		t.Run(tc[1], func(t *testing.T) {
			c, _ := batch2CContext(t, mainVictoriaConfig{})
			op := &operator{sim: c, hp: 1000}
			h := victoriaCh13BattleHook{}
			for i := 1; i <= 7; i++ {
				h.OnEnemyDeath(&enemy{spec: SpawnSpec{EnemyID: tc[0]}}, c, nil, 0)
				h.TickEnemies(c, 1, 1)
				e := (*c.enemies)[i-1]
				if e.spec.EnemyID != tc[1] {
					t.Fatal(e.spec.EnemyID)
				}
				for _, typ := range []string{"PHYSICAL", "MAGIC", "TRUE"} {
					want := 10.
					if typ == "TRUE" {
						want = 100
					}
					if math.Abs(e.takeTyped(100, typ, nil, true)-want) > 1e-6 {
						t.Fatal(typ)
					}
				}
				e.blockedBy = op
				if got := dispatchActivityOperatorBlockCount(op, 2); got != 2+min(i, 6) {
					t.Fatalf("block count %d", got)
				}
			}
		})
	}
}
func TestBatch2CSpilot(t *testing.T) {
	c, _ := batch2CContext(t, mainVictoriaConfig{Altars: [][2]int{{1, 0}, {2, 0}, {3, 0}}})
	cs := ensureVictoriaCh13Ctx(c)
	c.spec.Operators = []OperatorSpec{{RNGSeed: 1}}
	e := batch2CUnit(c, victoriaCh13Spilot, 0)
	h := victoriaCh13BattleHook{}
	h.FilterEnemyDamage(e, 40000, nil)
	st := cs.Enemies[e]
	if st.SpilotRebornAltar != cs.Altars[1] {
		t.Fatal("initial seeded pick")
	}
	h.TickEnemies(c, 10, 10)
	victoriaCh13DestroyAltar(c, st.SpilotRebornAltar)
	h.TickEnemies(c, .1, 10.1)
	if st.SpilotRebornAltar != cs.Altars[2] || st.SpilotRebornRem != 20 || cs.AltarRNG.draws != 2 {
		t.Fatal("transfer")
	}
	h.TickEnemies(c, 19.99, 30.09)
	if len(*c.enemies) != 1 {
		t.Fatal("early respawn")
	}
	h.TickEnemies(c, .01, 30.1)
	if e.alive() || len(*c.enemies) != 2 || (*c.enemies)[1].position[0] != 3 {
		t.Fatal("fresh unit")
	}
}
func TestBatch2CStageBranches(t *testing.T) {
	for _, code := range []string{"13-18", "13-21"} {
		t.Run(code, func(t *testing.T) {
			build, err := BuildSpecFull(code, "", BuildSpecQuery{Plan: mustJSON(map[string]any{"stage": code, "deploys": []any{map[string]any{"operator": "芬", "position": [2]int{4, 6}, "direction": "Right", "skill": 1, "skill_level": 7, "level": 55, "elite": 1}}}), AllowDevices: true})
			if err != nil {
				t.Fatal(err)
			}
			var spec Spec
			if err = json.Unmarshal(mustJSON(build.Spec), &spec); err != nil {
				t.Fatal(err)
			}
			var cfg mainVictoriaConfig
			if err = json.Unmarshal(spec.MechConfig[mainVictoriaID], &cfg); err != nil {
				t.Fatal(err)
			}
			c, cs := batch2CContext(t, cfg)
			if code == "13-18" {
				e := batch2CUnit(c, victoriaCh13Spilot, 0)
				h := victoriaCh13BattleHook{}
				h.FilterEnemyDamage(e, 40000, nil)
				h.TickEnemies(c, 20, 20)
				fresh := (*c.enemies)[len(*c.enemies)-1]
				if fresh == e || fresh.position[0] != 3 || fresh.spec.Legs[0].Kind == "static" || fresh.hp != 30000 {
					t.Fatalf("wrong branch %v", fresh.position)
				}
			} else {
				p := cs.Outsets[0]
				p.SP = 40
				*c.cost = 10
				b := batch2CUnit(c, blord2ID, 0)
				if !(mainVictoriaBattleHook{}).OnDeviceSkillUse(c, p.Cell, 1) {
					t.Fatal("device")
				}
				bomb := (*c.enemies)[len(*c.enemies)-1]
				if bomb.spec.EnemyID != victoriaCh13Bmbcar1 || bomb.position[0] != 8 {
					t.Fatalf("bomb spawn %v", bomb.position)
				}
				bomb.position = b.position
				dispatchActivityTickEnemies(c, .1, 1.1)
				if !p.Marked || bomb.alive() || b.takeTyped(100, "MAGIC", nil, true) != 100 {
					t.Fatal("linked cast")
				}
				dispatchActivityTickEnemies(c, 7, 8.1)
				if !p.Destroyed {
					t.Fatal("linked destruction")
				}
			}
			spec.MaxTime = 10
			if _, err = runSim(&spec); err != nil {
				t.Fatal(err)
			}
		})
	}
}
