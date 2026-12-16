package main

import (
	"encoding/json"
	"math"
	"testing"

	"rios-sim/mechanisms"
)

func newTestEntityDeployContext(deployLimit int, initialCost float64) (*EntityDeployContext, *[]*operator, *Verdict, *float64) {
	ops := []*operator{}
	enemies := []*enemy{}
	onField := map[string]*operator{}
	verdict := &Verdict{}
	cost := initialCost
	seq := 0
	t := 0.0
	frame := 0
	spec := &Spec{
		DeployLimit: deployLimit,
		CostMax:     99,
	}
	sim := &simCtx{
		spec:    spec,
		time:    &t,
		frame:   &frame,
		cost:    &cost,
		ops:     &ops,
		enemies: &enemies,
		onField: onField,
		verdict: verdict,
	}
	ctx := &EntityDeployContext{
		Spec:    spec,
		T:       t,
		Frame:   frame,
		Cost:    &cost,
		Ops:     &ops,
		Enemies: &enemies,
		OnField: onField,
		Verdict: verdict,
		Sim:     sim,
		nextSeq: func() int {
			seq++
			return seq
		},
	}
	return ctx, &ops, verdict, &cost
}

func addTestOwner(ctx *EntityDeployContext, charID, name string, cell [2]int) *operator {
	op := &operator{
		spec: OperatorSpec{
			CharID:     charID,
			Name:       name,
			Cell:       cell,
			MaxHP:      2000,
			ATK:        600,
			DEF:        300,
			RES:        10,
			BlockCnt:   2,
			DamageType: "PHYSICAL",
		},
		hp:        2000,
		cell:      [2]float64{float64(cell[0]), float64(cell[1])},
		sim:       ctx.Sim,
		leftAt:    -1,
		deploySeq: ctx.nextSeq(),
	}
	*ctx.Ops = append(*ctx.Ops, op)
	ctx.OnField[charID] = op
	return op
}

func TestMechSummonForm_TokenResolutionAndBlackboard(t *testing.T) {
	chdirRepoRootForData(t)

	// 1. Resolve real token records from character_table.json
	bddg, err := ResolveMechTokenRecord("token_10063_buddy_bddg", 0, 1)
	if err != nil {
		t.Fatalf("ResolveMechTokenRecord buddy_bddg failed: %v", err)
	}
	if bddg.Name != "牙猎犬" || bddg.Position != "MELEE" || bddg.MaxHP != 865 || bddg.MaxDeployCount != 1 || bddg.RespawnTime != 60 || bddg.RangeID != "0-1" {
		t.Fatalf("unexpected buddy_bddg resolved record: %+v", bddg)
	}

	soul1, err := ResolveMechTokenRecord("token_10020_ling_soul1", 2, 90)
	if err != nil {
		t.Fatalf("ResolveMechTokenRecord ling_soul1 failed: %v", err)
	}
	if soul1.MaxHP <= 0 || soul1.ATK <= 0 || soul1.RangeID == "" {
		t.Fatalf("unexpected ling_soul1 resolved record: %+v", soul1)
	}

	if _, err := ResolveMechTokenRecord("token_does_not_exist", 0, 1); err == nil {
		t.Fatal("expected error for missing tokenKey")
	}

	// 2. Parse token blackboard keys with exact provenance
	bb := map[string]any{
		"max_token_cnt":              5.0,
		"token_max_deploy_cnt":       3.0,
		"token_cost":                 12.0,
		"token_duration":             25.0,
		"token_respawn_time":         15.0,
		"token_atk":                  0.2,
		"token_block_cnt":            1.0,
		"talent@skill_token_cnt_add": 1.0,
		"unrelated_key":              99.0,
	}
	parsed := ParseSummonBlackboard(bb)
	if parsed.MaxStock != 5 || parsed.InitialStock != 5 || parsed.MaxOnField != 3 ||
		!parsed.HasCostOverride || parsed.CostOverride != 12 || parsed.Lifespan != 25 ||
		parsed.RespawnTime != 15 || parsed.StatMods.ATKPct != 0.2 || parsed.StatMods.BlockDelta != 1 ||
		parsed.SkillStockAdd != 1 {
		t.Fatalf("unexpected parsed summon blackboard: %+v", parsed)
	}
	if len(parsed.ConsumedKeys) != 8 {
		t.Fatalf("expected 8 consumed keys, got %v", parsed.ConsumedKeys)
	}

	// 3. Build OperatorSpec with range footprint & owner stat inheritance
	ctx, _, _, _ := newTestEntityDeployContext(5, 50)
	owner := addTestOwner(ctx, "char_2023_ling", "令", [2]int{2, 2})
	spec, err := BuildTokenOperatorSpec(soul1, MechSummonStatMods{
		MaxHPPct:   0.10,
		ATKPct:     0.20,
		BlockDelta: 1,
	}, owner, [2]int{3, 2}, "Right")
	if err != nil {
		t.Fatalf("BuildTokenOperatorSpec failed: %v", err)
	}
	if math.Abs(spec.MaxHP-soul1.MaxHP*1.10) > 1e-6 || math.Abs(spec.ATK-soul1.ATK*1.20) > 1e-6 {
		t.Fatalf("stat scaling mismatch: got hp=%.2f atk=%.2f want hp=%.2f atk=%.2f", spec.MaxHP, spec.ATK, soul1.MaxHP*1.10, soul1.ATK*1.20)
	}
	if spec.BlockCnt != soul1.BlockCnt+1 || len(spec.Range) == 0 {
		t.Fatalf("block/range mismatch: block=%d range=%v", spec.BlockCnt, spec.Range)
	}
}

