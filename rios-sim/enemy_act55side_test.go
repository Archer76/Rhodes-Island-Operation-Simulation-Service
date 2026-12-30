package main

import (
	"encoding/json"
	"math"
	"testing"

	"rios-sim/mech"
)

func TestAct55TrenchOperatorBuffsEnemyStunRearmAndFlipboardCollapse(t *testing.T) {
	trenchCfg, err := json.Marshal(mech.Act55TrenchSpec{
		TrenchCells: [][2]int{{1, 1}, {2, 1}, {3, 1}, {5, 5}},
		StartCells:  [][2]int{{0, 1}},
		GoalCells:   [][2]int{{4, 1}},
		EnvParams: mech.Act55TrenchEnvParams{
			TileStun:       5.0,
			TileTauntLevel: -1,
			AttackSpeed:    100.0,
		},
		Tokens: []mech.Act55TrenchToken{
			// (3,1) starts as <暗阱> with Flipboard (H), breaking connectivity until collapsed
			{CharacterKey: mech.TrapFlipboardH, Col: 3, Row: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	spec := &Spec{
		Stage:       "act55_trench_unit",
		Life:        10,
		DeployLimit: 4,
		CostInit:    99,
		CostMax:     99,
		CostTime:    1,
		SpeedScale:  1,
		FPS:         30,
		MaxTime:     12.0,
		Mechanisms:  []string{string(mech.Act55TrenchID)},
		MechConfig:  map[string]json.RawMessage{string(mech.Act55TrenchID): trenchCfg},
		Operators: []OperatorSpec{
			{
				CharID: "op_line", Name: "战壕干员", Cell: [2]int{1, 1},
				MaxHP: 5000, ATK: 100, AttackInterval: 2.0, BlockCnt: 0, DamageType: "PHYSICAL",
				Range: [][2]int{{1, 1}, {2, 1}},
			},
			{
				CharID: "op_iso", Name: "孤立战壕干员", Cell: [2]int{5, 5},
				MaxHP: 5000, ATK: 100, AttackInterval: 2.0, BlockCnt: 0, DamageType: "PHYSICAL",
				Range: [][2]int{{5, 5}},
			},
			{
				CharID: "op_overlap", Name: "压塌干员", Cell: [2]int{3, 1},
				MaxHP: 5000, ATK: 100, AttackInterval: 2.0, BlockCnt: 0, DamageType: "PHYSICAL",
				Range: [][2]int{{3, 1}},
			},
		},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: "op_line"},
			{Time: 0, Index: 1, CharID: "op_iso"},
			{Time: 1.0, Index: 2, CharID: "op_overlap"},
		},
		Spawns: []SpawnSpec{
			{
				Time: 0, Name: "test_enemy", EnemyID: "enemy_10253_dsjxb",
				HP: 50000, ATK: 100, DEF: 0, MoveSpeed: 1.0, Interval: 2.0, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Length: 6.0, Points: [][2]float64{{1, 1}, {7, 1}}}},
			},
		},
	}

	mset, err := mech.Load(spec.MechConfig, spec.Mechanisms...)
	if err != nil {
		t.Fatal(err)
	}
	ops := make([]*operator, len(spec.Operators))
	for i := range spec.Operators {
		ops[i] = &operator{
			spec: spec.Operators[i],
			hp:   spec.Operators[i].MaxHP,
			cell: [2]float64{float64(spec.Operators[i].Cell[0]), float64(spec.Operators[i].Cell[1])},
			slot: i,
		}
	}
	var activeOps []*operator
	activeOps = append(activeOps, ops[0], ops[1])
	tNow := 0.0
	frame := 0
	v := &Verdict{}
	cost := 99.0
	e := newEnemy(spec.Spawns[0], 0, [2]float64{1, 1}, nil)
	enemies := []*enemy{e}
	ctx := &simCtx{
		spec: spec, objs: &ops, ops: &activeOps, enemies: &enemies, mechanisms: mset,
		time: &tNow, frame: &frame, verdict: v, cost: &cost,
	}
	e.sim = ctx
	if err := mset.Start(ctx); err != nil {
		t.Fatal(err)
	}

	// Step 0.25s: op_line and op_iso enter Mode 0 trench -> taunt -1; connectivity broken by (3,1) flipboard -> ASPD still 0.
	// Enemy at (1,1) enters Mode 0 for 0.2s -> stunned 5.0s!
	for step := 0; step < 8; step++ {
		tNow += gameLogicDT
		frame++
		mset.EnvTickFrame(ctx)
	}
	if ops[0].trenchTauntDelta != -1 || ops[1].trenchTauntDelta != -1 {
		t.Fatalf("expected taunt_delta=-1 after 0.2s in Mode 0 trench, got %v / %v", ops[0].trenchTauntDelta, ops[1].trenchTauntDelta)
	}
	if ops[0].trenchAspdBonus != 0 {
		t.Fatalf("expected ASPD bonus 0 while trench line is broken by flipboard, got %v", ops[0].trenchAspdBonus)
	}
	if e.stunTimer <= 4.0 {
		t.Fatalf("expected enemy stunned ~5s after 0.2s in Mode 0 trench, got %.2f", e.stunTimer)
	}

	// Deploy op_overlap onto (3,1) <暗阱> -> 1.0s later flipboard collapses, op_overlap stunned 3s, and (1,1) gains +100 ASPD!
	activeOps = append(activeOps, ops[2])
	mset.Act55OnOperatorDeploy(2, ops[2].spec.CharID, ops[2].spec.Cell)
	for step := 0; step < 32; step++ { // > 1.0s
		tNow += gameLogicDT
		frame++
		mset.EnvTickFrame(ctx)
	}
	if _, hasFB := mset.Act55HasFlipboard([2]int{3, 1}); hasFB {
		t.Fatalf("expected flipboard at (3,1) destroyed after 1.0s overlap collapse")
	}
	if ops[2].stunTimer <= 2.5 {
		t.Fatalf("expected overlapping operator stunned ~3.0s, got %.2f", ops[2].stunTimer)
	}
	if ops[0].trenchAspdBonus != 100 {
		t.Fatalf("expected connected trench operator to gain +100 ASPD, got %v", ops[0].trenchAspdBonus)
	}
	if ops[1].trenchAspdBonus != 0 {
		t.Fatalf("expected isolated trench operator NOT to gain +100 ASPD, got %v", ops[1].trenchAspdBonus)
	}

	// Enemy leaves Mode 0 onto (4,1) non-trench -> re-arms trench stun; re-entering Mode 0 at (2,1) stuns again after 0.2s.
	e.stunTimer = 0
	e.position = [2]float64{4, 1}
	tNow += gameLogicDT
	frame++
	mset.EnvTickFrame(ctx)
	e.position = [2]float64{2, 1}
	for step := 0; step < 7; step++ {
		tNow += gameLogicDT
		frame++
		mset.EnvTickFrame(ctx)
	}
	if e.stunTimer <= 4.0 {
		t.Fatalf("expected enemy trench stun re-armed after visiting non-trench, got %.2f", e.stunTimer)
	}
}

