package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestP0VictoriaLethalOrder(t *testing.T) {
	for _, tc := range []struct {
		kind string
		hard bool
		want float64
	}{
		{"mandra", false, 40}, {"mandra", true, 35}, {"manfri", false, 0}, {"wdslm", false, 80},
	} {
		for _, dt := range []string{"PHYSICAL", "MAGIC", "ARTS", ""} {
			t.Run(tc.kind+"/"+dt, func(t *testing.T) {
				ctx := &simCtx{time: new(float64)}
				setCtxActState(ctx, mainVictoriaID, &victoriaCtxState{Cfg: mainVictoriaConfig{Enabled: true, HardMode: tc.hard}})
				e := &enemy{hp: 100, sim: ctx, spec: SpawnSpec{HP: 100}}
				st := &victoriaEnemyState{Kind: tc.kind, Phase: 1, StoneSkin: true, HalfHP1Triggered: true}
				setEnemyActState(e, mainVictoriaID, st)
				frag := &enemy{hp: 100, sim: ctx}
				fs := &victoriaEnemyState{Kind: "wdslm", Phase: 1, IsWdslmFragment: true}
				if tc.kind == "wdslm" {
					setEnemyActState(frag, mainVictoriaID, fs)
					ctx.enemies = &[]*enemy{e, frag}
				}
				if got := e.takeTyped(100, dt, nil, false); math.Abs(got-tc.want) > 1e-8 || st.Phase != 1 || st.Reborn || e.invincible {
					t.Fatalf("dealt %v, phase %v", got, st.Phase)
				}
				if tc.kind == "wdslm" && (frag.hp != 20 || fs.Phase != 1) {
					t.Fatalf("fragment hp %v phase %d", frag.hp, fs.Phase)
				}
				seq := st.DodgeSeq
				e.takeTyped(e.hp, "TRUE", nil, false)
				if st.Phase != 2 || !st.Reborn || !e.invincible || st.DodgeSeq != seq || tc.kind == "wdslm" && !fs.Reborn {
					t.Fatalf("true lethal: %+v", st)
				}
			})
		}
	}
}

func TestP0ActivityDamage(t *testing.T) {
	for _, tc := range []struct {
		id   string
		want float64
	}{
		{"enemy_1602_blksnk2", 30}, {"enemy_1603_hlystp2", 30}, {"enemy_1253_lysytc", 50}, {"enemy_1249_lysdb", 0},
	} {
		for _, dt := range []string{"PHYSICAL", "MAGIC", "ARTS", "", "TRUE", "ELEMENT", "ELEMENTAL", "LIFE_LOSS"} {
			t.Run(tc.id+"/"+dt, func(t *testing.T) {
				ctx := &simCtx{enemies: &[]*enemy{{hp: 1, spec: SpawnSpec{EnemyID: act55EnemyDsjred}}}}
				e := &enemy{hp: 500, sim: ctx, spec: SpawnSpec{EnemyID: tc.id, HP: 500}}
				initAct55Enemy(e)
				setCtxActState(ctx, act21ID, &act21CtxState{Enabled: true})
				act21BattleHook{}.OnEnemyInit(e)
				want := tc.want
				switch dt {
				case "TRUE", "ELEMENT", "ELEMENTAL", "LIFE_LOSS":
					want = 100
				}
				if got := e.takeTyped(100, dt, nil, false); got != want {
					t.Fatalf("got %v want %v", got, want)
				}
				if tc.want == 0 {
					st, _ := getEnemyActState[act21EnemyState](e, act21ID)
					if st.ShieldLeft != int(want/100) {
						t.Fatalf("shield left %d", st.ShieldLeft)
					}
				}
			})
		}
	}
}

