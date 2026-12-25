package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestYato2TalentsSkillsAndModules(t *testing.T) {
	// 1. 真实 gamedata 解析：无模组、模组 X、模组 Y 与 S1/S2/S3 均为 0 缺口
	for _, mod := range []string{"", yato2ModuleXID, yato2ModuleYID} {
		st := &OperatorStats{
			CharID: yato2CharID, Elite: 2, Level: 90, Potential: 6,
			Module: mod, ModuleLevel: 3,
		}
		for _, slot := range []int{1, 2, 3} {
			src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot, Direction: "Right"}, 10)
			if err != nil {
				t.Fatalf("buildPluginSourceSpec(mod=%s,S%d): %v", mod, slot, err)
			}
			if gaps := pluginAuditGaps(src, "麒麟R夜刀", 0, true, yato2ClaimSpec); len(gaps) != 0 {
				t.Fatalf("yato2 mod=%s S%d unexpected gaps: %+v", mod, slot, gaps)
			}
		}
	}

	// 2. 验证模组 X + T2（P6 +18% + 技能期间额外 +5% = +23%，技能结束后保留 10s +18%）+ S1（2 连击 / 同目标第 3 次 6 连击）
	stX := &OperatorStats{
		CharID: yato2CharID, Elite: 2, Level: 90, Potential: 6,
		Module: yato2ModuleXID, ModuleLevel: 3,
	}
	src1, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 1, Direction: "Right"}, 10)
	cfg1, err := parseYato2Config(src1)
	if err != nil {
		t.Fatalf("parseYato2Config(S1): %v", err)
	}
	if !cfg1.HasModuleX || math.Abs(cfg1.T2AtkPct-0.18) > 1e-6 || math.Abs(cfg1.T2ModXExtraSkillAtkP-0.05) > 1e-6 {
		t.Fatalf("unexpected yato2 modX S1 config: %+v", cfg1)
	}
	raw1, _ := json.Marshal(src1)
	op1 := &operator{
		spec: OperatorSpec{
			Name: "麒麟R夜刀S1", CharID: yato2CharID, ATK: 1000, MaxHP: 2000, RedeployTime: 18,
			CustomSources: map[string]json.RawMessage{yato2SourceKey: raw1},
		},
		cell: [2]float64{1, 1}, hp: 2000, skillActive: true,
	}
	if err := (yato2Handler{}).OnDeploy(op1, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S1): %v", err)
	}
	if gotATK := (yato2Handler{}).ModifyATK(op1, 1000); math.Abs(gotATK-1230.0) > 1e-6 {
		t.Fatalf("expected modX T2 skill ATK 1230 (+18%%+5%%), got %.1f", gotATK)
	}
	// S1 命中 2 次后，第 3 次变为 6 连击
	e1 := &enemy{spec: SpawnSpec{Name: "木桩1", HP: 50000, RES: 0}, hp: 50000, position: [2]float64{2, 1}, index: 1, deathTime: -1, rebornAt: -1}
	if hc, ok := (yato2Handler{}).HitCount(op1); !ok || hc != 2 {
		t.Fatalf("expected S1 1st swing 2-hit, got %d (ok=%v)", hc, ok)
	}
	(yato2Handler{}).OnHitEnemy(op1, e1, 1000, 0.5, []*enemy{e1}, nil)
	(yato2Handler{}).OnHitEnemy(op1, e1, 1000, 1.0, []*enemy{e1}, nil)
	if hc, ok := (yato2Handler{}).HitCount(op1); !ok || hc != 6 {
		t.Fatalf("expected S1 3rd swing on same target 6-hit, got %d (ok=%v)", hc, ok)
	}
	// 技能结束后 10s 维持 +18% ATK
	op1.skillActive = false
	(yato2Handler{}).OnSkillDeactivate(op1)
	if gotATK := (yato2Handler{}).ModifyATK(op1, 1000); math.Abs(gotATK-1180.0) > 1e-6 {
		t.Fatalf("expected T2 post-skill 10s +18%% ATK -> 1180, got %.1f", gotATK)
	}
	(yato2Handler{}).Tick([]*operator{op1}, []*enemy{e1}, 10.1, 12.0, &Spec{}, nil)
	if gotATK := (yato2Handler{}).ModifyATK(op1, 1000); math.Abs(gotATK-1000.0) > 1e-6 {
		t.Fatalf("expected T2 post-skill expired after 10s -> 1000, got %.1f", gotATK)
	}

	// 3. 验证模组 Y + S2（16 斩 150% 物理 + 2.5x T1 法伤且叠满 10 层 +50%、+1 嘲讽、首次撤退再部署=0）
	stY := &OperatorStats{
		CharID: yato2CharID, Elite: 2, Level: 90, Potential: 6,
		Module: yato2ModuleYID, ModuleLevel: 3,
	}
	src2, _ := buildPluginSourceSpec(stY, DeployRow{Skill: 2, Direction: "Right"}, 10)
	raw2, _ := json.Marshal(src2)
	op2 := &operator{
		spec: OperatorSpec{
			Name: "麒麟R夜刀S2", CharID: yato2CharID, ATK: 1000, MaxHP: 2000, RedeployTime: 18,
			Range:         [][2]int{{1, 1}, {2, 1}},
			CustomSources: map[string]json.RawMessage{yato2SourceKey: raw2},
		},
		cell: [2]float64{1, 1}, hp: 2000, skillActive: true,
	}
	_ = (yato2Handler{}).OnDeploy(op2, &Spec{}, 0, nil)
	if taunt := (yato2Handler{}).ModifyTauntLevel(op2, 0); math.Abs(taunt-1.0) > 1e-6 {
		t.Fatalf("expected S2 +1 taunt, got %.2f", taunt)
	}
	e2 := &enemy{spec: SpawnSpec{Name: "重装怪", HP: 100000, DEF: 0, RES: 0}, hp: 100000, position: [2]float64{2, 1}, index: 2, deathTime: -1, rebornAt: -1}
	v2 := &Verdict{}
	(yato2Handler{}).Tick([]*operator{op2}, []*enemy{e2}, 0.1, 0.1, &Spec{}, v2)
	// 16 × 150% ATK(1260) phys + 16 × 2.5 × 25% ATK(1260) ramping arts -> far above 30,000
	if v2.DamageDealt < 35000 {
		t.Fatalf("expected S2 16 slashes + 2.5x T1 modY arts > 35000, got %.1f", v2.DamageDealt)
	}
	rt2, _ := getOperatorState[Yato2Runtime](op2)
	if rt2.T1ArtsStacks != 10 {
		t.Fatalf("expected modY T1 stacks capped at 10 after 16 slashes, got %d", rt2.T1ArtsStacks)
	}
	// 首次撤退再部署时间归零
	(yato2Handler{}).OnExit(op2, 1.0, v2)
	if op2.spec.RedeployTime != 0 {
		t.Fatalf("expected modY first retreat respawn time = 0, got %.1f", op2.spec.RedeployTime)
	}

	// 4. 验证 S3 突进 2..5 格（含空中敌人 + 300% ATK 物理群伤 + T1 法伤）
	src3, _ := buildPluginSourceSpec(stY, DeployRow{Skill: 3, Direction: "Right"}, 10)
	raw3, _ := json.Marshal(src3)
	op3 := &operator{
		spec: OperatorSpec{
			Name: "麒麟R夜刀S3", CharID: yato2CharID, ATK: 1000, MaxHP: 2000,
			CustomSources: map[string]json.RawMessage{yato2SourceKey: raw3},
		},
		cell: [2]float64{1, 1}, hp: 2000, skillActive: true,
	}
	_ = (yato2Handler{}).OnDeploy(op3, &Spec{}, 0, nil)
	eFly := &enemy{spec: SpawnSpec{Name: "无人机", HP: 10000, IsFlying: true}, hp: 10000, position: [2]float64{3, 1}, index: 3, deathTime: -1, rebornAt: -1}
	v3 := &Verdict{}
	(yato2Handler{}).Tick([]*operator{op3}, []*enemy{eFly}, 0.1, 0.1, &Spec{}, v3)
	if v3.DamageDealt < 3000 {
		t.Fatalf("expected S3 dash to hit flying enemy for >=300%% ATK + T1, got %.1f", v3.DamageDealt)
	}
}