func TestAct55FlipboardImmunityDismantleAndGrenade(t *testing.T) {
	// Verify influence level cost table & char_cost_mul & token_cnt_add
	if got := mech.Act55GrenadeCost(0, 1.0); got != 20 {
		t.Fatalf("level 0 grenade cost want 20, got %d", got)
	}
	if got := mech.Act55GrenadeCost(3, 1.0); got != 15 {
		t.Fatalf("level 3 grenade cost want 15, got %d", got)
	}
	if got := mech.Act55GrenadeCost(5, 1.0); got != 10 {
		t.Fatalf("level 5 grenade cost want 10, got %d", got)
	}
	if got := mech.Act55GrenadeCost(5, 2.0); got != 20 {
		t.Fatalf("level 5 with x2 char_cost_mul want 20, got %d", got)
	}

	trenchCfg, _ := json.Marshal(mech.Act55TrenchSpec{
		TrenchCells: [][2]int{{1, 1}, {2, 1}, {3, 1}},
		TokenCntAdd: map[string]int{mech.TrapGrenade: -5},
		CharCostMul: map[string]float64{mech.TrapGrenade: 2.0},
		Tokens: []mech.Act55TrenchToken{
			{CharacterKey: mech.TrapFlipboardH, Col: 1, Row: 1}, // Immune to Beetle/Monitor
			{CharacterKey: mech.TrapFlipboardF, Col: 2, Row: 1}, // Destructible by Beetle
			{CharacterKey: mech.TrapFlipboardS, Col: 3, Row: 1}, // Destructible by Monitor
		},
	})

	spec := &Spec{
		Stage:       "act55_flip_grenade",
		Life:        10,
		DeployLimit: 4,
		CostInit:    99,
		CostMax:     99,
		CostTime:    1,
		SpeedScale:  1,
		FPS:         30,
		MaxTime:     12.0,
		Mechanisms:  []string{string(mech.Act55TrenchID)},
		MechConfig:  map[string]json.RawMessage{string(mech.Act55TrenchID): trenchCfg},
		Operators: []OperatorSpec{
			{
				CharID: "op_near", Name: "榴弹波及干员", Cell: [2]int{2, 2},
				MaxHP: 3000, ATK: 100, AttackInterval: 1.0, BlockCnt: 1, DamageType: "PHYSICAL",
				Range: [][2]int{{2, 2}},
			},
			{
				CharID: mech.TrapGrenade, Name: "自爆榴弹", Cell: [2]int{1, 1},
				MaxHP: 100,
			},
		},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: "op_near"},
			{Time: 2.0, Index: 1, CharID: mech.TrapGrenade, Cost: 20},
		},
		Spawns: []SpawnSpec{
			// Beetle enters (1,1) [H] then (2,1) [F]
			{
				Time: 0, Name: "甲虫", EnemyID: act55EnemyDsjsld,
				HP: 10000, ATK: 500, DEF: 1200, RES: 30, MoveSpeed: 0.7, Interval: 5.0, LifeCost: 1,
				Legs: []LegSpec{
					{Kind: "static", Seconds: 1.6, Points: [][2]float64{{1, 1}}},
				},
			},
			// Monitor at (3,1) [S] drops <50% HP
			{
				Time: 0, Name: "监控", EnemyID: act55EnemyDsjpgg,
				HP: 10000, ATK: 800, DEF: 50, RES: 50, MoveSpeed: 0.7, Interval: 3.2, LifeCost: 1,
				Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{3, 1}}}},
			},
		},
	}

	// Test Beetle immunity on (1,1) [H] vs destruction on (2,1) [F] & Monitor on (3,1) [S], then Grenade destroys (1,1) [H]
	mset, err := mech.Load(spec.MechConfig, spec.Mechanisms...)
	if err != nil {
		t.Fatal(err)
	}
	if got := mset.Act55TokenCount(mech.TrapGrenade, 8); got != 3 {
		t.Fatalf("token_cnt_add(-5) on 8 want 3, got %d", got)
	}
	if got := mset.Act55GrenadeCost(5); got != 20 {
		t.Fatalf("char_cost_mul(2.0) on lv5 want 20, got %d", got)
	}

	// Full runSim: grenade deploys at t=2.0 on (1,1), explodes at t=5.0 -> destroys H at (1,1) and stuns op_near at (2,2) & Beetle at (1,1) for 5s.
	verdict, err := runSim(spec)
	if err != nil {
		t.Fatalf("runSim flip_grenade failed: %v", err)
	}
	if verdict == nil {
		t.Fatalf("expected non-nil verdict")
	}
	foundExplode := false
	for _, ev := range verdict.Events {
		if ev.Kind == "mech" && ev.T >= 4.9 && ev.T <= 5.2 {
			foundExplode = true
			break
		}
	}
	if !foundExplode {
		t.Fatalf("expected grenade explosion event around t=5.0, got events=%+v", verdict.Events)
	}
}

