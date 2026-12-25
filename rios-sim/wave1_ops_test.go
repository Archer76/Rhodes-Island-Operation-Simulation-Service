package main

import (
	"context"
	"encoding/json"
	"math"
	"testing"
)

func TestRolandRuntimeTokenDefDebuffAndS1Recycle(t *testing.T) {
	st := &OperatorStats{CharID: rolandCharID, Elite: 2, Level: 80, Potential: 6}
	p, err := buildPluginSourceSpec(st, DeployRow{Skill: 2}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec: %v", err)
	}
	tok, err := resolveRolandTokenStats(st.Elite, st.Level)
	if err != nil {
		t.Fatalf("resolveRolandTokenStats: %v", err)
	}
	rawSrc, _ := json.Marshal(&RolandSourceSpec{Plugin: p, Token: tok})

	roland := OperatorSpec{
		CharID: rolandCharID, Name: "罗兰", Cell: [2]int{1, 1},
		Range: [][2]int{{1, 1}, {2, 1}}, MaxHP: 1723, ATK: 891, DEF: 115, RES: 0,
		BlockCnt: 1, AttackInterval: 1.3, DamageType: "PHYSICAL", DeployCost: 8, RedeployTime: 66,
		CustomSources: map[string]json.RawMessage{rolandSourceKey: rawSrc},
		Skill: &SkillSpec{
			SPType: "INCREASE_WITH_TIME", AutoTrigger: false, SPCost: 40, InitSP: 40,
			Increment: 1, MaxCharge: 1, Duration: 30,
		},
		Active: &Profile{
			ATK: 891 * 1.95, DEF: 115, RES: 0, Interval: 1.3 / 1.35,
			DamageType: "PHYSICAL", MaxTarget: 2, AtkScale: 1.0, HitCount: 1,
		},
	}

	// 部署罗兰在 (1,1)，玛丽·安部署在 (2,1) 朝右，扩展射程至 (5,1)
	spec := &Spec{
		Stage: "test_roland_s2", FPS: 30, MaxTime: 8.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Operators: []OperatorSpec{roland},
		Deploys:   []DeploySpec{{Time: 0, Index: 0, CharID: rolandCharID}},
		EntityDeploys: []EntityDeploySpec{{
			Time: 0.2, Owner: "罗兰", OwnerCharID: rolandCharID,
			Position: [2]int{2, 1}, Direction: "Right", TokenKey: rolandTokenID,
		}},
		SkillUses: []SkillUseSpec{{Time: 0.5, Cell: [2]int{1, 1}}},
		Spawns: []SpawnSpec{
			{
				Time: 0.3, Name: "重甲甲", EnemyID: "enemy_heavy_1",
				HP: 20000, ATK: 0, DEF: 1000, RES: 0, MoveSpeed: 0.1, Interval: 99,
				DamageType: "PHYSICAL", Weight: 3, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{5, 1}, {4, 1}}, Length: 1.0}},
			},
			{
				Time: 0.3, Name: "重甲乙", EnemyID: "enemy_heavy_2",
				HP: 20000, ATK: 0, DEF: 1000, RES: 0, MoveSpeed: 0.1, Interval: 99,
				DamageType: "PHYSICAL", Weight: 3, LifeCost: 1,
				Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{4, 1}, {3, 1}}, Length: 1.0}},
			},
		},
	}

	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	// 无玛丽·安时 (5,1) 与 (4,1) 不在罗兰基础射程内；玛丽·安部署后应打出高额 S2 + 减防 + T1 追加伤害
	if v.DamageDealt < 10000 {
		t.Fatalf("expected high Roland S2 + Mary Ann + DEF debuff damage, got %.2f", v.DamageDealt)
	}
}