func TestMechSummonForm_SummonLifecycleAndLimits(t *testing.T) {
	ctx, _, verdict, cost := newTestEntityDeployContext(2, 20)
	owner := addTestOwner(ctx, "char_test_summoner", "测试召唤师", [2]int{1, 1})

	resolved := MechTokenResolved{
		TokenKey:       "token_test_drone",
		Name:           "测试召唤物",
		Position:       "MELEE",
		DamageType:     "PHYSICAL",
		MaxHP:          1500,
		ATK:            400,
		DEF:            200,
		AttackInterval: 1.5,
		BlockCnt:       1,
		Cost:           10,
	}
	pool, err := NewMechSummonPool(MechSummonConfig{
		TokenKey:            "token_test_drone",
		Resolved:            &resolved,
		InitialStock:        2,
		MaxStock:            3,
		MaxOnField:          2,
		DeploySlots:         1,
		RespawnCooldown:     5.0,
		Lifespan:            12.0,
		StockRegenInterval:  10.0,
		RefundStockOnRecall: true,
		RefundCostRatio:     0.5,
		DismissOnOwnerExit:  true,
	})
	if err != nil {
		t.Fatalf("NewMechSummonPool failed: %v", err)
	}

	// Tile elevation check: MELEE token rejected on highland
	highland := true
	ground := false
	ctx.T = 1.0
	if inst, err := pool.TryDeploy(ctx, owner, EntityDeploySpec{Owner: owner.spec.Name, Position: [2]int{2, 1}}, &highland); err != nil || inst != nil {
		t.Fatalf("expected highland rejection, got inst=%v err=%v", inst, err)
	}
	if len(verdict.DeployRejected) != 1 {
		t.Fatalf("expected 1 rejection recorded, got %d", len(verdict.DeployRejected))
	}

	// Valid deploy on ground: costs 10 DP, 1 stock, 1 deploy slot (total slots: owner 1 + summon 1 = 2/2)
	inst1, err := pool.TryDeploy(ctx, owner, EntityDeploySpec{Owner: owner.spec.Name, Position: [2]int{2, 1}, Direction: "Right"}, &ground)
	if err != nil || inst1 == nil {
		t.Fatalf("expected deploy success, got inst=%v err=%v", inst1, err)
	}
	if *cost != 10 || pool.Stock != 1 || pool.ActiveCount() != 1 || ctx.OnFieldSlots() != 2 {
		t.Fatalf("post-deploy state wrong: cost=%.1f stock=%d active=%d slots=%d", *cost, pool.Stock, pool.ActiveCount(), ctx.OnFieldSlots())
	}

	// Cooldown check at t=3.0 (NextDeployAt=6.0)
	ctx.T = 3.0
	if inst, err := pool.TryDeploy(ctx, owner, EntityDeploySpec{Owner: owner.spec.Name, Position: [2]int{3, 1}}, &ground); err != nil || inst != nil {
		t.Fatalf("expected cooldown rejection, got inst=%v err=%v", inst, err)
	}

	// Squad deploy limit check at t=7.0 (already 2/2 slots)
	ctx.T = 7.0
	if inst, err := pool.TryDeploy(ctx, owner, EntityDeploySpec{Owner: owner.spec.Name, Position: [2]int{3, 1}}, &ground); err != nil || inst != nil {
		t.Fatalf("expected deploy-limit rejection, got inst=%v err=%v", inst, err)
	}

	// Attach a blocked enemy to inst1, then let lifespan expire at t=13.0 (deployed at 1.0, lifespan 12.0)
	e := &enemy{hp: 500, blockedBy: inst1.Unit}
	inst1.Unit.blocking = []*enemy{e}

	ctx.T = 13.0
	if err := pool.Tick(ctx, owner, 10.0, 13.0); err != nil {
		t.Fatalf("Tick failed: %v", err)
	}
	if inst1.Alive || inst1.Unit.alive() || e.blockedBy != nil || pool.ActiveCount() != 0 || ctx.OnFieldSlots() != 1 {
		t.Fatalf("expiry cleanup failed: alive=%v unitAlive=%v blockedBy=%v active=%d slots=%d",
			inst1.Alive, inst1.Unit.alive(), e.blockedBy, pool.ActiveCount(), ctx.OnFieldSlots())
	}
	// Stock regenerated +1 from 10s Tick (1 -> 2)
	if pool.Stock != 2 {
		t.Fatalf("expected stock=2 after regen, got %d", pool.Stock)
	}

	// Deploy inst2 then recall it: refunds 1 stock and 50% DP (5 DP)
	inst2, err := pool.TryDeploy(ctx, owner, EntityDeploySpec{Owner: owner.spec.Name, Position: [2]int{2, 1}}, &ground)
	if err != nil || inst2 == nil {
		t.Fatalf("deploy inst2 failed: %v", err)
	}
	// Cost was 10 -> 0 after inst2 deploy; recall refunds 5 DP and 1 stock (1 -> 2)
	if !pool.Despawn(inst2, 15.0, cost, 99, verdict, "entity_recall", true) {
		t.Fatal("expected recall despawn to succeed")
	}
	if *cost != 5 || pool.Stock != 2 || pool.ActiveCount() != 0 {
		t.Fatalf("post-recall state wrong: cost=%.1f stock=%d active=%d", *cost, pool.Stock, pool.ActiveCount())
	}

	// Insufficient DP check (have 5, need 10)
	ctx.T = 20.0
	if inst, err := pool.TryDeploy(ctx, owner, EntityDeploySpec{Owner: owner.spec.Name, Position: [2]int{2, 1}}, &ground); err != nil || inst != nil {
		t.Fatalf("expected cost denied, got inst=%v err=%v", inst, err)
	}
	if len(verdict.CostDenied) != 1 {
		t.Fatalf("expected 1 CostDenied, got %d", len(verdict.CostDenied))
	}

	// Deploy with 0-slot device config: bypasses squad deploy limit even when limit is full
	*cost = 20
	ctx.Spec.DeployLimit = 1 // owner already occupies 1/1
	devicePool, err := NewMechSummonPool(MechSummonConfig{
		TokenKey:           "token_test_device",
		Resolved:           &resolved,
		InitialStock:       1,
		MaxStock:           1,
		MaxOnField:         1,
		DeploySlots:        0,
		DismissOnOwnerExit: true,
	})
	if err != nil {
		t.Fatalf("NewMechSummonPool device failed: %v", err)
	}
	devInst, err := devicePool.TryDeploy(ctx, owner, EntityDeploySpec{Owner: owner.spec.Name, Position: [2]int{2, 2}}, &ground)
	if err != nil || devInst == nil || ctx.OnFieldSlots() != 1 {
		t.Fatalf("0-slot device deploy failed: inst=%v err=%v slots=%d", devInst, err, ctx.OnFieldSlots())
	}

	// Owner exit dismisses active device
	devicePool.OnOwnerExit(25.0, verdict)
	if devInst.Alive || devInst.Unit.alive() {
		t.Fatal("expected device dismissed on owner exit")
	}
}

