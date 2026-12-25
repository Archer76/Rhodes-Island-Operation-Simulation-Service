package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestGladyTalentsSkillsAndModules(t *testing.T) {
	// 1. 真实 gamedata 解析：验证无模组、模组 X、模组 Y 与 S1/S2/S3 均为 0 缺口
	for _, mod := range []string{"", gladyModuleXID, gladyModuleYID} {
		st := &OperatorStats{
			CharID: gladyCharID, Elite: 2, Level: 90, Potential: 6,
			Module: mod, ModuleLevel: 3,
		}
		for _, slot := range []int{1, 2, 3} {
			src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, 10)
			if err != nil {
				t.Fatalf("buildPluginSourceSpec(mod=%s,S%d): %v", mod, slot, err)
			}
			if gaps := pluginAuditGaps(src, "歌蕾蒂娅", 0, true, gladyClaimSpec); len(gaps) != 0 {
				t.Fatalf("glady mod=%s S%d unexpected gaps: %+v", mod, slot, gaps)
			}
		}
	}

	// 2. 验证模组 X + S1：T1 3.5% maxHP/s 回血 & 30% 物法减伤（仅深海猎人）；S1 210% ATK + 拉动 + 模组 X 位移法伤 800/格
	stX := &OperatorStats{
		CharID: gladyCharID, Elite: 2, Level: 90, Potential: 6,
		Module: gladyModuleXID, ModuleLevel: 3,
	}
	src1X, err := buildPluginSourceSpec(stX, DeployRow{Skill: 1}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(modX,S1): %v", err)
	}
	cfg1X, err := parseGladyConfig(src1X)
	if err != nil {
		t.Fatalf("parseGladyConfig(modX,S1): %v", err)
	}
	if math.Abs(cfg1X.T1RegenRatio-0.035) > 1e-6 || math.Abs(cfg1X.T1DmgRes-0.30) > 1e-6 || math.Abs(cfg1X.T2AtkScale-1.36) > 1e-6 {
		t.Fatalf("unexpected glady modX config: %+v", cfg1X)
	}
	raw1X, _ := json.Marshal(src1X)
	gl := &operator{
		spec: OperatorSpec{
			Name: "歌蕾蒂娅", CharID: gladyCharID, GroupID: "abyssal",
			ATK: 1000, MaxHP: 2000, AttackInterval: 1.8,
			Range:         [][2]int{{1, 1}, {2, 1}, {3, 1}, {4, 1}},
			Skill:         &SkillSpec{AutoTrigger: true, SPCost: 4, MaxCharge: 3, Duration: 0},
			CustomSources: map[string]json.RawMessage{gladySourceKey: raw1X},
		},
		cell: [2]float64{1, 1}, hp: 1000, sp: 4,
	}
	if err := (gladyHandler{}).OnDeploy(gl, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(glady S1): %v", err)
	}
	// T1 自身物/法减伤 30%，真伤不减
	if got := (gladyHandler{}).ModifyIncomingDamageTyped(gl, 1000, "PHYSICAL", []*operator{gl}, 0.1, nil); math.Abs(got-700) > 1e-6 {
		t.Fatalf("expected T1 modX 30%% phys reduction -> 700, got %.1f", got)
	}
	if got := (gladyHandler{}).ModifyIncomingDamageTyped(gl, 1000, "MAGIC", []*operator{gl}, 0.1, nil); math.Abs(got-700) > 1e-6 {
		t.Fatalf("expected T1 modX 30%% magic reduction -> 700, got %.1f", got)
	}
	if got := (gladyHandler{}).ModifyIncomingDamageTyped(gl, 1000, "TRUE", []*operator{gl}, 0.1, nil); math.Abs(got-1000) > 1e-6 {
		t.Fatalf("expected T1 not to reduce TRUE damage, got %.1f", got)
	}
	// T1 深海猎人友方回血（3.5% * 4000 * 1s = 140），非深海猎人不回血
	allyAbyssal := &operator{
		spec: OperatorSpec{Name: "幽灵鲨", CharID: "char_143_ghost", GroupID: "abyssal", MaxHP: 4000},
		hp:   2000,
	}
	allyOther := &operator{
		spec: OperatorSpec{Name: "银灰", CharID: "char_172_svrash", GroupID: "kjerag", MaxHP: 3000},
		hp:   2000,
	}
	(gladyHandler{}).Tick([]*operator{gl, allyAbyssal, allyOther}, nil, 1.0, 1.0, &Spec{}, &Verdict{})
	if math.Abs(allyAbyssal.hp-2140) > 1e-4 {
		t.Fatalf("expected abyssal ally HP 2140 (+3.5%%/s), got %.2f", allyAbyssal.hp)
	}
	if math.Abs(allyOther.hp-2000) > 1e-4 {
		t.Fatalf("expected non-abyssal ally HP unchanged 2000, got %.2f", allyOther.hp)
	}

	// T2 重量 <= 3 享受 136% 倍率，重量 4 不享受
	eLight := &enemy{spec: SpawnSpec{Name: "轻敌", HP: 20000, DEF: 0, RES: 0, Weight: 3}, hp: 20000, position: [2]float64{3, 1}, index: 1, deathTime: -1, rebornAt: -1}
	eHeavy := &enemy{spec: SpawnSpec{Name: "重敌", HP: 20000, DEF: 0, RES: 0, Weight: 4}, hp: 20000, position: [2]float64{3, 1}, index: 2, deathTime: -1, rebornAt: -1}
	if dLight := (gladyHandler{}).ModifyDamageToTarget(gl, eLight, "PHYSICAL", 1000, 1); math.Abs(dLight-1360) > 1e-6 {
		t.Fatalf("expected T2 P6 136%% vs weight 3 -> 1360, got %.1f", dLight)
	}
	if dHeavy := (gladyHandler{}).ModifyDamageToTarget(gl, eHeavy, "PHYSICAL", 1000, 1); math.Abs(dHeavy-1000) > 1e-6 {
		t.Fatalf("expected T2 no bonus vs weight 4 -> 1000, got %.1f", dHeavy)
	}

	// S1 充能攻击：210% * 1360 = 2856 物理伤害 + 拉动 + 模组 X 位移 1 格造成 800 法伤
	v1 := &Verdict{}
	ePull := &enemy{spec: SpawnSpec{Name: "拉动靶", HP: 20000, DEF: 0, RES: 0, Weight: 1}, hp: 20000, position: [2]float64{3, 1}, index: 3, deathTime: -1, rebornAt: -1}
	if handled := (gladyHandler{}).PerformAttack(gl, []*operator{gl}, []*enemy{ePull}, 1000, 1.5, v1); !handled {
		t.Fatalf("expected S1 PerformAttack to handle charged attack")
	}
	if math.Abs(v1.DamageDealt-2856) > 1e-3 {
		t.Fatalf("expected S1 210%% * 136%% = 2856 phys dmg, got %.2f", v1.DamageDealt)
	}
	if ePull.disp == nil || !ePull.disp.unbalanced {
		t.Fatalf("expected S1 to apply pull displacement to weight-1 enemy")
	}
	// 模拟位移 1.0 格 -> 模组 X 追加 800 法术伤害
	ePull.position[0] = 2.0
	(gladyHandler{}).Tick([]*operator{gl}, []*enemy{ePull}, 0.1, 1.6, &Spec{}, v1)
	if math.Abs(v1.DamageDealt-(2856+800)) > 1e-2 {
		t.Fatalf("expected modX 800 Arts dmg for 1 tile pull -> total 3656, got %.2f", v1.DamageDealt)
	}

	// 3. 验证模组 Y：T2 P6 151%，距离 >= 2.5 时力度 +1（基础 2 -> 3，可拉动重量 3 敌人）
	stY := &OperatorStats{
		CharID: gladyCharID, Elite: 2, Level: 90, Potential: 6,
		Module: gladyModuleYID, ModuleLevel: 3,
	}
	src1Y, _ := buildPluginSourceSpec(stY, DeployRow{Skill: 1}, 10)
	cfg1Y, _ := parseGladyConfig(src1Y)
	if math.Abs(cfg1Y.T2AtkScale-1.51) > 1e-6 {
		t.Fatalf("expected modY P6 T2AtkScale 1.51, got %.4f", cfg1Y.T2AtkScale)
	}
	raw1Y, _ := json.Marshal(src1Y)
	glY := &operator{
		spec: OperatorSpec{
			Name: "歌蕾蒂娅Y", CharID: gladyCharID, GroupID: "abyssal", ATK: 1000, MaxHP: 2000,
			Range:         [][2]int{{1, 1}, {2, 1}, {3, 1}, {4, 1}},
			Skill:         &SkillSpec{AutoTrigger: true, SPCost: 4, MaxCharge: 3},
			CustomSources: map[string]json.RawMessage{gladySourceKey: raw1Y},
		},
		cell: [2]float64{1, 1}, hp: 2000, sp: 4,
	}
	_ = (gladyHandler{}).OnDeploy(glY, &Spec{}, 0, nil)
	rtY, _ := getOperatorState[GladyRuntime](glY)
	eFar := &enemy{spec: SpawnSpec{Name: "远敌", HP: 10000, Weight: 3}, hp: 10000, position: [2]float64{4, 1}, index: 4, deathTime: -1, rebornAt: -1}
	if f := gladyEffectiveForce(glY, rtY, eFar, 2.0); math.Abs(f-3.0) > 1e-6 {
		t.Fatalf("expected modY +1 force at dist 3.0 -> 3.0, got %.2f", f)
	}

	// 4. 验证 S2：BAT +0.5s，最多 2 目标优先被阻挡敌人，180% ATK 物理 + 拉动
	src2, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 2}, 10)
	raw2, _ := json.Marshal(src2)
	gl2 := &operator{
		spec: OperatorSpec{
			Name: "歌蕾蒂娅S2", CharID: gladyCharID, GroupID: "abyssal", ATK: 1000, MaxHP: 2000,
			Range:         [][2]int{{1, 1}, {2, 1}, {3, 1}},
			CustomSources: map[string]json.RawMessage{gladySourceKey: raw2},
		},
		cell: [2]float64{1, 1}, hp: 2000, skillActive: true,
	}
	_ = (gladyHandler{}).OnDeploy(gl2, &Spec{}, 0, nil)
	if bat := (gladyHandler{}).ModifyBaseAttackTime(gl2, 1.8); math.Abs(bat-2.3) > 1e-6 {
		t.Fatalf("expected S2 BAT 1.8+0.5=2.3, got %.2f", bat)
	}
	if mt, ok := (gladyHandler{}).MaxTarget(gl2); !ok || mt != 2 {
		t.Fatalf("expected S2 MaxTarget 2, got %d (ok=%v)", mt, ok)
	}
	eBlocked := &enemy{spec: SpawnSpec{Name: "被阻挡", HP: 10000, Weight: 4}, hp: 10000, position: [2]float64{2, 1}, progress: 0.1, blockedBy: gl2, index: 5, deathTime: -1, rebornAt: -1}
	eFree1 := &enemy{spec: SpawnSpec{Name: "自由1", HP: 10000, Weight: 4}, hp: 10000, position: [2]float64{2, 1}, progress: 0.9, index: 6, deathTime: -1, rebornAt: -1}
	eFree2 := &enemy{spec: SpawnSpec{Name: "自由2", HP: 10000, Weight: 4}, hp: 10000, position: [2]float64{3, 1}, progress: 0.5, index: 7, deathTime: -1, rebornAt: -1}
	v2 := &Verdict{}
	if handled := (gladyHandler{}).PerformAttack(gl2, []*operator{gl2}, []*enemy{eBlocked, eFree1, eFree2}, 1000, 2.0, v2); !handled {
		t.Fatalf("expected S2 PerformAttack to handle attack")
	}
	if eBlocked.hp >= 10000 || eFree1.hp >= 10000 || eFree2.hp < 10000 {
		t.Fatalf("expected S2 to hit eBlocked and eFree1 (highest progress) but not eFree2: blocked=%.0f free1=%.0f free2=%.0f", eBlocked.hp, eFree1.hp, eFree2.hp)
	}

	// 5. 验证 S3：束缚远处敌人并生成漩涡（-50% 移速，每 1.5s 130% ATK 法伤 + 拉向中心；结束时拉向歌蕾蒂娅并清除减速）
	src3, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 3}, 10)
	raw3, _ := json.Marshal(src3)
	gl3 := &operator{
		spec: OperatorSpec{
			Name: "歌蕾蒂娅S3", CharID: gladyCharID, GroupID: "abyssal", ATK: 1000, MaxHP: 2000,
			Range:         [][2]int{{1, 1}, {2, 1}, {3, 1}, {4, 1}},
			Skill:         &SkillSpec{Duration: 8.0},
			CustomSources: map[string]json.RawMessage{gladySourceKey: raw3},
		},
		cell: [2]float64{1, 1}, hp: 2000, skillActive: true, skillTimer: 8.0,
	}
	_ = (gladyHandler{}).OnDeploy(gl3, &Spec{}, 0, nil)
	(gladyHandler{}).OnSkillActivate(gl3, 0, false, nil)
	eAnchor := &enemy{spec: SpawnSpec{Name: "锚点敌", HP: 20000, RES: 0, Weight: 4}, hp: 20000, position: [2]float64{4, 1}, index: 8, deathTime: -1, rebornAt: -1}
	eNearVortex := &enemy{spec: SpawnSpec{Name: "漩涡旁", HP: 20000, RES: 0, Weight: 1}, hp: 20000, position: [2]float64{3, 1}, index: 9, deathTime: -1, rebornAt: -1}
	v3 := &Verdict{}
	(gladyHandler{}).Tick([]*operator{gl3}, []*enemy{eAnchor, eNearVortex}, 1.5, 1.5, &Spec{}, v3)
	if eAnchor.bindTimer < 7.9 {
		t.Fatalf("expected S3 to bind distant enemy for 8s, got %.2f", eAnchor.bindTimer)
	}
	if math.Abs(eNearVortex.logosMoveDown+0.5) > 1e-6 {
		t.Fatalf("expected S3 vortex -50%% move speed, got %.2f", eNearVortex.logosMoveDown)
	}
	if v3.DamageDealt <= 0 {
		t.Fatalf("expected S3 1.5s vortex pulse Arts damage > 0, got %.2f", v3.DamageDealt)
	}
	// 技能结束：清除减速并拉向歌蕾蒂娅
	gl3.skillActive = false
	(gladyHandler{}).OnSkillDeactivate(gl3)
	if math.Abs(eNearVortex.logosMoveDown) > 1e-6 {
		t.Fatalf("expected S3 deactivate to clear slow, got %.2f", eNearVortex.logosMoveDown)
	}
	eNearVortex.disp = nil
	(gladyHandler{}).Tick([]*operator{gl3}, []*enemy{eAnchor, eNearVortex}, 0.1, 8.1, &Spec{}, v3)
	if eNearVortex.disp == nil || !eNearVortex.disp.unbalanced {
		t.Fatalf("expected S3 end pull to displace surrounding enemies toward Gladiia")
	}
}
