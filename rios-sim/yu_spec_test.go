package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestYuTalentsSkillsAndModule(t *testing.T) {
	// 1. 真实 gamedata 解析：验证无模组与模组 X 在 S1/S2/S3 下均为 0 缺口
	for _, mod := range []string{"", yuModuleXID} {
		st := &OperatorStats{
			CharID: yuCharID, Elite: 2, Level: 90, Potential: 6,
			Module: mod, ModuleLevel: 3,
		}
		for _, slot := range []int{1, 2, 3} {
			src, err := buildPluginSourceSpec(st, DeployRow{Skill: slot}, 10)
			if err != nil {
				t.Fatalf("buildPluginSourceSpec(mod=%s,S%d): %v", mod, slot, err)
			}
			if gaps := pluginAuditGaps(src, "余", 0, true, yuClaimSpec); len(gaps) != 0 {
				t.Fatalf("yu mod=%s S%d unexpected gaps: %+v", mod, slot, gaps)
			}
		}
	}

	// 2. 验证模组 X + T1(阻挡 30% 庇护 + 每秒 40% 法伤 & 12%*1.15 灼燃损伤) + T2(模组 >=2 人回血回元素) + S2(拉人 +2 阻挡 + 法伤)
	stX := &OperatorStats{
		CharID: yuCharID, Elite: 2, Level: 90, Potential: 6,
		Module: yuModuleXID, ModuleLevel: 3,
	}
	src2, err := buildPluginSourceSpec(stX, DeployRow{Skill: 2}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S2): %v", err)
	}
	cfg2, err := parseYuConfig(src2)
	if err != nil {
		t.Fatalf("parseYuConfig(S2): %v", err)
	}
	if !cfg2.HasModuleX || cfg2.T2OpCount != 2 || math.Abs(cfg2.EPDamageScale-1.15) > 1e-6 || math.Abs(cfg2.ModBurnDmgScale-1.14) > 1e-6 {
		t.Fatalf("unexpected yu modX config: %+v", cfg2)
	}
	raw2, _ := json.Marshal(src2)
	yuOp := &operator{
		spec: OperatorSpec{
			Name: "余", CharID: yuCharID, ATK: 1000, MaxHP: 4000, BlockCnt: 3,
			Range:         [][2]int{{2, 2}, {3, 2}},
			CustomSources: map[string]json.RawMessage{yuSourceKey: raw2},
		},
		cell: [2]float64{2, 2}, hp: 3000,
	}
	yuOp.ensureElement().ep[elemFire] = 800
	ally := &operator{spec: OperatorSpec{Name: "友方", MaxHP: 2000}, cell: [2]float64{0, 0}, hp: 1500}
	if err := (yuHandler{}).OnDeploy(yuOp, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy(S2): %v", err)
	}

	eBlocked := &enemy{
		spec: SpawnSpec{Name: "近战怪", HP: 10000, RES: 0},
		hp:   10000, position: [2]float64{2, 2}, blockedBy: yuOp, deathTime: -1, rebornAt: -1,
	}
	yuOp.blocking = []*enemy{eBlocked}

	// T1 阻挡庇护 30%
	if dmg := (yuHandler{}).ModifyIncomingDamage(yuOp, 1000); math.Abs(dmg-700) > 1e-6 {
		t.Fatalf("expected T1 30%% shelter -> 700, got %.1f", dmg)
	}
	// T1 每秒 40% ATK 法伤 (400) + 12% * 1.15 = 138 灼燃损伤；T2 >=2 干员回复 2% MaxHP (80) & 2% EP (20)
	v := &Verdict{}
	(yuHandler{}).Tick([]*operator{yuOp, ally}, []*enemy{eBlocked}, 1.0, 1.0, &Spec{}, v)
	if math.Abs(v.DamageDealt-400.0) > 1.0 {
		t.Fatalf("expected T1 400 Arts dmg, got %.1f", v.DamageDealt)
	}
	if eBlocked.element == nil || math.Abs(eBlocked.element.ep[elemFire]-(1000-138)) > 1.0 {
		t.Fatalf("expected T1 138 Burn EP on blocked enemy, got ep=%.1f", eBlocked.element.ep[elemFire])
	}
	if math.Abs(yuOp.hp-3080.0) > 1.0 || math.Abs(yuOp.element.ep[elemFire]-820.0) > 1.0 {
		t.Fatalf("expected T2 regen +80 HP / +20 EP, got hp=%.1f ep=%.1f", yuOp.hp, yuOp.element.ep[elemFire])
	}

	// S2 开启：+2 阻挡、法术伤害、瞬发 100% 法伤并拉地面敌人至自身位置
	yuOp.skillActive = true
	(yuHandler{}).OnSkillActivate(yuOp, 1.5, false, nil)
	if blk := (yuHandler{}).ModifyBlockCount(yuOp, 3); blk != 5 {
		t.Fatalf("expected S2 block 5, got %d", blk)
	}
	if dt, ok := (yuHandler{}).DamageType(yuOp); !ok || dt != "MAGIC" {
		t.Fatalf("expected S2 MAGIC damage type, got %s", dt)
	}
	ePull := &enemy{spec: SpawnSpec{Name: "远怪", HP: 5000, RES: 0}, hp: 5000, position: [2]float64{3, 2}, deathTime: -1, rebornAt: -1}
	(yuHandler{}).Tick([]*operator{yuOp, ally}, []*enemy{eBlocked, ePull}, 0.1, 1.6, &Spec{}, v)
	if ePull.position != yuOp.cell {
		t.Fatalf("expected S2 pull enemy to Yu cell %v, got %v", yuOp.cell, ePull.position)
	}

	// 3. 验证 S1 嘲讽 +1 与受击反灼燃 (50% ATK * 1.15 = 575)
	src1, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 1}, 10)
	raw1, _ := json.Marshal(src1)
	yu1 := &operator{
		spec: OperatorSpec{
			Name: "余S1", CharID: yuCharID, ATK: 1000, MaxHP: 4000,
			CustomSources: map[string]json.RawMessage{yuSourceKey: raw1},
		},
		cell: [2]float64{2, 2}, hp: 4000, skillActive: true,
	}
	_ = (yuHandler{}).OnDeploy(yu1, &Spec{}, 0, nil)
	if taunt := (yuHandler{}).ModifyTauntLevel(yu1, 0); math.Abs(taunt-1.0) > 1e-6 {
		t.Fatalf("expected S1 taunt +1, got %.2f", taunt)
	}
	attacker := &enemy{spec: SpawnSpec{Name: "攻击者", HP: 10000}, hp: 10000, deathTime: -1, rebornAt: -1}
	(yuHandler{}).OnEnemyAttackSegment(yu1, attacker, "PHYSICAL", 500, []*operator{yu1}, []*enemy{attacker}, 2.0, nil)
	if attacker.element == nil || math.Abs(attacker.element.ep[elemFire]-(1000-575)) > 1.0 {
		t.Fatalf("expected S1 reflect 575 Burn EP, got ep=%.1f", attacker.element.ep[elemFire])
	}

	// 4. 验证 S3 全局 T2 共享回复 + 火墙 10% ATK 灼燃损伤
	src3, _ := buildPluginSourceSpec(stX, DeployRow{Skill: 3}, 10)
	raw3, _ := json.Marshal(src3)
	yu3 := &operator{
		spec: OperatorSpec{
			Name: "余S3", CharID: yuCharID, ATK: 1000, MaxHP: 4000,
			CustomSources: map[string]json.RawMessage{yuSourceKey: raw3},
		},
		cell: [2]float64{2, 2}, hp: 4000, skillActive: true,
	}
	_ = (yuHandler{}).OnDeploy(yu3, &Spec{}, 0, nil)
	allyBefore := ally.hp
	(yuHandler{}).Tick([]*operator{yu3, ally}, nil, 1.0, 3.0, &Spec{}, nil)
	if ally.hp <= allyBefore+39.0 {
		t.Fatalf("expected S3 global T2 regen (+40 HP) for ally, before=%.1f after=%.1f", allyBefore, ally.hp)
	}
	eFire := &enemy{spec: SpawnSpec{Name: "火墙目标", HP: 10000}, hp: 10000, deathTime: -1, rebornAt: -1}
	ApplyS3FirewallBurn(yu3, eFire, 3.1)
	if eFire.element == nil || math.Abs(eFire.element.ep[elemFire]-(1000-115)) > 1.0 {
		t.Fatalf("expected S3 firewall 115 Burn EP, got ep=%.1f", eFire.element.ep[elemFire])
	}
}