func TestMechSummonForm_TacticianAutoReviveAndFusion(t *testing.T) {
	// Part A: Tactician reinforcement auto-revive (e.g. token_10063_buddy_bddg resting 60s)
	ctx, _, verdict, _ := newTestEntityDeployContext(4, 50)
	owner := addTestOwner(ctx, "char_4215_buddy", "罗德岛隐秘队", [2]int{1, 1})
	dog := MechTokenResolved{
		TokenKey:   "token_10063_buddy_bddg",
		Name:       "牙猎犬",
		Position:   "MELEE",
		DamageType: "PHYSICAL",
		MaxHP:      1800,
		ATK:        500,
		BlockCnt:   1,
		Cost:       0,
	}
	tacPool, err := NewMechSummonPool(MechSummonConfig{
		TokenKey:           dog.TokenKey,
		Resolved:           &dog,
		InitialStock:       1,
		MaxStock:           1,
		MaxOnField:         1,
		DeploySlots:        0,
		AutoReviveSec:      60.0,
		DismissOnOwnerExit: true,
	})
	if err != nil {
		t.Fatalf("NewMechSummonPool tactician failed: %v", err)
	}
	ctx.T = 2.0
	inst, err := tacPool.TryDeploy(ctx, owner, EntityDeploySpec{Owner: owner.spec.Name, Position: [2]int{2, 1}, Direction: "Right"}, nil)
	if err != nil || inst == nil {
		t.Fatalf("tactician deploy failed: %v", err)
	}
	// Simulate defeat by enemy at t=10.0 (not retreated)
	inst.Unit.hp = 0
	inst.Unit.runExitCleanup(10.0, verdict)
	if inst.Alive || len(tacPool.PendingRevives) != 1 || tacPool.PendingRevives[0].ReviveAt != 70.0 {
		t.Fatalf("expected pending revive at 70.0, got alive=%v pending=%+v", inst.Alive, tacPool.PendingRevives)
	}
	// Tick at t=50.0: not ready yet
	ctx.T = 50.0
	if err := tacPool.Tick(ctx, owner, 1.0, 50.0); err != nil {
		t.Fatal(err)
	}
	if tacPool.ActiveCount() != 0 {
		t.Fatal("should not revive before t=70.0")
	}
	// Tick at t=70.0: auto-revives at tactical point [2,1]
	ctx.T = 70.0
	if err := tacPool.Tick(ctx, owner, 1.0, 70.0); err != nil {
		t.Fatal(err)
	}
	if tacPool.ActiveCount() != 1 || tacPool.ActiveInstances()[0].Cell != [2]int{2, 1} {
		t.Fatalf("expected auto-revived reinforcement at [2,1], got active=%d", tacPool.ActiveCount())
	}

	// Part B: Summon Fusion (融合成 / 高级形态)
	soul := MechTokenResolved{
		TokenKey:       "token_10020_ling_soul3",
		Name:           "弦惊",
		Position:       "MELEE",
		DamageType:     "PHYSICAL",
		MaxHP:          2500,
		ATK:            650,
		DEF:            300,
		AttackInterval: 1.5,
		BlockCnt:       2,
		Cost:           10,
	}
	fusionPool, err := NewMechSummonPool(MechSummonConfig{
		TokenKey:           soul.TokenKey,
		Resolved:           &soul,
		InitialStock:       3,
		MaxStock:           3,
		MaxOnField:         3,
		DeploySlots:        1,
		DismissOnOwnerExit: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx.T = 75.0
	s1, err := fusionPool.TryDeploy(ctx, owner, EntityDeploySpec{Owner: owner.spec.Name, Position: [2]int{3, 1}}, nil)
	if err != nil || s1 == nil {
		t.Fatalf("deploy s1 failed: %v", err)
	}
	s2, err := fusionPool.TryDeploy(ctx, owner, EntityDeploySpec{Owner: owner.spec.Name, Position: [2]int{4, 1}}, nil)
	if err != nil || s2 == nil {
		t.Fatalf("deploy s2 failed: %v", err)
	}
	s1.Unit.hp = 500 // damaged before fusion
	upgrade := MechSummonFusionUpgrade{
		NameSuffix:       "(高级)",
		ExtraDeploySlots: 1, // s1 goes from 1 -> 2 slots; s2 (1 slot) is consumed so net extra = 0
		HPMult:           2.0,
		ATKMult:          1.8,
		DEFMult:          1.5,
		BlockBonus:       2,
		HealToFull:       true,
		MaxFormLevel:     2,
	}
	if err := fusionPool.Fuse(ctx, s1, s2, upgrade, 76.0); err != nil {
		t.Fatalf("Fuse failed: %v", err)
	}
	if s2.Alive || !s1.Alive || s1.FormLevel != 2 || s1.DeploySlots != 2 || s1.Unit.spec.BlockCnt != 4 {
		t.Fatalf("unexpected post-fusion state: s1=%+v s2Alive=%v", s1, s2.Alive)
	}
	if math.Abs(s1.Unit.hp-5000) > 1e-6 || math.Abs(s1.Unit.spec.ATK-650*1.8) > 1e-6 {
		t.Fatalf("fusion stats mismatch: hp=%.1f atk=%.1f", s1.Unit.hp, s1.Unit.spec.ATK)
	}
}

func TestMechSummonForm_DollkeeperSubstitute(t *testing.T) {
	chdirRepoRootForData(t)

	// Parse real Bena (char_369_bena) trait + talent from character_table.json
	table, err := loadCharTable()
	if err != nil {
		t.Fatal(err)
	}
	var bena struct {
		Trait struct {
			Candidates []json.RawMessage `json:"candidates"`
		} `json:"trait"`
		Talents []json.RawMessage `json:"talents"`
	}
	if err := json.Unmarshal(table["char_369_bena"], &bena); err != nil {
		t.Fatal(err)
	}
	talents := resolveTalents(bena.Talents, 2, 80, 1)
	if len(talents) == 0 {
		t.Fatal("expected Bena E2 talent")
	}
	var traitCand struct {
		Desc string `json:"overrideDescripton"`
		BB   []struct {
			Key   string  `json:"key"`
			Value float64 `json:"value"`
		} `json:"blackboard"`
	}
	if err := json.Unmarshal(bena.Trait.Candidates[0], &traitCand); err != nil {
		t.Fatal(err)
	}
	traitBB := map[string]any{}
	for _, kv := range traitCand.BB {
		traitBB[kv.Key] = kv.Value
	}

	subSpec, ok := ParseSubstituteFromTraitAndTalent(traitCand.Desc, traitBB, talents[0].RawDescription, talents[0].Blackboard)
	if !ok || subSpec == nil {
		t.Fatal("ParseSubstituteFromTraitAndTalent failed for Bena")
	}
	if subSpec.Duration != 20.0 || subSpec.BlockCnt != 0 || subSpec.DamageType != "MAGIC" || subSpec.DamageResistance <= 0.35 {
		t.Fatalf("unexpected Bena substitute spec: %+v", subSpec)
	}

	// Simulate combat: main takes lethal hit -> switches to <替身> -> resists damage -> returns after 20s -> fatal in <替身> kills
	ctx, _, verdict, _ := newTestEntityDeployContext(3, 20)
	op := addTestOwner(ctx, "char_369_bena", "贝娜", [2]int{3, 2})
	op.spec.MaxHP = 2500
	op.hp = 400
	op.spec.BlockCnt = 2
	e := &enemy{hp: 1000, blockedBy: op}
	op.blocking = []*enemy{e}

	form := NewMechFormState(MechFormConfig{Substitute: subSpec})

	// 1. Fatal hit in main form is intercepted
	if !form.TryInterceptFatalDamage(op, 1000, 10.0, verdict) {
		t.Fatal("expected fatal damage interception in main form")
	}
	if !form.IsSubstitute || form.SubstituteRemaining != 20.0 || op.hp != 2500 || e.blockedBy != nil {
		t.Fatalf("substitute transition wrong: isSub=%v rem=%.1f hp=%.1f blockedBy=%v", form.IsSubstitute, form.SubstituteRemaining, op.hp, e.blockedBy)
	}
	if form.ModifyBlockCount(op.spec.BlockCnt) != 0 {
		t.Fatalf("substitute block count should be 0, got %d", form.ModifyBlockCount(op.spec.BlockCnt))
	}
	if dt, ok := form.OverrideDamageType(); !ok || dt != "MAGIC" {
		t.Fatalf("expected MAGIC damage type in substitute, got %q (%v)", dt, ok)
	}

	// 2. Physical & Magic damage reduced by damage_resistance; TRUE damage is NOT reduced
	physIn := form.ModifyIncomingDamage(1000, "PHYSICAL")
	if math.Abs(physIn-1000*(1-subSpec.DamageResistance)) > 1e-6 {
		t.Fatalf("unexpected reduced physical damage: %.2f", physIn)
	}
	if trueIn := form.ModifyIncomingDamage(1000, "TRUE"); trueIn != 1000 {
		t.Fatalf("TRUE damage must not be reduced by substitute resistance, got %.2f", trueIn)
	}

	// 3. After 20s, returns to main body with full HP and restored block
	form.Tick(op, 10.0, 20.0, verdict)
	if !form.IsSubstitute {
		t.Fatal("should still be substitute at +10s")
	}
	op.hp = 1200
	form.Tick(op, 10.0, 30.0, verdict)
	if form.IsSubstitute || op.hp != 2500 || form.ModifyBlockCount(op.spec.BlockCnt) != 2 {
		t.Fatalf("return to main failed: isSub=%v hp=%.1f block=%d", form.IsSubstitute, op.hp, form.ModifyBlockCount(op.spec.BlockCnt))
	}

	// 4. Force switch to substitute, then lethal hit while IN substitute is NOT intercepted
	if !form.ForceSwitchToSubstitute(op, 35.0, verdict) {
		t.Fatal("ForceSwitchToSubstitute failed")
	}
	if form.TryInterceptFatalDamage(op, 9999, 36.0, verdict) {
		t.Fatal("lethal damage while already in <替身> must NOT be intercepted")
	}
}

func TestMechSummonForm_ToggleStanceAndActivationVariants(t *testing.T) {
	chdirRepoRootForData(t)

	// Part A: Mountain S2 (skchr_f12yin_2) toggleable stance
	mMeta, err := SkillMetaFor("skchr_f12yin_2", 10)
	if err != nil {
		t.Fatal(err)
	}
	rangeID := ""
	if mMeta.RangeID != nil {
		rangeID = *mMeta.RangeID
	}
	stanceSpec, ok := ParseStanceFromSkill(mMeta.RawDescription, mMeta.Blackboard, rangeID)
	if !ok || stanceSpec == nil {
		t.Fatal("ParseStanceFromSkill failed for skchr_f12yin_2")
	}
	if stanceSpec.BlockCntDelta != 1 || !stanceSpec.AttacksAllBlocked || stanceSpec.HPRecoveryPerSecRatio <= 0 || stanceSpec.ATKPct <= 0 || stanceSpec.DEFPct >= 0 {
		t.Fatalf("unexpected Mountain S2 stance spec: %+v", stanceSpec)
	}

	ctx, _, verdict, _ := newTestEntityDeployContext(3, 20)
	mOp := addTestOwner(ctx, "char_264_f12yin", "山", [2]int{3, 2})
	mOp.spec.MaxHP = 2500
	mOp.hp = 1000
	mOp.spec.ATK = 600
	mOp.spec.DEF = 400
	mOp.spec.BlockCnt = 1

	mForm := NewMechFormState(MechFormConfig{Stance: stanceSpec})
	mForm.OnSkillActivate(mOp, 5.0, verdict)
	if !mForm.StanceActive || !math.IsInf(mOp.skillTimer, 1) || mForm.ModifyBlockCount(mOp.spec.BlockCnt) != 2 || !mForm.AttacksAllBlocked() {
		t.Fatalf("stance enter failed: active=%v timer=%v block=%d allBlk=%v",
			mForm.StanceActive, mOp.skillTimer, mForm.ModifyBlockCount(mOp.spec.BlockCnt), mForm.AttacksAllBlocked())
	}
	if math.Abs(mForm.ModifyATK(mOp, mOp.spec.ATK)-mOp.spec.ATK*(1+stanceSpec.ATKPct)) > 1e-6 {
		t.Fatalf("stance ATK mismatch: %.2f", mForm.ModifyATK(mOp, mOp.spec.ATK))
	}
	// Stance HP regen tick (1s -> +7% MaxHP = +175 HP)
	mForm.Tick(mOp, 1.0, 6.0, verdict)
	if math.Abs(mOp.hp-(1000+2500*stanceSpec.HPRecoveryPerSecRatio)) > 1e-6 {
		t.Fatalf("stance HP regen mismatch: got %.2f", mOp.hp)
	}
	// Attach 2 blocked enemies, then toggle stance off: 2nd enemy must be released!
	e1 := &enemy{hp: 500, blockedBy: mOp}
	e2 := &enemy{hp: 500, blockedBy: mOp}
	mOp.blocking = []*enemy{e1, e2}
	mForm.OnSkillActivate(mOp, 12.0, verdict)
	if mForm.StanceActive || mOp.skillActive || len(mOp.blocking) != 1 || e2.blockedBy != nil {
		t.Fatalf("stance exit failed: active=%v blocking=%d e2BlockedBy=%v", mForm.StanceActive, len(mOp.blocking), e2.blockedBy)
	}

	// Part B: Thorns S3 (skchr_thorns_3) second-and-subsequent activation variant
	tMeta, err := SkillMetaFor("skchr_thorns_3", 10)
	if err != nil {
		t.Fatal(err)
	}
	baseDur := 0.0
	if tMeta.Duration != nil {
		baseDur = *tMeta.Duration
	}
	vSpec, ok := ParseActivationVariantsFromSkill(tMeta.RawDescription, tMeta.Blackboard, baseDur)
	if !ok || vSpec == nil {
		t.Fatal("ParseActivationVariantsFromSkill failed for skchr_thorns_3")
	}
	if !vSpec.InfiniteOnVariant || vSpec.VariantATKPct <= vSpec.BaseATKPct || vSpec.VariantASPD <= vSpec.BaseASPD || len(vSpec.ConsumedKeys) < 3 {
		t.Fatalf("unexpected Thorns S3 variant spec: %+v", vSpec)
	}

	tOp := addTestOwner(ctx, "char_293_thorns", "棘刺", [2]int{4, 2})
	tOp.spec.ATK = 700
	tForm := NewMechFormState(MechFormConfig{Variant: vSpec})

	// 1st activation: finite 30s, base multipliers (no variant delta)
	tOp.skillActive = true
	tOp.skillTimer = 30.0
	tForm.OnSkillActivate(tOp, 15.0, verdict)
	if tForm.VariantActive || tOp.skillTimer != 30.0 || tForm.ExtraASPD() != 0 {
		t.Fatalf("1st activation should use base variant: active=%v timer=%.1f extraAspd=%.1f", tForm.VariantActive, tOp.skillTimer, tForm.ExtraASPD())
	}
	tForm.OnSkillDeactivate(tOp, 45.0, verdict)

	// 2nd activation: infinite duration, doubled ATK & ASPD bonuses!
	tOp.skillActive = true
	tOp.skillTimer = 30.0
	tForm.OnSkillActivate(tOp, 60.0, verdict)
	if !tForm.VariantActive || !math.IsInf(tOp.skillTimer, 1) {
		t.Fatalf("2nd activation should trigger infinite variant: active=%v timer=%v", tForm.VariantActive, tOp.skillTimer)
	}
	// Profile already has BaseATKPct (+0.6); ModifyATK adds (VariantATKPct - BaseATKPct) = +0.6 -> total 2.2x
	baseProfileATK := tOp.spec.ATK * (1 + vSpec.BaseATKPct)
	gotATK := tForm.ModifyATK(tOp, baseProfileATK)
	wantATK := tOp.spec.ATK * (1 + vSpec.VariantATKPct)
	if math.Abs(gotATK-wantATK) > 1e-6 {
		t.Fatalf("2nd activation ATK mismatch: got %.2f want %.2f", gotATK, wantATK)
	}
	if math.Abs(tForm.ExtraASPD()-(vSpec.VariantASPD-vSpec.BaseASPD)) > 1e-6 {
		t.Fatalf("2nd activation ASPD delta mismatch: got %.2f", tForm.ExtraASPD())
	}
}

func TestMechSummonForm_ZeroApproximationGapFilter(t *testing.T) {
	gaps := []mechanisms.Gap{
		{ID: "talent.summon_entity", Key: "tokenKey", RawValue: "token_10063_buddy_bddg"},
		{ID: "talent.summon_entity", Key: "tokenKey", RawValue: "token_other_unhandled"},
		{ID: "trait.form_switch", Key: "description", Description: "受到致命伤时不撤退，切换成<替身>作战"},
		{ID: "skill.form_switch", Key: "description", Description: "第二次及以后使用时持续时间无限"},
		{ID: "skill.variant", Key: "thorns_s_3[b].atk", RawValue: 1.2},
		{ID: "skill.variant", Key: "thorns_s_3[b].unhandled_key", RawValue: 9.0},
		{ID: "skill.displacement", Key: "force", RawValue: 1.0},
	}

	// Empty capabilities must claim ZERO gaps
	if rem := FilterSummonFormConsumedGaps(gaps, SummonFormGapCapabilities{}); len(rem) != len(gaps) {
		t.Fatalf("empty capabilities dropped gaps: got %d want %d", len(rem), len(gaps))
	}

	// Configured capabilities claim only exact matching backed gaps
	rem := FilterSummonFormConsumedGaps(gaps, SummonFormGapCapabilities{
		Summon: &MechSummonConfig{TokenKey: "token_10063_buddy_bddg"},
		Form: &MechFormConfig{
			Substitute: &MechSubstituteSpec{Duration: 20},
			Variant:    &MechActivationVariantSpec{Threshold: 2, ConsumedKeys: []string{"thorns_s_3[b].atk"}},
		},
	})
	if len(rem) != 3 {
		t.Fatalf("expected 3 unbacked gaps remaining (other token, unhandled variant key, displacement), got %d: %+v", len(rem), rem)
	}

	// Verify CustomSources round-trip helper for zero-collision spec wiring
	rawSummon, err := json.Marshal(MechSummonConfig{
		TokenKey:     "token_10063_buddy_bddg",
		InitialStock: 1,
		MaxStock:     1,
	})
	if err != nil {
		t.Fatal(err)
	}
	rawForm, err := json.Marshal(MechFormConfig{
		Substitute: &MechSubstituteSpec{Duration: 20, BlockCnt: 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	chdirRepoRootForData(t)
	pool, form, err := ParseOperatorSummonFormFromSpec(OperatorSpec{
		CustomSources: map[string]json.RawMessage{
			mechSummonCustomSourceKey: rawSummon,
			mechFormCustomSourceKey:   rawForm,
		},
	})
	if err != nil || pool == nil || form == nil || pool.Resolved.Name != "牙猎犬" {
		t.Fatalf("ParseOperatorSummonFormFromSpec round-trip failed: pool=%v form=%v err=%v", pool, form, err)
	}
}
