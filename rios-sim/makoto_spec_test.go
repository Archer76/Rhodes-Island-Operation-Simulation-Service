package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestMakotoS3DollThanatosOrpheusAndSEESTotalAttack(t *testing.T) {
	st := &OperatorStats{CharID: makotoCharID, Elite: 2, Level: 62, Potential: 1}
	src, err := buildPluginSourceSpec(st, DeployRow{Skill: 3}, 10)
	if err != nil {
		t.Fatalf("buildPluginSourceSpec(S3): %v", err)
	}
	cfg, err := parseMakotoConfig(src)
	if err != nil {
		t.Fatalf("parseMakotoConfig(S3): %v", err)
	}
	if cfg.DollDuration != 20 || math.Abs(cfg.T1DollAtkPct-0.8) > 1e-6 || math.Abs(cfg.T2TotalAtkScale-4.3) > 1e-6 || math.Abs(cfg.S3AtkScale-2.3) > 1e-6 {
		t.Fatalf("unexpected makoto S3 config: %+v", cfg)
	}
	rawSrc, _ := json.Marshal(src)

	mOp := &operator{
		spec: OperatorSpec{
			Name: "结城理", CharID: makotoCharID, ATK: 700, MaxHP: 2000, BlockCnt: 2,
			CustomSources: map[string]json.RawMessage{makotoSourceKey: rawSrc},
		},
		cell: [2]float64{2, 2}, hp: 2000,
	}
	if err := (makotoHandler{}).OnDeploy(mOp, &Spec{}, 0, nil); err != nil {
		t.Fatalf("OnDeploy: %v", err)
	}

	// 1. 致命伤拦截 -> 进入塔纳托斯替身形态，阻挡降为 0，获得 T1 +80% 攻击光环
	if !((makotoHandler{}).OnPreFatalDamage(mOp, 9999, "PHYSICAL", nil, 0)) {
		t.Fatalf("expected Makoto fatal damage to trigger doll switch")
	}
	if blk := (makotoHandler{}).ModifyBlockCount(mOp, 2); blk != 0 {
		t.Fatalf("expected Thanatos block=0, got %d", blk)
	}
	if atkPct := (makotoHandler{}).AllyATKPctFor(mOp, mOp); math.Abs(atkPct-0.8) > 1e-6 {
		t.Fatalf("expected T1 +80%% ATK in doll form, got %.2f", atkPct)
	}

	// 2. 首帧 Tick 施加 T1 8 秒停顿；塔纳托斯出手对高防低抗敌走法伤（弱点伤害）
	e := &enemy{
		spec: SpawnSpec{Name: "重甲兵", HP: 10000, DEF: 5000, RES: 0},
		hp:   10000, position: [2]float64{2, 2}, deathTime: -1,
	}
	v := &Verdict{}
	(makotoHandler{}).Tick([]*operator{mOp}, []*enemy{e}, 0.5, 0.5, &Spec{}, v)
	if e.sluggishTimer < 7.99 {
		t.Fatalf("expected T1 8s sluggish on doll entry, got %.2f", e.sluggishTimer)
	}
	mOp.auraAtkPct = 0.8 // 700 * 1.8 = 1260; 2.3x = 2898
	(makotoHandler{}).PerformAttack(mOp, []*operator{mOp}, []*enemy{e}, 1260, 1.0, v)
	if math.Abs(e.hp-(10000-2898)) > 2.0 {
		t.Fatalf("expected Thanatos weakness damage 2898 (arts vs 5000 DEF), got remaining hp=%.1f", e.hp)
	}

	// 3. 塔纳托斯在场时再次开技 -> 切换为俄耳甫斯形态：阻挡 +2，每秒治疗周围友方 35%
	(makotoHandler{}).OnSkillActivate(mOp, 2.0, false, v)
	if blk := (makotoHandler{}).ModifyBlockCount(mOp, 2); blk != 2 {
		t.Fatalf("expected Orpheus block=2, got %d", blk)
	}
	ally := &operator{spec: OperatorSpec{Name: "埃癸斯", CharID: "char_4218_aigis", MaxHP: 2000}, cell: [2]float64{3, 2}, hp: 1000}
	(makotoHandler{}).Tick([]*operator{mOp, ally}, []*enemy{e}, 1.0, 3.0, &Spec{}, v)
	if ally.hp <= 1400 {
		t.Fatalf("expected Orpheus 35%% ATK heal (~441), got ally hp=%.1f", ally.hp)
	}

	// 4. 替身 20s 结束 -> 触发 T2「S.E.E.S.队长」总攻击：结城理 + 埃癸斯双成员叠加 2×430% 真实伤害！
	e.hp = 10000
	(makotoHandler{}).Tick([]*operator{mOp, ally}, []*enemy{e}, 19.0, 22.0, &Spec{}, v)
	// 700*1.8*4.3 * 2 = 10836 -> 击杀 10000 HP 敌人
	if e.alive() {
		t.Fatalf("expected stacked S.E.E.S. Total Attack (2 members * 430%% True) to kill 10000 HP enemy, remaining hp=%.1f", e.hp)
	}
}