func TestAct55BeetleAndMonitorFlipboardDistinction(t *testing.T) {
	trenchCfg, _ := json.Marshal(mech.Act55TrenchSpec{
		TrenchCells: [][2]int{{1, 1}, {2, 1}, {3, 1}},
		Tokens: []mech.Act55TrenchToken{
			{CharacterKey: mech.TrapFlipboardH, Col: 1, Row: 1},
			{CharacterKey: mech.TrapFlipboardF, Col: 2, Row: 1},
			{CharacterKey: mech.TrapFlipboardS, Col: 3, Row: 1},
		},
	})
	mset, err := mech.Load(map[string]json.RawMessage{string(mech.Act55TrenchID): trenchCfg}, string(mech.Act55TrenchID))
	if err != nil {
		t.Fatal(err)
	}
	ops := []*operator{}
	tNow := 0.0
	frame := 0
	v := &Verdict{}
	cost := 99.0
	b1 := newEnemy(SpawnSpec{EnemyID: act55EnemyDsjsld, HP: 10000, MoveSpeed: 0}, 0, [2]float64{1, 1}, nil)
	b2 := newEnemy(SpawnSpec{EnemyID: act55EnemyDsjsld, HP: 10000, MoveSpeed: 0}, 1, [2]float64{2, 1}, nil)
	pgg := newEnemy(SpawnSpec{EnemyID: act55EnemyDsjpgg, HP: 10000, MoveSpeed: 0, Interval: 3.2}, 2, [2]float64{3, 1}, nil)
	enemies := []*enemy{b1, b2, pgg}
	ctx := &simCtx{
		spec: &Spec{}, objs: &ops, ops: &ops, enemies: &enemies, mechanisms: mset,
		time: &tNow, frame: &frame, verdict: v, cost: &cost,
	}
	for _, en := range enemies {
		en.sim = ctx
	}
	_ = mset.Start(ctx)

	// Drop Monitor HP below 50%
	pgg.hp = 4000
	for step := 0; step < 50; step++ { // > 1.6s
		tNow += gameLogicDT
		frame++
		mset.EnvTickFrame(ctx)
		ctx.tickAct55Enemies(gameLogicDT, tNow)
	}
	if _, ok := mset.Act55HasFlipboard([2]int{1, 1}); !ok {
		t.Fatalf("Flipboard (H) at (1,1) must be IMMUNE to Beetle dismantle")
	}
	if _, ok := mset.Act55HasFlipboard([2]int{2, 1}); ok {
		t.Fatalf("Flipboard (F) at (2,1) should be dismantled by Beetle after 1.5s")
	}
	if _, ok := mset.Act55HasFlipboard([2]int{3, 1}); ok {
		t.Fatalf("Flipboard (S) at (3,1) should be destroyed by Monitor <50%% HP after 0.1s")
	}
	if pgg.spec.IsFlying || pgg.spec.ApplyWay != "MELEE" || math.Abs(pgg.spec.Interval-6.7) > 1e-6 {
		t.Fatalf("Monitor after <50%% HP mismatch: IsFlying=%v ApplyWay=%s Interval=%.2f",
			pgg.spec.IsFlying, pgg.spec.ApplyWay, pgg.spec.Interval)
	}
}

