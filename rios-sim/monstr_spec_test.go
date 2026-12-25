package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestMonstrTalentsSkillsAndModule(t *testing.T) {
	// 1. 真实 gamedata 解析：验证无模组与模组 X 在 S1/S2/S3 下均为 0 缺口
	for _, mod := range []string{"", monstrModuleXID} {
		st := &OperatorStats{
			CharID: monstrCharID, Elite: 2, Level: 90, Potential: 6,
			Module: mod, ModuleLevel: 3,
		}
		for _, slot := range []int{1, 2, 3} {
			src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, 10)
			if err != nil {
				t.Fatalf("buildPluginSourceSpec(mod=%s,S%d): %v", mod, slot, err)
			}
			if gaps := pluginAuditGaps(src, "Mon3tr", 0, true, monstrClaimSpec); len(gaps) != 0 {
				t.Fatalf("monstr mod=%s S%d unexpected gaps: %+v", mod, slot, gaps)
			}
		}
	}

	// 2. 验证模组 X + T1(周围 +30% ATK 光环 + 不衰减跳跃) + T2(治疗赋予 +22 ASPD，S2 期间 2.8 倍) + S1(200% 4目标)
	stX := &OperatorStats{
		CharID: monstrCharID, Elite: 2, Level: 90, Potential: 6,
		Module: monstrModuleXID, ModuleLevel: 3,
	}
	src2, err := buildPluginSourceSpec(stX, DeployRow{Skill: 2}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S2): %v", err)
	}
	cfg2, err := parseMonstrConfig(src2)
	if err != nil {
		t.Fatalf("parseMonstrConfig(S2): %v", err)
	}
	if !cfg2.HasModuleX || math.Abs(cfg2.ChainDecay-0.85) > 1e-6 || math.Abs(cfg2.T1AtkPct-0.30) > 1e-6 || cfg2.T2ASPD != 22 {
		t.Fatalf("unexpected monstr modX config: %+v", cfg2)
	}
	raw2, _ := json.Marshal(src2)
	mOp := &operator{
		spec: OperatorSpec{
			Name: "Mon3tr", CharID: monstrCharID, ATK: 600, MaxHP: 2000, AttackInterval: 2.85,
			Range:         [][2]int{{1, 1}, {2, 1}, {3, 1}},
			CustomSources: map[string]json.RawMessage{monstrSourceKey: raw2},
		},
		cell: [2]float64{1, 1}, hp: 2000,
	}
	ally1 := &operator{spec: OperatorSpec{Name: "友方1", MaxHP: 3000}, cell: [2]float64{2, 1}, hp: 1000}
	ally2 := &operator{spec: OperatorSpec{Name: "友方2", MaxHP: 3000}, cell: [2]float64{3, 1}, hp: 1500}
	if err := (monstrHandler{}).OnDeploy(mOp, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S2): %v", err)
	}
	// T1 周围 3x3 友方 +30% ATK
	if pct := (monstrHandler{}).AllyATKPctFor(mOp, ally1); math.Abs(pct-0.30) > 1e-6 {
		t.Fatalf("expected T1 modX +30%% ATK aura for adjacent ally, got %.4f", pct)
	}
	if pctFar := (monstrHandler{}).AllyATKPctFor(mOp, ally2); pctFar != 0 {
		t.Fatalf("expected 0 T1 aura for non-adjacent ally, got %.4f", pctFar)
	}

	// 开启 S2：治疗赋予 22 * 2.8 = 61.6 ASPD 给目标与自身 + 额外链式治疗脉冲
	mOp.skillActive = true
	(monstrHandler{}).PerformAttack(mOp, []*operator{mOp, ally1, ally2}, nil, 600, 1.0, nil)
	(monstrHandler{}).Tick([]*operator{mOp, ally1, ally2}, nil, 0.1, 1.1, &Spec{}, nil)
	if math.Abs(ally1.shuAspd-61.6) > 1e-3 {
		t.Fatalf("expected S2 2.8x T2 ASPD 61.6 on ally1, got %.2f", ally1.shuAspd)
	}
	if ally1.hp < 2199.0 {
		t.Fatalf("expected S2 double chain heal pulse (+1200) on ally1, got hp=%.1f", ally1.hp)
	}

	// 3. 验证 S3：+5000 MaxHP, +2 阻挡, BAT -1.5s, 80 HP/s 流血, 真实伤害打全部阻挡敌人 + 自回 50% ATK, 致死提前结束技能并存活
	src3, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 3}, 10)
	raw3, _ := json.Marshal(src3)
	m3 := &operator{
		spec: OperatorSpec{
			Name: "Mon3trS3", CharID: monstrCharID, ATK: 2000, MaxHP: 2000, BlockCnt: 1, AttackInterval: 2.85,
			Range:         [][2]int{{1, 1}, {2, 1}},
			CustomSources: map[string]json.RawMessage{monstrSourceKey: raw3},
		},
		cell: [2]float64{1, 1}, hp: 2000,
	}
	_ = (monstrHandler{}).OnDeploy(m3, &Spec{}, 0, nil)
	m3.skillActive = true
	(monstrHandler{}).OnSkillActivate(m3, 0.5, false, nil)

	if math.Abs(m3.maxHP()-7000.0) > 1e-6 {
		t.Fatalf("expected S3 +5000 MaxHP -> 7000, got %.1f", m3.maxHP())
	}
	if blk := (monstrHandler{}).ModifyBlockCount(m3, 1); blk != 3 {
		t.Fatalf("expected S3 block 3, got %d", blk)
	}
	if bat := (monstrHandler{}).ModifyBaseAttackTime(m3, 2.85); math.Abs(bat-1.35) > 1e-6 {
		t.Fatalf("expected S3 BAT 1.35, got %.2f", bat)
	}

	eHighDef := &enemy{spec: SpawnSpec{Name: "重甲", HP: 10000, DEF: 3000, RES: 90}, hp: 10000, position: [2]float64{1, 1}, deathTime: -1}
	eHighDef2 := &enemy{spec: SpawnSpec{Name: "重甲2", HP: 10000, DEF: 3000, RES: 90}, hp: 10000, position: [2]float64{1, 1}, deathTime: -1}
	m3.blocking = []*enemy{eHighDef, eHighDef2}
	m3.hp = 5000
	v3 := &Verdict{}
	(monstrHandler{}).PerformAttack(m3, []*operator{m3}, []*enemy{eHighDef, eHighDef2}, 2000, 1.0, v3)
	// 两个阻挡目标各吃 2000 真实伤害，自身回血 50% ATK = 1000
	if math.Abs(v3.DamageDealt-4000.0) > 1.0 {
		t.Fatalf("expected S3 True damage 2 * 2000 = 4000, got %.1f", v3.DamageDealt)
	}
	if math.Abs(m3.hp-6000.0) > 1.0 {
		t.Fatalf("expected S3 self heal +1000 -> 6000, got %.1f", m3.hp)
	}

	// 80 HP/s 持续流失
	(monstrHandler{}).Tick([]*operator{m3}, nil, 1.0, 2.0, &Spec{}, nil)
	if math.Abs(m3.hp-5920.0) > 1.0 {
		t.Fatalf("expected S3 80 HP/s drain -> 5920, got %.1f", m3.hp)
	}

	// 致死伤害拦截：结束技能并存活
	prevented := (monstrHandler{}).OnPreFatalDamage(m3, 99999, "PHYSICAL", nil, 0)
	if !prevented || m3.skillActive || !m3.alive() {
		t.Fatalf("expected S3 fatal damage prevented, skill ended, and Mon3tr alive: prevented=%v active=%v hp=%.1f", prevented, m3.skillActive, m3.hp)
	}
}