func TestMakotoModuleLv1To3AndZeroGaps(t *testing.T) {
	cases := []struct {
		modLv      int
		pot        int
		wantAtk    float64
		wantMaxHP  float64
		wantSlugs  float64
		wantTraitH float64
	}{
		{modLv: 1, pot: 1, wantAtk: 0.80, wantMaxHP: 0.35, wantSlugs: 8.0, wantTraitH: 0.20},
		{modLv: 2, pot: 1, wantAtk: 0.88, wantMaxHP: 0.38, wantSlugs: 9.0, wantTraitH: 0.20},
		{modLv: 3, pot: 1, wantAtk: 0.95, wantMaxHP: 0.40, wantSlugs: 10.0, wantTraitH: 0.20},
		{modLv: 3, pot: 5, wantAtk: 1.00, wantMaxHP: 0.40, wantSlugs: 10.0, wantTraitH: 0.20},
	}
	for _, tc := range cases {
		st := &OperatorStats{
			CharID: makotoCharID, Elite: 2, Level: 90, Potential: tc.pot,
			Module: makotoModuleID, ModuleLevel: tc.modLv,
		}
		src, err := buildPluginSourceSpec(st, DeployRow{Skill: 3}, 10)
		if err != nil {
			t.Fatalf("modLv=%d pot=%d buildPluginSourceSpec: %v", tc.modLv, tc.pot, err)
		}
		if gaps := pluginAuditGaps(src, "结城理", 0, true, makotoClaimSpec); len(gaps) != 0 {
			t.Fatalf("modLv=%d pot=%d expected 0 gaps, got %+v", tc.modLv, tc.pot, gaps)
		}
		cfg, err := parseMakotoConfig(src)
		if err != nil {
			t.Fatalf("modLv=%d pot=%d parseMakotoConfig: %v", tc.modLv, tc.pot, err)
		}
		if math.Abs(cfg.T1DollAtkPct-tc.wantAtk) > 1e-6 ||
			math.Abs(cfg.T1DollMaxHPPct-tc.wantMaxHP) > 1e-6 ||
			math.Abs(cfg.T1DollSluggishSec-tc.wantSlugs) > 1e-6 ||
			math.Abs(cfg.TraitDollMaxHPPct-tc.wantTraitH) > 1e-6 {
			t.Fatalf("modLv=%d pot=%d unexpected cfg: %+v", tc.modLv, tc.pot, cfg)
		}
		rawSrc, _ := json.Marshal(src)
		mOp := &operator{
			spec: OperatorSpec{
				Name: "结城理", CharID: makotoCharID, ATK: 700, MaxHP: 2000, BlockCnt: 2,
				CustomSources: map[string]json.RawMessage{makotoSourceKey: rawSrc},
			},
			cell: [2]float64{2, 2}, hp: 2000,
		}
		if err := (makotoHandler{}).OnDeploy(mOp, &Spec{}, 0, nil); err != nil {
			t.Fatalf("modLv=%d OnDeploy: %v", tc.modLv, err)
		}
		(makotoHandler{}).OnSkillActivate(mOp, 1.0, false, &Verdict{})
		wantHP := 2000 * (1.0 + tc.wantMaxHP + tc.wantTraitH)
		if math.Abs(mOp.hp-wantHP) > 1e-6 {
			t.Fatalf("modLv=%d expected doll HP=%.1f, got %.1f", tc.modLv, wantHP, mOp.hp)
		}
	}
}
