package main

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"

	"rios-sim/mechanisms"
)

func batchBattle(id string, cfg any) *simCtx {
	raw, _ := json.Marshal(cfg)
	spec := &Spec{Life: 3, Mechanisms: []string{id}, MechConfig: map[string]json.RawMessage{id: raw}}
	ctx := &simCtx{spec: spec, time: new(float64), life: &spec.Life, verdict: &Verdict{}, ops: &[]*operator{}, enemies: &[]*enemy{}}
	dispatchActivityBattleStart(ctx, spec)
	return ctx
}
func batchUnit(id string, x, y float64) SpawnSpec {
	return SpawnSpec{EnemyID: id, HP: 10000, Interval: 3, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{x, y}}}}}
}

func TestBatch1Cocoon(t *testing.T) {
	ctx := batchBattle(act1MainID, act1MainMechConfig{Enabled: true})
	ally := &operator{hp: 100, cell: [2]float64{1, 1}, sim: ctx}
	killer := &operator{hp: 100, cell: [2]float64{4, 1}, sim: ctx}
	*ctx.ops = []*operator{ally, killer}
	act1MainSpawnCocoon(ctx, [2]float64{0, 1})
	c := (*ctx.enemies)[0]
	if !c.invincible || c.spec.HP != 3500 || !c.spec.NotCountInTotal || c.spec.LifeCost != 0 || c.takeTyped(4000, "TRUE", killer, false) != 0 {
		t.Fatal("invalid empty-tile cocoon")
	}
	act1MainSpawnCocoon(ctx, ally.cell)
	c = (*ctx.enemies)[1]
	if c.invincible || !ally.imprisoned() || ally.takeWithMeta(50, "TRUE", nil, 0) != 0 {
		t.Fatal("imprisonment missing")
	}
	c.takeTyped(4000, "TRUE", killer, false)
	resolve(*ctx.enemies, new(float64), ctx.life, 1, ctx.verdict)
	if ally.imprisoned() || !killer.imprisoned() || len(*ctx.enemies) != 3 {
		t.Fatal("incorrect kill transfer")
	}
	act1MainSpawnCocoon(ctx, killer.cell)
	if len(*ctx.enemies) != 3 {
		t.Fatal("duplicate cocoon")
	}
}

func TestBatch1Theresa(t *testing.T) {
	ctx := batchBattle(act1MainID, act1MainMechConfig{Enabled: true, CocoonTiles: [][2]int{{0, 1}, {1, 0}, {1, 2}, {2, 1}, {3, 1}}})
	e := ctx.spawnBossUnit(batchUnit("enemy_1554_lrtsia", 0, 0), [2]float64{})
	*ctx.ops = []*operator{{hp: 100, cell: [2]float64{1, 1}}, {hp: 100, cell: [2]float64{0, 1}}, {hp: 100, cell: [2]float64{2, 0}}}
	e.takeTyped(5600, "TRUE", nil, false)
	if len(*ctx.enemies) != 3 || (*ctx.ops)[2].imprisoned() {
		t.Fatal("radius")
	}
	st, _ := getEnemyActState[act1MainEnemyState](e, act1MainID)
	st.Phase = 2
	st.CocoonSpreadTm = 1
	hook := act1MainBattleHook{}
	hook.TickEnemies(ctx, 1, 1)
	if len(*ctx.enemies) != 6 {
		t.Fatalf("spread count %d", len(*ctx.enemies)-1)
	}
	for i := 0; i < 54; i++ {
		act1MainSpawnCocoon(ctx, [2]float64{float64(i), 5})
	}
	(*ctx.enemies)[1].hp = 0
	hook.TickEnemies(ctx, 0, 1)
	if *ctx.life != 3 {
		t.Fatal("dead cocoon counted")
	}
	act1MainSpawnCocoon(ctx, [2]float64{60, 5})
	hook.TickEnemies(ctx, 0, 1)
	hook.TickEnemies(ctx, 0, 1)
	if *ctx.life != -97 {
		t.Fatal("Doom", *ctx.life)
	}
}

