package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func chdirWorktreeRootForFixtures(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(filepath.Join("fixtures", "roster_max_modelled.json")); err == nil {
		return
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	root := filepath.Dir(wd)
	if _, err := os.Stat(filepath.Join(root, "fixtures", "roster_max_modelled.json")); err != nil {
		t.Skipf("fixtures not found: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir root: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
}

type testEntityHandler struct {
	charID           string
	onEntityDeployFn func(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec) (bool, error)
	onSkillDeactFn   func(op *operator)
	onExitFn         func(op *operator, t float64, verdict *Verdict)
}

func (h *testEntityHandler) CharID() string { return h.charID }

func (h *testEntityHandler) OnEntityDeploy(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec) (bool, error) {
	if h.onEntityDeployFn != nil {
		return h.onEntityDeployFn(ctx, owner, req)
	}
	return false, nil
}

func (h *testEntityHandler) OnSkillDeactivate(op *operator) {
	if h.onSkillDeactFn != nil {
		h.onSkillDeactFn(op)
	}
}

func (h *testEntityHandler) OnExit(op *operator, t float64, verdict *Verdict) {
	if h.onExitFn != nil {
		h.onExitFn(op, t, verdict)
	}
}

func registerTestEntityHandler(t *testing.T, h *testEntityHandler) {
	t.Helper()
	registerOperatorHandler(h)
	t.Cleanup(func() {
		delete(operatorHandlers, h.charID)
	})
}

func baseEntityTestSpec() *Spec {
	return &Spec{
		Stage:      "test_entity",
		FPS:        30,
		MaxTime:    20.0,
		Life:       3,
		CostInit:   30,
		CostMax:    99,
		CostTime:   1.0,
		SpeedScale: 1.0,
		Retreats:   []RetreatSpec{},
		Spawns: []SpawnSpec{{
			Time:      15.0,
			Name:      "dummy",
			HP:        100,
			MoveSpeed: 1.0,
			Interval:  1.0,
			Legs: []LegSpec{{
				Kind:   "walk",
				Points: [][2]float64{{0, 0}, {5, 0}},
				Length: 5.0,
			}},
		}},
	}
}

func TestEntityActionsBuildSpecRoundTrip(t *testing.T) {
	chdirWorktreeRootForFixtures(t)
	if os.Getenv("RIOS_DATA") == "" {
		chdirRepoRoot(t)
	}
	roster := redeployRoster(t)

	// 1. Backward compatibility: without entity_deploys / skill_stops, JSON omits both keys.
	plainPlan := `{
		"stage": "main_01-07",
		"deploys": [{"operator": "能天使", "position": [3, 5], "direction": "Up"}]
	}`
	plainOut, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
		Plan:        json.RawMessage(plainPlan),
		Roster:      roster,
		AllowSkills: true,
	})
	if err != nil {
		t.Fatalf("BuildSpecFull plain failed: %v", err)
	}
	if len(plainOut.MissingKeys) != 0 {
		t.Fatalf("expected 0 MissingKeys, got %v", plainOut.MissingKeys)
	}
	plainRaw, err := json.Marshal(plainOut.Spec)
	if err != nil {
		t.Fatalf("marshal plain FullSpec: %v", err)
	}
	var plainMap map[string]json.RawMessage
	if err := json.Unmarshal(plainRaw, &plainMap); err != nil {
		t.Fatalf("unmarshal plain FullSpec map: %v", err)
	}
	if _, ok := plainMap["entity_deploys"]; ok {
		t.Fatalf("expected entity_deploys omitted when empty, got %s", plainMap["entity_deploys"])
	}
	if _, ok := plainMap["skill_stops"]; ok {
		t.Fatalf("expected skill_stops omitted when empty, got %s", plainMap["skill_stops"])
	}

	// 2. With entity_deploys & skill_stops: BuildSpecFull -> FullSpec -> JSON -> Spec preserves fields.
	actionPlan := `{
		"stage": "main_01-07",
		"deploys": [{"operator": "能天使", "position": [3, 5], "direction": "Up"}],
		"entity_deploys": [
			{"owner": "能天使", "position": [2, 3], "time": 1.5},
			{"owner": "能天使", "position": [4, 3], "time": 3.0}
		],
		"skill_stops": [
			{"operator": "能天使", "time": 5.5}
		]
	}`
	actionOut, err := BuildSpecFull("main_01-07", "", BuildSpecQuery{
		Plan:        json.RawMessage(actionPlan),
		Roster:      roster,
		AllowSkills: true,
	})
	if err != nil {
		t.Fatalf("BuildSpecFull with entity actions failed: %v", err)
	}
	if len(actionOut.MissingKeys) != 0 {
		t.Fatalf("expected 0 MissingKeys with entity actions, got %v", actionOut.MissingKeys)
	}
	if len(actionOut.Spec.EntityDeploys) != 2 {
		t.Fatalf("expected 2 EntityDeploys, got %d", len(actionOut.Spec.EntityDeploys))
	}
	if actionOut.Spec.EntityDeploys[0].Owner != "能天使" ||
		actionOut.Spec.EntityDeploys[0].OwnerCharID != "char_103_angel" ||
		actionOut.Spec.EntityDeploys[0].Position != [2]int{2, 3} ||
		actionOut.Spec.EntityDeploys[0].Time != 1.5 {
		t.Fatalf("unexpected EntityDeploys[0]: %+v", actionOut.Spec.EntityDeploys[0])
	}
	if len(actionOut.Spec.SkillStops) != 1 ||
		actionOut.Spec.SkillStops[0].Operator != "能天使" ||
		actionOut.Spec.SkillStops[0].Time != 5.5 {
		t.Fatalf("unexpected SkillStops: %+v", actionOut.Spec.SkillStops)
	}
	actionRaw, err := json.Marshal(actionOut.Spec)
	if err != nil {
		t.Fatalf("marshal action FullSpec: %v", err)
	}
	var wireSpec Spec
	if err := json.Unmarshal(actionRaw, &wireSpec); err != nil {
		t.Fatalf("unmarshal FullSpec into Spec: %v", err)
	}
	if len(wireSpec.EntityDeploys) != 2 || len(wireSpec.SkillStops) != 1 {
		t.Fatalf("wire Spec lost entity actions: deploys=%+v stops=%+v", wireSpec.EntityDeploys, wireSpec.SkillStops)
	}
	if wireSpec.EntityDeploys[1].OwnerCharID != "char_103_angel" || wireSpec.EntityDeploys[1].Position != [2]int{4, 3} {
		t.Fatalf("wire Spec EntityDeploys[1] mismatch: %+v", wireSpec.EntityDeploys[1])
	}
}

func TestGenericEntityDeployCostAndSlotsAndOwnerGuard(t *testing.T) {
	// Case A: Owner not on field at entity deploy time -> rejected, no cost spent.
	specGuard := baseEntityTestSpec()
	specGuard.CostInit = 10
	specGuard.CostTime = 0
	specGuard.Operators = []OperatorSpec{{
		CharID: "char_owner_guard", Name: "Owner", Cell: [2]int{0, 1}, MaxHP: 1000, BlockCnt: 1,
	}}
	specGuard.Deploys = []DeploySpec{{Time: 3.0, Index: 0, CharID: "char_owner_guard", Cost: 5}}
	specGuard.EntityDeploys = []EntityDeploySpec{{
		Time: 1.0, Owner: "Owner", OwnerCharID: "char_owner_guard", Position: [2]int{1, 0}, TokenKey: "guard_token", Cost: 4, DeploySlots: 1,
	}}
	vGuard, err := runSim(specGuard)
	if err != nil {
		t.Fatalf("runSim guard failed: %v", err)
	}
	if len(eventsOf(vGuard, "entity_deploy", "guard_token")) != 0 {
		t.Fatalf("expected guard_token not deployed before owner")
	}
	if len(vGuard.DeployRejected) == 0 || !strings.Contains(vGuard.DeployRejected[0][2].(string), "归属干员未在场") {
		t.Fatalf("expected owner-missing rejection, got %v", vGuard.DeployRejected)
	}

	// Case B: Cost denied for entity deploy.
	specCost := baseEntityTestSpec()
	specCost.CostInit = 10
	specCost.CostTime = 0
	specCost.Operators = []OperatorSpec{{
		CharID: "char_owner_cost", Name: "Owner", Cell: [2]int{0, 1}, MaxHP: 1000, BlockCnt: 1,
	}}
	specCost.Deploys = []DeploySpec{{Time: 0.0, Index: 0, CharID: "char_owner_cost", Cost: 7}}
	specCost.EntityDeploys = []EntityDeploySpec{{
		Time: 1.0, Owner: "Owner", OwnerCharID: "char_owner_cost", Position: [2]int{1, 0}, TokenKey: "costly_token", Cost: 5, DeploySlots: 1,
	}}
	vCost, err := runSim(specCost)
	if err != nil {
		t.Fatalf("runSim cost denied failed: %v", err)
	}
	if len(vCost.CostDenied) != 1 || vCost.CostDenied[0][1] != "costly_token" {
		t.Fatalf("expected CostDenied for costly_token, got %v", vCost.CostDenied)
	}
	if len(eventsOf(vCost, "entity_deploy", "costly_token")) != 0 {
		t.Fatalf("costly_token should not deploy when cost denied")
	}

	// Case C: DeployLimit enforcement with slot=1, slot=0 (device), and slot=2 (heavy summon).
	specLimit := baseEntityTestSpec()
	specLimit.DeployLimit = 2
	specLimit.CostInit = 50
	specLimit.CostTime = 0
	specLimit.Operators = []OperatorSpec{
		{CharID: "char_owner_limit", Name: "Owner", Cell: [2]int{0, 1}, MaxHP: 1000, BlockCnt: 1},
		{CharID: "char_extra_op", Name: "ExtraOp", Cell: [2]int{0, 2}, MaxHP: 1000, BlockCnt: 1},
	}
	specLimit.Deploys = []DeploySpec{
		{Time: 0.0, Index: 0, CharID: "char_owner_limit", Cost: 5},
		// At t=3.0: Owner (1) + slot1_token (1) = 2 == DeployLimit -> ExtraOp must be rejected!
		{Time: 3.0, Index: 1, CharID: "char_extra_op", Cost: 5},
	}
	specLimit.EntityDeploys = []EntityDeploySpec{
		// t=1.0: occupies 1 slot -> total = 2 (full)
		{Time: 1.0, Owner: "Owner", OwnerCharID: "char_owner_limit", Position: [2]int{1, 0}, TokenKey: "slot1_token", Cost: 5, DeploySlots: 1},
		// t=2.0: deploySlots=0 (device) -> allowed even when DeployLimit is full!
		{Time: 2.0, Owner: "Owner", OwnerCharID: "char_owner_limit", Position: [2]int{2, 0}, TokenKey: "device_zero", Cost: 3, DeploySlots: 0},
		// t=2.5: deploySlots=1 -> rejected because 2 + 1 > 2
		{Time: 2.5, Owner: "Owner", OwnerCharID: "char_owner_limit", Position: [2]int{3, 0}, TokenKey: "overflow_token", Cost: 3, DeploySlots: 1},
	}
	vLimit, err := runSim(specLimit)
	if err != nil {
		t.Fatalf("runSim deploy limit failed: %v", err)
	}
	if len(eventsOf(vLimit, "entity_deploy", "slot1_token")) != 1 {
		t.Fatalf("expected slot1_token deployed once, events=%v", vLimit.Events)
	}
	if len(eventsOf(vLimit, "entity_deploy", "device_zero")) != 1 {
		t.Fatalf("expected device_zero (deploySlots=0) deployed when limit full, events=%v", vLimit.Events)
	}
	if len(eventsOf(vLimit, "entity_deploy", "overflow_token")) != 0 {
		t.Fatalf("overflow_token should be rejected at deploy limit")
	}
	if len(eventsOf(vLimit, "deploy", "ExtraOp")) != 0 {
		t.Fatalf("ExtraOp should be blocked by summon occupying deploy slot")
	}
	if len(rejectionsOf(vLimit, "overflow_token")) != 1 || len(rejectionsOf(vLimit, "ExtraOp")) != 1 {
		t.Fatalf("expected rejections for overflow_token and ExtraOp, got %v", vLimit.DeployRejected)
	}

	// Verify onFieldCount directly with summon deploySlots weights (including 2-slot summon).
	field := map[string]*operator{
		"char_reg": {spec: OperatorSpec{CharID: "char_reg"}, hp: 100},
		"__sum_0":  {spec: OperatorSpec{CharID: "dev"}, hp: 100, isSummon: true, deploySlots: 0},
		"__sum_2":  {spec: OperatorSpec{CharID: "dragon"}, hp: 100, isSummon: true, deploySlots: 2},
		"__dead":   {spec: OperatorSpec{CharID: "dead"}, hp: 0, isSummon: true, deploySlots: 2},
	}
	if got := onFieldCount(field); got != 3 {
		t.Fatalf("expected onFieldCount=3 (1 regular + 0 device + 2 dragon), got %d", got)
	}
}

func TestEntityOwnerExitCleansUpSummonsAndBlocking(t *testing.T) {
	// Subcase A: Owner retreats -> summon is cleaned up, ExitHook fires, slot freed, enemy unblocked and leaks.
	ownerChar := "char_test_exit_retreat_owner"
	summonChar := "token_test_exit_retreat"
	ownerExits := 0
	summonExits := 0
	registerTestEntityHandler(t, &testEntityHandler{
		charID:   ownerChar,
		onExitFn: func(op *operator, tm float64, v *Verdict) { ownerExits++ },
	})
	registerTestEntityHandler(t, &testEntityHandler{
		charID:   summonChar,
		onExitFn: func(op *operator, tm float64, v *Verdict) { summonExits++ },
	})

	specRetreat := &Spec{
		Stage:       "test_retreat_cleanup",
		FPS:         30,
		MaxTime:     12.0,
		Life:        1,
		CostInit:    50,
		CostMax:     99,
		CostTime:    1.0,
		SpeedScale:  1.0,
		DeployLimit: 2,
		Operators: []OperatorSpec{
			{CharID: ownerChar, Name: "Owner", Cell: [2]int{0, 2}, MaxHP: 1000, BlockCnt: 1},
			{CharID: "char_replacement", Name: "Backup", Cell: [2]int{0, 3}, MaxHP: 1000, BlockCnt: 1},
		},
		Deploys: []DeploySpec{
			{Time: 0.0, Index: 0, CharID: ownerChar, Cost: 5},
			// Fails at t=2.0 because Owner(1) + Summon(1) == 2.
			{Time: 2.0, Index: 1, CharID: "char_replacement", Cost: 5},
			// Succeeds at t=5.0 after Owner retreats at t=4.0 (releasing both Owner and Summon!).
			{Time: 5.0, Index: 1, CharID: "char_replacement", Cost: 5},
		},
		EntityDeploys: []EntityDeploySpec{{
			Time:        0.5,
			Owner:       "Owner",
			OwnerCharID: ownerChar,
			Position:    [2]int{2, 0},
			TokenKey:    summonChar,
			DeploySlots: 1,
			Template: &OperatorSpec{
				CharID:   summonChar,
				Name:     "阻挡召唤物",
				MaxHP:    5000,
				BlockCnt: 1,
			},
		}},
		Retreats: []RetreatSpec{{Time: 4.0, Operator: "Owner"}},
		Spawns: []SpawnSpec{{
			Time:      1.0,
			Name:      "Runner",
			HP:        9999,
			ATK:       10,
			LifeCost:  1,
			MoveSpeed: 1.0,
			Interval:  1.0,
			Legs: []LegSpec{{
				Kind:   "walk",
				Points: [][2]float64{{0, 0}, {5, 0}},
				Length: 5.0,
			}},
		}},
	}
	vRetreat, err := runSim(specRetreat)
	if err != nil {
		t.Fatalf("runSim retreat cleanup failed: %v", err)
	}
	if ownerExits != 1 || summonExits != 1 {
		t.Fatalf("expected ownerExits=1 summonExits=1, got owner=%d summon=%d", ownerExits, summonExits)
	}
	if len(eventsOf(vRetreat, "entity_exit", "阻挡召唤物")) != 1 {
		t.Fatalf("expected entity_exit event for summon, got %v", vRetreat.Events)
	}
	deploysBackup := eventsOf(vRetreat, "deploy", "Backup")
	if len(deploysBackup) != 1 || deploysBackup[0] < 4.9 {
		t.Fatalf("expected Backup blocked at t=2.0 and deployed at t=5.0 after summon cleanup, got %v (rejected=%v)", deploysBackup, vRetreat.DeployRejected)
	}
	if vRetreat.Leaks != 1 {
		t.Fatalf("expected Runner unblocked after summon cleanup and leaked (Leaks=1), got Leaks=%d", vRetreat.Leaks)
	}

	// Subcase B: Owner dies -> summon auto-cleaned up immediately, blocking released, OperatorDeaths counts only owner.
	ownerDeathExits := 0
	summonDeathExits := 0
	ownerDeathChar := "char_test_death_owner"
	summonDeathChar := "token_test_death"
	registerTestEntityHandler(t, &testEntityHandler{
		charID:   ownerDeathChar,
		onExitFn: func(op *operator, tm float64, v *Verdict) { ownerDeathExits++ },
	})
	registerTestEntityHandler(t, &testEntityHandler{
		charID:   summonDeathChar,
		onExitFn: func(op *operator, tm float64, v *Verdict) { summonDeathExits++ },
	})

	specDeath := &Spec{
		Stage:         "test_death_cleanup",
		FPS:           30,
		MaxTime:       10.0,
		Life:          1,
		CostInit:      50,
		CostMax:       99,
		CostTime:      1.0,
		SpeedScale:    1.0,
		RangedEnemies: true,
		Retreats:      []RetreatSpec{},
		Operators: []OperatorSpec{{
			CharID: ownerDeathChar, Name: "FragileOwner", Cell: [2]int{1, 1}, MaxHP: 100, BlockCnt: 0,
		}},
		Deploys: []DeploySpec{{Time: 0.0, Index: 0, CharID: ownerDeathChar, Cost: 5}},
		EntityDeploys: []EntityDeploySpec{{
			Time:        0.2,
			Owner:       "FragileOwner",
			OwnerCharID: ownerDeathChar,
			Position:    [2]int{4, 0},
			TokenKey:    summonDeathChar,
			DeploySlots: 1,
			Template: &OperatorSpec{
				CharID:   summonDeathChar,
				Name:     "护卫棋子",
				MaxHP:    99999,
				BlockCnt: 1,
			},
		}},
		Spawns: []SpawnSpec{
			{
				Time:        0.5,
				Name:        "Slayer",
				HP:          9999,
				ATK:         500,
				ApplyWay:    "RANGED",
				AttackRange: 1.5,
				MoveSpeed:   0.5,
				Interval:    0.5,
				Legs: []LegSpec{{
					Kind:   "walk",
					Points: [][2]float64{{0, 1}, {2, 1}},
					Length: 2.0,
				}},
			},
			{
				Time:      0.5,
				Name:      "BlockedWalker",
				HP:        9999,
				ATK:       1,
				LifeCost:  1,
				MoveSpeed: 1.0,
				Interval:  1.0,
				Legs: []LegSpec{{
					Kind:   "walk",
					Points: [][2]float64{{0, 0}, {5, 0}},
					Length: 5.0,
				}},
			},
		},
	}
	vDeath, err := runSim(specDeath)
	if err != nil {
		t.Fatalf("runSim death cleanup failed: %v", err)
	}
	if ownerDeathExits != 1 || summonDeathExits != 1 {
		t.Fatalf("expected ownerDeathExits=1 summonDeathExits=1, got owner=%d summon=%d", ownerDeathExits, summonDeathExits)
	}
	if vDeath.OperatorDeaths != 1 {
		t.Fatalf("expected OperatorDeaths=1 (summon exit must not count as operator death), got %d", vDeath.OperatorDeaths)
	}
	if len(eventsOf(vDeath, "entity_exit", "护卫棋子")) != 1 {
		t.Fatalf("expected entity_exit event on owner death, got %v", vDeath.Events)
	}
	if vDeath.Leaks < 1 {
		t.Fatalf("expected BlockedWalker released after owner death cleanup, got Leaks=%d", vDeath.Leaks)
	}
}

func TestEntityCombatAttackHealAndRetreat(t *testing.T) {
	// Verify generic summon participates in normal attack, medic healing, and explicit retreat.
	spec := &Spec{
		Stage:      "test_summon_combat",
		FPS:        30,
		MaxTime:    10.0,
		Life:       3,
		CostInit:   50,
		CostMax:    99,
		CostTime:   1.0,
		SpeedScale: 1.0,
		Retreats:   []RetreatSpec{{Time: 6.0, Operator: "战车召唤物"}},
		Operators: []OperatorSpec{
			{CharID: "char_summoner", Name: "Summoner", Cell: [2]int{0, 2}, MaxHP: 1000, BlockCnt: 1},
			{CharID: "char_medic", Name: "Medic", Cell: [2]int{1, 1}, MaxHP: 1000, ATK: 200, AttackInterval: 1.0, Heals: true, BlockCnt: 1, Range: [][2]int{{1, 0}, {1, 1}}},
		},
		Deploys: []DeploySpec{
			{Time: 0.0, Index: 0, CharID: "char_summoner", Cost: 5},
			{Time: 0.0, Index: 1, CharID: "char_medic", Cost: 5},
		},
		EntityDeploys: []EntityDeploySpec{{
			Time:        0.0,
			Owner:       "Summoner",
			OwnerCharID: "char_summoner",
			Position:    [2]int{1, 0},
			DeploySlots: 1,
			Template: &OperatorSpec{
				CharID:         "token_combat",
				Name:           "战车召唤物",
				MaxHP:          2000,
				ATK:            300,
				AttackInterval: 1.0,
				DamageType:     "PHYSICAL",
				BlockCnt:       1,
				Range:          [][2]int{{1, 0}},
			},
		}},
		Spawns: []SpawnSpec{
			{
				Time:      1.0,
				Name:      "Target",
				HP:        600,
				ATK:       50,
				MoveSpeed: 1.0,
				Interval:  1.0,
				Legs: []LegSpec{{
					Kind:   "walk",
					Points: [][2]float64{{0, 0}, {5, 0}},
					Length: 5.0,
				}},
			},
			{
				Time:      8.0,
				Name:      "LateTarget",
				HP:        100,
				ATK:       10,
				LifeCost:  1,
				MoveSpeed: 1.0,
				Interval:  1.0,
				Legs: []LegSpec{{
					Kind:   "walk",
					Points: [][2]float64{{0, 0}, {5, 0}},
					Length: 5.0,
				}},
			},
		},
	}
	v, err := runSim(spec)
	if err != nil {
		t.Fatalf("runSim summon combat failed: %v", err)
	}
	if v.Kills != 1 {
		t.Fatalf("expected summon to kill Target (Kills=1), got Kills=%d DamageDealt=%.1f", v.Kills, v.DamageDealt)
	}
	if len(eventsOf(v, "retreat", "战车召唤物")) != 1 {
		t.Fatalf("expected summon explicit retreat event, got %v", v.Events)
	}
}

func TestEntityDeployerHandlerIntercept(t *testing.T) {
	const handlerCharID = "char_test_custom_entity_deployer"
	calls := 0
	var gotOwner *operator
	var gotReq EntityDeploySpec
	registerTestEntityHandler(t, &testEntityHandler{
		charID: handlerCharID,
		onEntityDeployFn: func(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec) (bool, error) {
			calls++
			gotOwner = owner
			gotReq = req
			if req.TokenKey == "intercept_me" {
				if !ctx.SpendCost(req.Cost) {
					ctx.RecordCostDenied(req.TokenKey, req.Cost)
					return true, nil
				}
				ctx.RecordEvent("custom_entity_deploy", req.TokenKey)
				return true, nil
			}
			// Return handled=false to verify fallback to generic summon deployment.
			return false, nil
		},
	})

	spec := baseEntityTestSpec()
	spec.CostInit = 20
	spec.CostTime = 0
	spec.Operators = []OperatorSpec{{
		CharID: handlerCharID, Name: "CustomOwner", Cell: [2]int{0, 1}, MaxHP: 1000, BlockCnt: 1,
	}}
	spec.Deploys = []DeploySpec{{Time: 0.0, Index: 0, CharID: handlerCharID, Cost: 5}}
	spec.EntityDeploys = []EntityDeploySpec{
		{Time: 1.0, Owner: "CustomOwner", OwnerCharID: handlerCharID, Position: [2]int{2, 1}, TokenKey: "intercept_me", Cost: 4, DeploySlots: 1},
		{Time: 2.0, Owner: "CustomOwner", OwnerCharID: handlerCharID, Position: [2]int{3, 1}, TokenKey: "fallback_token", Cost: 3, DeploySlots: 1},
	}

	v, err := runSim(spec)
	if err != nil {
		t.Fatalf("runSim EntityDeployer intercept failed: %v", err)
	}
	if calls != 2 {
		t.Fatalf("expected OnEntityDeploy called 2 times, got %d", calls)
	}
	if gotOwner == nil || gotOwner.spec.CharID != handlerCharID || gotReq.TokenKey != "fallback_token" {
		t.Fatalf("unexpected handler callback args: owner=%v req=%+v", gotOwner, gotReq)
	}
	if len(eventsOf(v, "custom_entity_deploy", "intercept_me")) != 1 {
		t.Fatalf("expected custom_entity_deploy event for intercept_me, got %v", v.Events)
	}
	if len(eventsOf(v, "entity_deploy", "intercept_me")) != 0 {
		t.Fatalf("intercept_me should not trigger generic entity_deploy")
	}
	if len(eventsOf(v, "entity_deploy", "fallback_token")) != 1 {
		t.Fatalf("expected fallback_token to fall back to generic entity_deploy, got %v", v.Events)
	}
}

func TestSkillStopsDeactivatesSkillAndTriggersHook(t *testing.T) {
	const stopCharID = "char_test_skill_stop"
	deactCalls := 0
	registerTestEntityHandler(t, &testEntityHandler{
		charID: stopCharID,
		onSkillDeactFn: func(op *operator) {
			deactCalls++
		},
	})

	spec := &Spec{
		Stage:      "test_skill_stop",
		FPS:        30,
		MaxTime:    6.0,
		Life:       3,
		CostInit:   50,
		CostMax:    99,
		CostTime:   1.0,
		SpeedScale: 1.0,
		Retreats:   []RetreatSpec{},
		Operators: []OperatorSpec{{
			CharID:         stopCharID,
			Name:           "Stopper",
			Cell:           [2]int{1, 0},
			MaxHP:          2000,
			ATK:            100,
			AttackInterval: 1.0,
			DamageType:     "TRUE",
			BlockCnt:       1,
			Range:          [][2]int{{1, 0}, {2, 0}},
			Skill: &SkillSpec{
				SPType:   spAuto,
				SPCost:   10,
				InitSP:   10,
				Infinite: true,
			},
			Active: &Profile{
				ATK:        100,
				DEF:        0,
				RES:        0,
				Interval:   1.0,
				DamageType: "TRUE",
				MaxTarget:  1,
				AtkScale:   5.0,
				HitCount:   1,
			},
		}},
		Deploys:    []DeploySpec{{Time: 0.0, Index: 0, CharID: stopCharID, Cost: 5, AutoSkill: true}},
		SkillStops: []SkillStopSpec{{Time: 2.0, Operator: "Stopper"}},
		Spawns: []SpawnSpec{{
			Time:      0.5,
			Name:      "Dummy",
			HP:        10000,
			MoveSpeed: 0.0,
			Interval:  10.0,
			Legs: []LegSpec{{
				Kind:   "static",
				Points: [][2]float64{{1, 0}},
			}},
		}},
	}

	v, err := runSim(spec)
	if err != nil {
		t.Fatalf("runSim SkillStops failed: %v", err)
	}
	if deactCalls != 1 {
		t.Fatalf("expected OnSkillDeactivate called once, got %d", deactCalls)
	}
	stops := eventsOf(v, "skill_stop", "Stopper")
	if len(stops) != 1 || stops[0] != 2.0 {
		t.Fatalf("expected skill_stop event at 2.0, got %v (all=%v)", stops, v.Events)
	}
	// Attack hits at t=1.0 (boosted 500), t=2.0 (stopped before attack -> 100), t=3.0 (100), t=4.0 (100), t=5.0 (100) => 900 total.
	// Without SkillStop, all 5 attacks would be 500 => 2500 total.
	if v.DamageDealt >= 1500 {
		t.Fatalf("expected SkillStop at t=2.0 to stop boosted attacks, got DamageDealt=%.1f", v.DamageDealt)
	}
}