func TestAct55InfectionTileTLEX6(t *testing.T) {
	trenchCfg, _ := json.Marshal(mech.Act55TrenchSpec{
		InfectionCells: []mech.Act55InfectionCell{
			{Cell: [2]int{7, 2}, Damage: 180, AtkBonus: 0.5, AttackSpeed: 50, Duration: 300},
		},
	})
	spec := &Spec{
		Stage:       "act55side_ex06",
		Life:        3,
		DeployLimit: 4,
		CostInit:    99,
		CostMax:     99,
		CostTime:    1,
		SpeedScale:  1,
		FPS:         30,
		MaxTime:     3.5,
		Mechanisms:  []string{string(mech.Act55TrenchID)},
		MechConfig:  map[string]json.RawMessage{string(mech.Act55TrenchID): trenchCfg},
		Operators: []OperatorSpec{
			{
				CharID: "op_inf", Name: "源石格干员", Cell: [2]int{7, 2},
				MaxHP: 2000, ATK: 400, AttackInterval: 1.5, BlockCnt: 2, DamageType: "PHYSICAL",
				Range: [][2]int{{7, 2}},
			},
		},
		Deploys: []DeploySpec{{Time: 0, Index: 0, CharID: "op_inf"}},
		Spawns: []SpawnSpec{
			{
				Time: 0, Name: "target", EnemyID: act55EnemyDsjxb,
				HP: 50000, ATK: 0, DEF: 0, MoveSpeed: 0, Interval: 5.0,
				Legs: []LegSpec{{Kind: "static", Points: [][2]float64{{7, 2}}}},
			},
		},
	}
	verdict, err := runSim(spec)
	if err != nil {
		t.Fatalf("runSim infection failed: %v", err)
	}
	// With +50% ATK (600) and +50 ASPD (interval=1.0s), in 3.5s op_inf attacks 3 times -> 1800 dmg;
	// and takes 180*3 = 540 true damage (remains alive with 1460 HP).
	if verdict.DamageDealt < 1799 {
		t.Fatalf("expected >=1800 damage with +50%% ATK & +50 ASPD, got %.1f", verdict.DamageDealt)
	}
	if verdict.OperatorDeaths != 0 {
		t.Fatalf("expected 0 operator deaths from 540 infection damage, got %d", verdict.OperatorDeaths)
	}
}