func TestBatch1Core(t *testing.T) {
	ctx := batchBattle(act1MainID, act1MainMechConfig{Enabled: true, CoreCells: [][2]int{{1, 1}, {1, 2}}})
	e := ctx.spawnBossUnit(batchUnit("enemy_1553_lrdead_2", 0, 0), [2]float64{})
	hook := act1MainBattleHook{}
	if hook.OnDeviceSkillUse(ctx, [2]int{1, 1}, 0) {
		t.Fatal("P1 device click")
	}
	cs, _ := getCtxActState[act1MainCtxState](ctx, act1MainID)
	cs.Cores[[2]int{1, 1}].takeTyped(1e6, "TRUE", nil, false)
	hook.TickEnemies(ctx, 6, 6)
	if !e.invincible || ctx.bossReleased {
		t.Fatal("premature P2")
	}
	cs.Cores[[2]int{1, 2}].takeTyped(1e6, "TRUE", nil, false)
	hook.TickEnemies(ctx, 4.99, 10.99)
	if !e.invincible || ctx.bossReleased {
		t.Fatal("missing 5s delay")
	}
	hook.TickEnemies(ctx, 0.01, 11)
	if e.alive() || !e.offMap || !ctx.bossReleased || len(*ctx.enemies) != 4 || (*ctx.enemies)[3].spec.EnemyID != "enemy_1553_lrdead" {
		t.Fatal("P2")
	}
}

func TestBatch1Folchr(t *testing.T) {
	ctx := batchBattle(act3MainID, act3MainMechConfig{Enabled: true})
	sp := batchUnit("enemy_1572_folchr", 0, 0)
	sp.BossBranches = map[string][]SpawnSpec{"folchr_m2_route": {batchUnit(sp.EnemyID, 28, 6)}, "folchr_fearpj_route": {batchUnit("enemy_10128_fearpj", 18, 1)}}
	e := ctx.spawnBossUnit(sp, [2]float64{})
	mob := ctx.spawnBossUnit(batchUnit("mob", 1, 1), [2]float64{})
	leader := ctx.spawnBossUnit(batchUnit("leader", 1, 2), [2]float64{})
	leader.spec.LevelType = "BOSS"
	ally := &operator{hp: 100, sim: ctx}
	*ctx.ops = []*operator{ally}
	e.takeTyped(1e5, "TRUE", nil, false)
	if ally.alive() || mob.alive() || !leader.alive() || !ctx.bossReleased {
		t.Fatal("transition sweep")
	}
	hook := act3MainBattleHook{}
	hook.TickEnemies(ctx, .99, .99)
	cs, _ := getCtxActState[act3MainCtxState](ctx, act3MainID)
	if e.position[0] != 28 || !cs.BasePolluted[[2]int{15, 0}] || cs.BasePolluted[[2]int{14, 0}] {
		t.Fatal("route and pollution")
	}
	hook.TickEnemies(ctx, .01, 1)
	hook.TickEnemies(ctx, 14.99, 15.99)
	if len(*ctx.enemies) != 3 {
		t.Fatal("early fear")
	}
	hook.TickEnemies(ctx, .01, 16)
	hook.TickEnemies(ctx, 30, 46)
	if len(*ctx.enemies) != 5 {
		t.Fatal("fear cadence", len(*ctx.enemies))
	}
}

func TestBatch1Snake(t *testing.T) {
	ctx := batchBattle(act4MainID, act4MainMechConfig{Enabled: true})
	e := ctx.spawnBossUnit(batchUnit("enemy_1593_musnake", 2, 2), [2]float64{})
	st, _ := getEnemyActState[act4MainEnemyState](e, act4MainID)
	hook := act4MainBattleHook{}
	click := func() bool { return dispatchActivityDeviceSkillUse(ctx, [2]int{2, 2}, 0) }
	for i := 0; i < 10; i++ {
		if !click() {
			t.Fatal("normal")
		}
	}
	e.takeTyped(2000, "TRUE", nil, false)
	hook.TickEnemies(ctx, .1, .1)
	for i := 0; i < 9; i++ {
		click()
	}
	if !e.invincible || !st.StepKillActive || e.takeTyped(1e5, "TRUE", nil, false) > 0 {
		t.Fatal("phase bypass")
	}
	click()
	if e.invincible || e.hp != 7500 || !e.isDowned() {
		t.Fatal("injured", e.hp)
	}
	e.takeTyped(1e5, "TRUE", nil, false)
	hook.TickEnemies(ctx, .49, 1)
	if click() || !e.invincible || e.hp != 1 {
		t.Fatal("floor")
	}
	hook.TickEnemies(ctx, .01, 1.01)
	for i := 0; i < 14; i++ {
		click()
	}
	if !e.alive() || ctx.skipBossWave {
		t.Fatal("premature shatter")
	}
	click()
	if e.alive() || !ctx.skipBossWave {
		t.Fatal("shatter")
	}
}