func TestAlgaRuntimeAuraAndS2Taunt(t *testing.T) {
	st := &OperatorStats{
		CharID: algaCharID, Elite: 2, Level: 80, Potential: 6,
		Module: algaModuleXID, ModuleLevel: 3,
	}
	src, err := buildPluginSourceSpec(st, DeployRow{Skill: 2}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec: %v", err)
	}
	cfg, err := parseAlgaConfig(src)
	if err != nil {
		t.Fatalf("parseAlgaConfig: %v", err)
	}
	if math.Abs(cfg.TraitUnblockedScale-1.3) > 1e-6 {
		t.Errorf("Mod3 TraitUnblockedScale = %.2f, want 1.3", cfg.TraitUnblockedScale)
	}
	if math.Abs(cfg.T1BaseAtkPct-0.05) > 1e-6 || math.Abs(cfg.T1BonusAtkPct-0.12) > 1e-6 {
		t.Errorf("E2 Pot6 Mod3 T1 = (%.2f, %.2f), want (0.05, 0.12)", cfg.T1BaseAtkPct, cfg.T1BonusAtkPct)
	}
	rawSrc, _ := json.Marshal(src)

	alga := OperatorSpec{
		CharID: algaCharID, Name: "奥尔佳", Cell: [2]int{1, 1},
		Range: [][2]int{{1, 1}, {2, 1}, {3, 1}}, MaxHP: 2138, ATK: 706, DEF: 421, RES: 0,
		BlockCnt: 2, AttackInterval: 1.05, DamageType: "PHYSICAL", DeployCost: 14, RedeployTime: 66,
		CustomSources: map[string]json.RawMessage{algaSourceKey: rawSrc},
		Skill: &SkillSpec{
			SPType: "INCREASE_WITH_TIME", AutoTrigger: false, SPCost: 30, InitSP: 30,
			Increment: 1, MaxCharge: 1, Duration: 15,
		},
		Active: &Profile{
			ATK: 706 * 1.8, DEF: 421, RES: 0, Interval: 1.05,
			DamageType: "PHYSICAL", MaxTarget: 1, AtkScale: 1.0, HitCount: 1,
		},
	}
	// 周围 8 格友方干员应吃到奥尔佳第一天赋 +17% (S2 翻倍至 +34%) 攻击光环
	ally := OperatorSpec{
		CharID: "char_test_sniper", Name: "友方狙击", Cell: [2]int{1, 2},
		Range: [][2]int{{2, 1}, {3, 1}}, MaxHP: 1500, ATK: 500, DEF: 100, RES: 0,
		BlockCnt: 1, AttackInterval: 1.0, DamageType: "PHYSICAL",
	}

	spec := &Spec{
		Stage: "test_alga_s2", FPS: 30, MaxTime: 6.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Operators: []OperatorSpec{alga, ally},
		Deploys: []DeploySpec{
			{Time: 0, Index: 0, CharID: algaCharID},
			{Time: 0, Index: 1, CharID: "char_test_sniper"},
		},
		SkillUses: []SkillUseSpec{{Time: 0.2, Cell: [2]int{1, 1}}},
		Spawns: []SpawnSpec{{
			Time: 0.1, Name: "精英木桩", EnemyID: "enemy_elite_dummy", LevelType: "ELITE",
			HP: 30000, ATK: 500, DEF: 0, RES: 0, MoveSpeed: 0.05, Interval: 99,
			DamageType: "PHYSICAL", Weight: 2, LifeCost: 1,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{3, 1}, {2, 1}}, Length: 1.0}},
		}},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if v.DamageDealt <= 0 {
		t.Fatalf("expected positive damage with Alga S2 + aura, got %.2f", v.DamageDealt)
	}
}