func TestP0StageTimings(t *testing.T) {
	for _, tc := range []struct {
		code, id string
		want     float64
	}{
		{"H7-4", mrBossPatrt, 30}, {"H10-1", "enemy_1528_manfri", 12}, {"H10-2", "enemy_1528_manfri", 30}, {"H10-3", "enemy_1528_manfri", 8}, {"H12-4", wdslmID, 35},
	} {
		t.Run(tc.code, func(t *testing.T) {
			b, err := BuildSpecFull(tc.code, "", BuildSpecQuery{})
			if err != nil {
				t.Fatal(err)
			}
			var spec Spec
			if err = json.Unmarshal(mustJSON(b.Spec), &spec); err != nil {
				t.Fatal(err)
			}
			ctx := &simCtx{time: new(float64)}
			e := &enemy{sim: ctx}
			ctx.enemies = &[]*enemy{e}
			for _, sp := range spec.Spawns {
				if sp.EnemyID == tc.id {
					e.spec = sp
					e.hp = sp.HP
					break
				}
			}
			if e.hp == 0 {
				t.Fatal("missing boss spawn")
			}
			if tc.id == mrBossPatrt {
				cs := &mainReunionCtxState{Enabled: true}
				setCtxActState(ctx, mainReunionID, cs)
				st := &mainReunionEnemyState{BossKind: tc.id, Phase: 1}
				setEnemyActState(e, mainReunionID, st)
				e.takeTyped(e.hp, "TRUE", nil, false)
				if st.RebornRem != tc.want {
					t.Fatalf("rebirth %v", st.RebornRem)
				}
				cs.tickPatriot(ctx, e, st, nil, 15, 15)
				if e.hp != 1+e.spec.HP/2 {
					t.Fatalf("halfway HP %v", e.hp)
				}
				cs.tickPatriot(ctx, e, st, nil, 15, 30)
				if st.Phase != 2 || e.hp != e.spec.HP {
					t.Fatal("rebirth incomplete")
				}
				return
			}
			cs := &victoriaCtxState{}
			if err = json.Unmarshal(spec.MechConfig[mainVictoriaID], &cs.Cfg); err != nil {
				t.Fatal(err)
			}
			setCtxActState(ctx, mainVictoriaID, cs)
			st := &victoriaEnemyState{Phase: 2}
			setEnemyActState(e, mainVictoriaID, st)
			if tc.id == wdslmID {
				st.Kind = "wdslm"
				tickVictoriaWdslm(ctx, cs, e, st, 1, 1)
				if st.SyncSummonAtkCD != tc.want {
					t.Fatalf("sync cooldown %v", st.SyncSummonAtkCD)
				}
			} else {
				st.Kind = "manfri"
				ctx.ops = &[]*operator{{hp: 10000}}
				cs.GunCtrls = []*victoriaGunCtrlState{{SP: 1, SPCost: 1}}
				mainVictoriaBattleHook{}.TickEnemies(ctx, 0.25, 1)
				if st.DodgeDisabled != tc.want-0.25 {
					t.Fatalf("shield disabled %v, fires %d", st.DodgeDisabled, cs.GunCtrlFires)
				}
			}
		})
	}
}

func TestP0Act56Barrier(t *testing.T) {
	src := &operator{hp: 100}
	st := &act56EnemyState{kind: act56EnemyDctles, lesDR: 0.8, barrierHP: 30}
	e := &enemy{hp: 500, blockedBy: src, act56: st}
	if got := e.takeTyped(100, "TRUE", src, false); got != 100 || st.barrierHP != 30 || st.hurtStacks != 1 {
		t.Fatalf("true hit %v, barrier %v, stacks %d", got, st.barrierHP, st.hurtStacks)
	}
	if got := e.takeTyped(100, "MAGIC", src, false); got != 0 || math.Abs(st.barrierHP-10) > 1e-8 {
		t.Fatalf("magic hit %v, barrier %v", got, st.barrierHP)
	}
}

func TestP0RedirectBeforeRebirth(t *testing.T) {
	ctx := &simCtx{}
	e := &enemy{hp: 100, sim: ctx}
	goblet := &enemy{hp: 500, sim: ctx, spec: SpawnSpec{EnemyID: act1MainMobLrrook}}
	ctx.enemies = &[]*enemy{e, goblet}
	st := &act1MainEnemyState{Kind: "lrtsia", Phase: 1}
	setEnemyActState(e, act1MainID, st)
	if got := e.takeTyped(100, "PHYSICAL", nil, false); got != 5 || st.Phase != 1 || goblet.hp != 405 {
		t.Fatalf("hit %v phase %v goblet %v", got, st.Phase, goblet.hp)
	}
	goblet.hp = 0
	e.takeTyped(100, "PHYSICAL", nil, false)
	if st.Phase != 2 || !st.Reborning {
		t.Fatal("missing phase change")
	}
}