func TestBatch1Pilot(t *testing.T) {
	ctx := batchBattle(act53ID, act53MechConfig{Enabled: true, Width: 10})
	sp := batchUnit("enemy_1595_agbmes", 1, 1)
	sp.BossBranches = map[string][]SpawnSpec{"agbmes_branch": {batchUnit("enemy_10231_agpack", 1, 1)}, "enemy_1597_agbbms": {batchUnit("enemy_1597_agbbms", 0, 1)}}
	e := ctx.spawnBossUnit(sp, [2]float64{})
	st, _ := getEnemyActState[act53EnemyState](e, act53ID)
	src := &operator{hp: 1000, sim: ctx}
	*ctx.ops = []*operator{src}
	hook := act53BattleHook{}
	tick := func(dt float64) { *ctx.time += dt; hook.TickEnemies(ctx, dt, *ctx.time) }
	tick(40)
	if !e.spec.IsFlying || !e.spec.Unblockable {
		t.Fatal("hover")
	}
	tick(30)
	tick(1)
	if e.spec.IsFlying || st.mode != pilotParalysis {
		t.Fatal("paralysis")
	}
	tick(8.7)
	e.takeTyped(1e5, "TRUE", src, false)
	tick(1.86)
	if ctx.bossReleased || !st.BossReborn {
		t.Fatal("early rebirth")
	}
	tick(.01)
	if math.Abs(e.hp-100) > 1e-6 || !ctx.bossReleased || st.mode != pilotRecovery || len(*ctx.enemies) != 3 {
		t.Fatal("recovery", e.hp)
	}
	tick(10.7)
	tick(.3)
	if st.CarryStacks != 1 || e.invincible {
		t.Fatal("swallow")
	}
	tick(9)
	if len(*ctx.enemies) != 4 || st.bombardTimer != 15 {
		t.Fatal("bombard")
	}
	tick(15)
	if len(*ctx.enemies) != 5 {
		t.Fatal("bombard cadence")
	}
	tick(16)
	tick(30)
	tick(1)
	for i := 0; i < 4; i++ {
		e.takeTyped(1, "TRUE", src, false)
	}
	if src.ensureProbRNG().draws != 0 {
		t.Fatal("inactive letter drop consumed RNG")
	}
	e.takeTyped(1, "TRUE", src, false)
	if src.probRNG.draws != 2 {
		t.Fatal("drop needs one draw per coordinate")
	}
	if st.CarryStacks != 0 || (*ctx.enemies)[len(*ctx.enemies)-1].spec.EnemyID != "enemy_10231_agpack" {
		t.Fatal("drop", st.mode, st.CarryStacks)
	}
}

func TestBatch1Witch(t *testing.T) {
	ctx := batchBattle("test", nil)
	sp := batchUnit(act56EnemyDctwch, 0, 0)
	sp.BossBranches = map[string][]SpawnSpec{"dctwch_p2_route": {batchUnit(sp.EnemyID, 3, 0), batchUnit(sp.EnemyID, 6, 0)}}
	e := ctx.spawnBossUnit(sp, [2]float64{})
	e.takeTyped(1e5, "TRUE", nil, false)
	if !e.invincible || !e.alive() || e.offMap {
		t.Fatal("rebirth")
	}
	ctx.tickAct56Enemies(1, 1)
	if !e.offMap || e.hp != sp.HP {
		t.Fatal("disappear")
	}
	ctx.tickAct56Enemies(7.99, 8.99)
	if !e.offMap {
		t.Fatal("early reveal")
	}
	ctx.tickAct56Enemies(.01, 9)
	if e.offMap || e.invincible || e.position[0] != 3 {
		t.Fatal("P2")
	}
	e.legIndex = len(e.spec.Legs)
	resolve(*ctx.enemies, new(float64), ctx.life, 9, ctx.verdict)
	ctx.tickAct56Enemies(2.99, 11.99)
	if !e.offMap || e.leaked {
		t.Fatal("switch")
	}
	ctx.tickAct56Enemies(.01, 12)
	if e.offMap || e.position[0] != 6 {
		t.Fatal("next route")
	}
	ctx.tickAct56Enemies(296.99, 308.99)
	if *ctx.life != 3 {
		t.Fatal("early doom")
	}
	ctx.tickAct56Enemies(.01, 309)
	if *ctx.life != -97 || e.alive() || !e.offMap {
		t.Fatal("Doom")
	}
}