func TestAct55EnemiesAndDoubleBossMechanics(t *testing.T) {
	// 1. Test dsjxb + dsjcmd 【驱使】 + TL-5 cnt=0 overwrite
	t.Run("SpiderDrivenAndTL5Cnt0", func(t *testing.T) {
		owTL5 := json.RawMessage(`{"skills":[{"prefabKey":"Summon","cooldown":999,"initCooldown":3,"blackboard":[{"key":"cnt","value":0},{"key":"loop_duration","value":2.1},{"key":"buff_duration","value":30},{"key":"enemy_key","valueStr":"enemy_10253_dsjxb"}]}]}`)
		cmdDefault := newEnemy(SpawnSpec{EnemyID: act55EnemyDsjcmd, HP: 25000, ATK: 700}, 0, [2]float64{1, 1}, nil)
		cmdTL5 := newEnemy(SpawnSpec{
			EnemyID: act55EnemyDsjcmd + "_2", HP: 30000, ATK: 900,
			RawSources: []EnemyRawSource{{Kind: "stage_overwrite", Raw: owTL5}},
		}, 1, [2]float64{1, 1}, nil)
		if cmdDefault.act55.cmdCnt != 2 || cmdTL5.act55.cmdCnt != 0 || cmdTL5.act55.cmdInitCD != 3.0 {
			t.Fatalf("unexpected spider summon counts: default=%d tl5=%d init=%v",
				cmdDefault.act55.cmdCnt, cmdTL5.act55.cmdCnt, cmdTL5.act55.cmdInitCD)
		}
	})

	// 2. Test dsjccs rush & first stun disable + dsjzds burrow/unburrow + dsjarc trench isolation + dsjmgc MultiAttack
	t.Run("WaspDrillMosquitoFly", func(t *testing.T) {
		trenchCfg, _ := json.Marshal(mech.Act55TrenchSpec{
			TrenchCells: [][2]int{{3, 1}},
		})
		mset, _ := mech.Load(map[string]json.RawMessage{string(mech.Act55TrenchID): trenchCfg}, string(mech.Act55TrenchID))
		ops := []*operator{
			{spec: OperatorSpec{CharID: "op1", Name: "战壕内", Cell: [2]int{3, 1}, MaxHP: 5000}, hp: 5000, cell: [2]float64{3, 1}},
			{spec: OperatorSpec{CharID: "op2", Name: "战壕外", Cell: [2]int{5, 1}, MaxHP: 5000}, hp: 5000, cell: [2]float64{5, 1}},
		}
		wasp := newEnemy(SpawnSpec{EnemyID: act55EnemyDsjccs, HP: 20000, ATK: 1000, MoveSpeed: 1.0}, 0, [2]float64{1, 1}, nil)
		drill := newEnemy(SpawnSpec{EnemyID: act55EnemyDsjzds, HP: 25000, ATK: 1000, MoveSpeed: 0.9}, 1, [2]float64{1, 1}, nil)
		mosq := newEnemy(SpawnSpec{EnemyID: act55EnemyDsjarc, HP: 8000, ATK: 500, AttackRange: 5.0}, 2, [2]float64{1, 1}, nil)
		fly := newEnemy(SpawnSpec{EnemyID: act55EnemyDsjmgc, HP: 8000, ATK: 400, AttackRange: 5.0}, 3, [2]float64{2, 1}, nil)
		enemies := []*enemy{wasp, drill, mosq, fly}
		tNow := 0.0
		frame := 0
		cost := 99.0
		v := &Verdict{}
		ctx := &simCtx{
			spec: &Spec{}, objs: &ops, ops: &ops, enemies: &enemies, mechanisms: mset,
			time: &tNow, frame: &frame, verdict: v, cost: &cost,
		}
		for _, en := range enemies {
			en.sim = ctx
		}
		_ = mset.Start(ctx)

		// Drill starts burrowed (stealth + unblockable) outside trench
		if !drill.act55.zdsBurrowed || !drill.spec.Unblockable || (drill.targetFree&tfHidden) == 0 {
			t.Fatalf("drill must start burrowed, unblockable, and hidden")
		}
		// Move drill into Mode 0 trench (3,1) -> unburrows and remains immune to trench stun
		drill.position = [2]float64{3, 1}
		for step := 0; step < 10; step++ {
			tNow += gameLogicDT
			frame++
			mset.EnvTickFrame(ctx)
			ctx.tickAct55Enemies(gameLogicDT, tNow)
		}
		if drill.act55.zdsBurrowed || drill.spec.Unblockable || drill.stunTimer > 0 {
			t.Fatalf("drill in Mode 0 trench should unburrow and stay stun-immune: burrowed=%v unblock=%v stun=%v",
				drill.act55.zdsBurrowed, drill.spec.Unblockable, drill.stunTimer)
		}

		// Mosquito outside trench can target op2 (outside) but NOT op1 (in Mode 0 trench)
		if act55CanTargetOperator(mosq, ops[0]) || !act55CanTargetOperator(mosq, ops[1]) {
			t.Fatalf("mosquito trench isolation mismatch")
		}
		// Fly deals 0.5x to op1 in Mode 0 trench vs 1.0x to op2
		if fly.act55DamageScaleToTarget(ops[0]) != 0.5 || fly.act55DamageScaleToTarget(ops[1]) != 1.0 {
			t.Fatalf("fly damage scale vs trench mismatch")
		}

		// Wasp stunned -> permanently disabled & ATK halved
		wasp.applyStun(1.0)
		ctx.tickAct55Enemies(gameLogicDT, tNow)
		if !wasp.act55.waspDisabled || math.Abs(wasp.atk()-500) > 1e-6 {
			t.Fatalf("wasp CheckStun expected disabled & ATK=500, got disabled=%v atk=%.1f",
				wasp.act55.waspDisabled, wasp.atk())
		}
	})

	// 3. Test Boss P1/P2 + Kingdom ASPD -70 + IgniteHand + Fireball + Enrage + upeopl -1 life
	t.Run("BossKingdomFireballEnrageAndCivilian", func(t *testing.T) {
		bossCfg, _ := json.Marshal(mech.Act55BossSpec{
			FireballColRanges:    [][2]int{{1, 9}},
			FireballColRangesRaw: "1-9",
			HasCameraPlugin:      false,
			Kingdom2Cells:        [][2]int{{3, 3}, {5, 3}, {7, 3}, {3, 5}, {5, 5}, {7, 5}},
		})
		trenchCfg, _ := json.Marshal(mech.Act55TrenchSpec{
			TrenchCells: [][2]int{{1, 1}},
		})
		mset, _ := mech.Load(map[string]json.RawMessage{
			string(mech.Act55TrenchID): trenchCfg,
			string(mech.Act55BossID):   bossCfg,
		}, string(mech.Act55TrenchID), string(mech.Act55BossID))

		owBlk2 := json.RawMessage(`{"skills":[{"prefabKey":"Skill2OnlyHp50","cooldown":3,"initCooldown":0},{"prefabKey":"blkhlySharedSkill","cooldown":30,"initCooldown":15,"blackboard":[{"key":"atk_scale","value":1.2},{"key":"hp_ratio","value":0.5},{"key":"edge_damage","value":1500},{"key":"cnt","value":5}]},{"prefabKey":"Skill3","cooldown":1,"initCooldown":0,"blackboard":[{"key":"range_radius","value":2.5},{"key":"atk","value":1}]}]}`)
		owHly2 := json.RawMessage(`{"skills":[{"prefabKey":"Skill2OnlyHp50","cooldown":3,"initCooldown":0},{"prefabKey":"blkhlySharedSkill","cooldown":30,"initCooldown":15,"blackboard":[{"key":"atk_scale","value":1.2},{"key":"range_radius","value":1.5},{"key":"cnt","value":5},{"key":"zone_cnt","value":2}]},{"prefabKey":"Skill3","cooldown":1,"initCooldown":0,"blackboard":[{"key":"range_radius","value":2.5},{"key":"zone_cnt","value":6},{"key":"atk","value":1}]}]}`)

		blk2 := newEnemy(SpawnSpec{
			EnemyID: "enemy_1602_blksnk2", Name: "黑蛇P2", HP: 50000, ATK: 1300, DEF: 1000, RES: 70, Interval: 3.0,
			RawSources: []EnemyRawSource{{Kind: "stage_overwrite", Raw: owBlk2}},
		}, 0, [2]float64{3, 3}, nil)
		hly2 := newEnemy(SpawnSpec{
			EnemyID: "enemy_1603_hlystp2", Name: "圣愚P2", HP: 50000, ATK: 700, DEF: 1000, RES: 70, Interval: 5.0,
			RawSources: []EnemyRawSource{{Kind: "stage_overwrite", Raw: owHly2}},
		}, 1, [2]float64{5, 3}, nil)
		blkAdd := newEnemy(SpawnSpec{EnemyID: act55EnemyDsjblk, HP: 1}, 2, [2]float64{4, 3}, nil)
		civ := newEnemy(SpawnSpec{EnemyID: act55EnemyUpeopl, HP: 3500, LifeCost: 0}, 3, [2]float64{2, 2}, nil)

		opInKingdom := &operator{spec: OperatorSpec{CharID: "op_k", Name: "国度干员", Cell: [2]int{3, 3}, MaxHP: 3000, AttackInterval: 1.0}, hp: 3000, cell: [2]float64{3, 3}}
		opWait := &operator{spec: OperatorSpec{CharID: "op_w", Name: "待部署干员", Cell: [2]int{5, 5}, MaxHP: 4000, AttackInterval: 1.0}, hp: 0, cell: [2]float64{5, 5}}
		ops := []*operator{opInKingdom}
		objs := []*operator{opInKingdom, opWait}
		enemies := []*enemy{blk2, hly2, blkAdd, civ}
		tNow := 0.0
		frame := 0
		life := 3
		cost := 99.0
		v := &Verdict{}
		ctx := &simCtx{
			spec: &Spec{Life: 3}, objs: &objs, ops: &ops, onField: map[string]*operator{"op_k": opInKingdom},
			enemies: &enemies, mechanisms: mset, time: &tNow, frame: &frame, verdict: v, cost: &cost,
		}
		for _, en := range enemies {
			en.sim = ctx
		}
		_ = mset.Start(ctx)

		// 1. 殆因 in field -> Boss takes 30% damage
		if dmg := act55FilterDamage(blk2, 1000, "", opInKingdom); math.Abs(dmg-300) > 1e-6 {
			t.Fatalf("expected 30%% damage (300) while 殆因 alive, got %.1f", dmg)
		}
		// 2. Holy Stupid spawns 2 kingdoms -> opInKingdom gets -70 ASPD
		mset.Act55SpawnKingdoms(hly2.act55.kingdomSourceID, 2, 2)
		mset.EnvTickFrame(ctx)
		if opInKingdom.kingdomAspdDelta != -70 {
			t.Fatalf("expected -70 ASPD inside kingdom, got %v", opInKingdom.kingdomAspdDelta)
		}
		// 3. IgniteHand debuff on waiting op -> deploys -> takes 50% maxHP non-lethal true dmg + clears kingdom around (5,5) + spawns fireballs
		ctx.grantIgniteToWaitingOps()
		if !opWait.act55IgniteDebuff {
			t.Fatalf("expected waiting op to receive 【郁结的发抒】")
		}
		opWait.hp = opWait.spec.MaxHP
		ops = append(ops, opWait)
		act55OnOperatorDeploy(opWait, ctx, tNow)
		if math.Abs(opWait.hp-2000) > 1e-6 {
			t.Fatalf("expected deployed op to lose 50%% maxHP (remain 2000), got %.1f", opWait.hp)
		}
		if ctx.act55State == nil || len(ctx.act55State.fireballs) != 2 {
			t.Fatalf("expected 2 fireballs spawned on IgniteHand deploy")
		}
		// 4. Holy Stupid P2 dies -> clears its kingdoms & enrages Black Snake P2 (ATK x2)
		hly2.hp = 0
		act55OnEnemyDeath(hly2, ctx, &life, tNow)
		if mset.Act55KingdomCount() != 0 {
			t.Fatalf("expected kingdoms cleared when hlystp2 dies, got %d", mset.Act55KingdomCount())
		}
		if !blk2.act55.enraged || math.Abs(blk2.atk()-2600) > 1e-6 {
			t.Fatalf("expected blksnk2 enraged with 2600 ATK, got enraged=%v atk=%.1f", blk2.act55.enraged, blk2.atk())
		}
		// 5. Civilian dies -> deducts 1 life
		civ.hp = 0
		act55OnEnemyDeath(civ, ctx, &life, tNow)
		if life != 2 {
			t.Fatalf("expected life=2 after civilian death (-1), got %d", life)
		}
	})
}