func TestCaledoRuntimeAngerBurstAndSelfConvert(t *testing.T) {
	st := &OperatorStats{
		CharID: caledoCharID, Elite: 2, Level: 80, Potential: 6,
		Module: caledoModuleXID, ModuleLevel: 3,
	}
	src, err := buildPluginSourceSpec(st, DeployRow{Skill: 2}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec: %v", err)
	}
	cfg, err := parseCaledoConfig(src)
	if err != nil {
		t.Fatalf("parseCaledoConfig: %v", err)
	}
	if math.Abs(cfg.ModEpDamageScale-1.15) > 1e-6 {
		t.Errorf("ModEpDamageScale = %.2f, want 1.15", cfg.ModEpDamageScale)
	}
	if math.Abs(cfg.T1MaxHPPct-0.10) > 1e-6 || math.Abs(cfg.T1HPRatioAnger-0.08) > 1e-6 {
		t.Errorf("Mod3 Pot6 T1 = (maxHP=%.2f, angerRegen=%.2f), want (0.10, 0.08)", cfg.T1MaxHPPct, cfg.T1HPRatioAnger)
	}
	rawSrc, _ := json.Marshal(src)

	caledo := OperatorSpec{
		CharID: caledoCharID, Name: "镜匠", Cell: [2]int{2, 1},
		Range: [][2]int{{2, 1}}, MaxHP: 3605, ATK: 710, DEF: 618, RES: 10,
		BlockCnt: 3, AttackInterval: 1.6, DamageType: "PHYSICAL", DeployCost: 23, RedeployTime: 66,
		CustomSources: map[string]json.RawMessage{caledoSourceKey: rawSrc},
		Skill: &SkillSpec{
			SPType: "INCREASE_WITH_TIME", AutoTrigger: false, SPCost: 50, InitSP: 50,
			Increment: 1, MaxCharge: 1, Duration: 35,
		},
		Active: &Profile{
			ATK: 710 * 2.2, DEF: 618, RES: 10, Interval: 1.6,
			DamageType: "PHYSICAL", MaxTarget: 3, AtkScale: 1.0, HitCount: 1,
		},
	}

	spec := &Spec{
		Stage: "test_caledo_s2", FPS: 30, MaxTime: 12.0, Life: 5,
		CostInit: 99, CostMax: 99, CostTime: 1, SpeedScale: 1,
		Operators: []OperatorSpec{caledo},
		Deploys:   []DeploySpec{{Time: 0, Index: 0, CharID: caledoCharID}},
		SkillUses: []SkillUseSpec{{Time: 0.1, Cell: [2]int{2, 1}}},
		Spawns: []SpawnSpec{{
			Time: 0.2, Name: "高攻敌", EnemyID: "enemy_heavy_hitter",
			HP: 50000, ATK: 1800, DEF: 0, RES: 0, MoveSpeed: 1.0, Interval: 1.0,
			DamageType: "PHYSICAL", Weight: 2, LifeCost: 1,
			Legs: []LegSpec{{Kind: "walk", Points: [][2]float64{{2.5, 1}, {1, 1}}, Length: 1.5}},
		}},
	}
	v, err := runSimContext(context.Background(), spec)
	if err != nil {
		t.Fatalf("runSimContext: %v", err)
	}
	if v.DamageDealt <= 0 {
		t.Fatalf("expected positive Caledo damage + elemAnger burst, got %.2f", v.DamageDealt)
	}
}

func TestWave1Batch1HooksPrimitives(t *testing.T) {
	// 1. H7: applyDowned bypasses stunImmune and lowers taunt by 1
	e := &enemy{
		hp: 1000,
		spec: SpawnSpec{
			Name:       "免疫晕眩Boss",
			TauntLevel: 1,
			Immunities: map[string]bool{"stunImmune": true},
		},
	}
	e.applyStun(3.0)
	if e.stunTimer != 0 {
		t.Fatalf("stunImmune enemy should ignore applyStun")
	}
	if !e.applyDowned(4.0) || !e.isDowned() {
		t.Fatalf("applyDowned should bypass stunImmune")
	}
	if e.tauntLevel() != 0 {
		t.Fatalf("downed enemy tauntLevel = %.1f, want 0 (1 - 1)", e.tauntLevel())
	}

	// 2. H8: Operator Burning Elemental Burst (1000 EP -> RES -20 + 1200 Magic damage)
	op := &operator{
		hp: 3000,
		spec: OperatorSpec{
			Name: "测试干员", MaxHP: 3000, DEF: 300, RES: 20,
		},
	}
	if !op.applyElementDamage(elemFire, 1000, 1.0) {
		t.Fatalf("expected elemFire 1000 EP to trigger burst")
	}
	if !op.hasElementBurstKind(elemFire) {
		t.Fatalf("expected hasElementBurstKind(elemFire) == true")
	}
	if op.res() != 0 {
		t.Fatalf("expected RES 20 - 20 = 0 during burning burst, got %.1f", op.res())
	}
	if op.hp >= 3000 {
		t.Fatalf("expected burning burst to deal direct magic damage, hp=%.1f", op.hp)
	}
}