func TestBatch1Production(t *testing.T) {
	for _, stage := range []struct{ dir, id, boss, branch string }{
		{"obt/hard", "hard_14-04", "enemy_1554_lrtsia", ""},
		{"obt/hard", "hard_14-03", "enemy_1553_lrdead_2", "enemy_1553_lrdead"},
		{"obt/main", "main_14-16", "enemy_1553_lrdead_2", "enemy_1553_lrdead"},
		{"obt/main", "main_17-17", "enemy_1591_mutwin", "boss"},
		{"obt/main", "main_16-15", "enemy_1572_folchr", "folchr_m2_route"},
		{"activities/act53side", "act53side_09", "enemy_1595_agbmes", "agbmes_branch"},
		{"activities/act56side", "act56side_08", act56EnemyDctwch, "dctwch_p2_route"},
	} {
		t.Run(stage.id, func(t *testing.T) {
			path := filepath.Join(os.Getenv("RIOS_DATA"), "map.ark-nights.com", "levels", stage.dir, "level_"+stage.id+".json")
			out, err := BuildSpecFull(stage.id, path, BuildSpecQuery{Difficulty: "NORMAL", MaxTime: 50})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(out.Spec)
			if err != nil {
				t.Fatal(err)
			}
			var spec Spec
			if err = json.Unmarshal(raw, &spec); err != nil {
				t.Fatal(err)
			}
			activity := map[string]string{"enemy_1554_lrtsia": act1MainID, "enemy_1553_lrdead_2": act1MainID, "enemy_1572_folchr": act3MainID, "enemy_1591_mutwin": act4MainID, "enemy_1595_agbmes": act53ID}
			if key := activity[stage.boss]; key != "" && len(spec.MechConfig[key]) == 0 {
				t.Fatal("missing activity", key)
			}
			found := false
			for _, sp := range spec.Spawns {
				if sp.EnemyID == stage.boss {
					found = true
					if stage.branch != "" && len(sp.BossBranches[stage.branch]) == 0 {
						t.Fatal("missing branch")
					}
				}
			}
			if !found {
				t.Fatal("boss absent")
			}
			if stage.id == "main_17-17" {
				var inc *mechanisms.IncompleteError
				if v, err := runSim(&spec); v != nil || !errors.As(err, &inc) || len(inc.Placeholders) == 0 || inc.Placeholders[0].SourceID != "enemy_10207_mubrut_2" {
					t.Fatalf("expected mubrut gate, got %v", err)
				}
			} else if _, err = runSim(&spec); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBatch1IncompleteWitch(t *testing.T) {
	sp := batchUnit(act56EnemyDctwch, 0, 0)
	sp.RawSources = []EnemyRawSource{{Raw: json.RawMessage(`{}`)}}
	if _, err := runSim(&Spec{Spawns: []SpawnSpec{sp}, FPS: 30, Life: 3}); err == nil {
		t.Fatal("missing Reborn/Doom data must block verdict")
	}
}

func TestBatch1SnakeWaveSkip(t *testing.T) {
	ctx := batchBattle(act4MainID, act4MainMechConfig{Enabled: true})
	spec := ctx.spec
	spec.FPS = 30
	spec.MaxTime = 6
	spec.SpeedScale = 1
	spec.CostInit = 99
	spec.CostMax = 99
	spec.CostTime = 1
	sp := batchUnit("enemy_1593_musnake", 1, 1)
	later := batchUnit("later", 1, 1)
	later.Time = 5
	spec.Spawns = []SpawnSpec{sp, later}
	spec.Operators = []OperatorSpec{{Name: "DPS", CharID: "char_test", Cell: [2]int{0, 1}, Range: [][2]int{{1, 1}}, MaxHP: 10000, ATK: 20000, AttackInterval: 1, DamageType: "TRUE"}}
	spec.Deploys = []DeploySpec{{Index: 0, CharID: "char_test"}}
	for i := 0; i < 15; i++ {
		spec.SkillUses = append(spec.SkillUses, SkillUseSpec{Time: 3, Kind: "device", Cell: [2]int{1, 1}})
	}
	v, err := runSim(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Won || v.SpawnsPlaced != 1 || v.Kills != 1 || v.Elapsed < 3 {
		t.Fatalf("skip won=%v spawns=%d kills=%d time=%f", v.Won, v.SpawnsPlaced, v.Kills, v.Elapsed)
	}
}

func TestBatch1TheresaP3(t *testing.T) {
	ctx := batchBattle(act1MainID, act1MainMechConfig{Enabled: true, CocoonTiles: [][2]int{{1, 0}, {2, 0}, {3, 0}}})
	e := ctx.spawnBossUnit(batchUnit("enemy_1554_lrtsia", 4, 1), [2]float64{})
	act1MainSpawnCocoon(ctx, [2]float64{})
	hook := act1MainBattleHook{}
	e.takeTyped(1e6, "TRUE", nil, false)
	hook.TickEnemies(ctx, 10, 10)
	e.takeTyped(1e6, "TRUE", nil, false)
	hook.TickEnemies(ctx, 5, 15)
	if len(*ctx.enemies) != 3 {
		t.Fatal("missing immediate cast")
	}
	hook.TickEnemies(ctx, 7.99, 22.99)
	if len(*ctx.enemies) != 3 {
		t.Fatal("early second cast")
	}
	hook.TickEnemies(ctx, .01, 23)
	if len(*ctx.enemies) != 4 {
		t.Fatal("missing second cast")
	}
}
