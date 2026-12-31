package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"rios-sim/mechanisms"
)

func overwriteSpec(t *testing.T, in *buildInputs, plan json.RawMessage, until float64) Spec {
	t.Helper()
	b, err := BuildSpecFull(in.level, "", BuildSpecQuery{
		inputs: in, Plan: plan, AllowDevices: true, AllowSkills: true, MaxTime: until,
	})
	if err != nil {
		t.Fatal(err)
	}
	var s Spec
	if err := json.Unmarshal(mustJSON(b.Spec), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// Strip just the selected boss's overrides in a fresh request-local stage.
func withoutBossOverwrite(t *testing.T, raw map[string]json.RawMessage, boss string) {
	t.Helper()
	var refs []map[string]json.RawMessage
	if err := json.Unmarshal(raw["enemyDbRefs"], &refs); err != nil {
		t.Fatal(err)
	}
	for _, ref := range refs {
		if bytes.Equal(ref["id"], mustJSON(boss)) {
			delete(ref, "overwrittenData")
			raw["enemyDbRefs"] = mustJSON(refs)
			return
		}
	}
	t.Fatalf("missing enemy reference %s", boss)
}

func TestEnemyOverwriteBlordThreshold(t *testing.T) {
	hook := mainVictoriaBattleHook{}
	ctx := &simCtx{verdict: &Verdict{}}
	cs := &victoriaCtxState{
		Cfg:       mainVictoriaConfig{Enabled: true, Chapter: 13, BlordAttackHPRatio: 0.25},
		OpEffects: map[*operator]*victoriaOpEffect{},
	}
	setCtxActState(ctx, mainVictoriaID, cs)
	boss := &enemy{sim: ctx, spec: SpawnSpec{EnemyID: blord2ID}}
	hook.OnEnemyInit(boss)
	first := &operator{sim: ctx, spec: OperatorSpec{Name: "A", MaxHP: 4000}, hp: 1000, probRNG: newProbRNG(42)}
	second := &operator{sim: ctx, spec: OperatorSpec{Name: "B", MaxHP: 4000}, hp: 1000}
	other := &operator{sim: ctx, spec: OperatorSpec{MaxHP: 4000}, hp: 1}
	ctx.ops = &[]*operator{first, second, other}
	first.blocking = []*enemy{boss}
	boss.blockedBy = first
	for _, op := range []*operator{second, first} {
		hook.OnEnemyAttackHit(boss, op, nil, ctx.verdict, 1)
		if !op.alive() {
			t.Fatal("exactly 25% must survive")
		}
	}
	hook.TickEnemies(ctx, gameLogicDT, 1+gameLogicDT)
	if first.alive() || second.alive() || boss.blockedBy != nil || !first.exitHookFired || first.retreated || first.probRNG.draws != 0 {
		t.Fatal("DoT crossing must kill, release the blocker and run exit cleanup without a random draw")
	}
	if !other.alive() || len(ctx.verdict.Events) != 2 || ctx.verdict.Events[0].Who != "A" || ctx.verdict.Events[1].Who != "B" {
		t.Fatalf("unexpected deaths: %v", ctx.verdict.Events)
	}
	other.hp = 4000
	hook.OnEnemyAttackHit(boss, other, nil, ctx.verdict, 2)
	hook.TickEnemies(ctx, 10, 12)
	other.hp = 1
	hook.TickEnemies(ctx, gameLogicDT, 12+gameLogicDT)
	if !other.alive() {
		t.Fatal("threshold survived DoT expiration")
	}
}

func TestEnemyOverwriteBlordParsing(t *testing.T) {
	for _, tc := range []struct {
		value   string
		want    float64
		invalid bool
	}{
		{"0", 0, false}, {"0.37", 0.37, false}, {"null", 0, true}, {"1.1", 0, true}, {"-1", 0, true},
	} {
		raw := json.RawMessage(`[{"id":"enemy_1547_blord","overwrittenData":{"talentBlackboard":[{"key":"Attack.attack@hp_ratio","value":1}]}},
			{"id":"enemy_1547_blord_2","useDb":true,"overwrittenData":{"talentBlackboard":[{"key":"Attack.attack@hp_ratio","value":` + tc.value + `}],"skills":[{"prefabKey":"BloodFog","blackboard":[{"key":"hp_ratio","value":1}]}]}}]`)
		got, err := blordAttackHPRatio(raw)
		if got != tc.want || (err != nil) != tc.invalid {
			t.Fatalf("ratio %s: got %v, err=%v", tc.value, got, err)
		}
	}
}

func TestEnemyOverwriteBlordProduction(t *testing.T) {
	for _, tc := range []struct {
		ratio  float64
		deaths int
	}{{0, 0}, {0.25, 1}} {
		in := newBuildInputs("hard_13-03", "", "")
		st, raw, err := in.stageData()
		if err != nil {
			t.Fatal(err)
		}
		// The throne's second form is a branch, not a scheduled wave.
		// Isolate its real action and extra route after the blocker deploys.
		if len(st.Branches["blord2"]) != 1 {
			t.Fatal("expected one blord2 branch action")
		}
		a := st.Branches["blord2"][0]
		st.Routes = st.ExtraRoutes
		st.Spawns = []EnemySpawn{{EnemyID: a.EnemyKey, Level: 1, Count: a.Count, RouteIndex: a.RouteIndex, PreDelay: 20}}
		if tc.ratio == 0 {
			withoutBossOverwrite(t, raw, blord2ID)
		}
		plan := json.RawMessage(`{"stage":"H13-3","deploys":[{"operator":"角峰","position":[3,7],"direction":"Right","elite":1,"level":60,"skill":1,"potential":1,"trust":100}]}`)
		s := overwriteSpec(t, in, plan, 27)
		var cfg mainVictoriaConfig
		if err := json.Unmarshal(s.MechConfig[mainVictoriaID], &cfg); err != nil {
			t.Fatal(err)
		}
		if len(s.Spawns) != 1 || s.Spawns[0].EnemyID != blord2ID || cfg.BlordAttackHPRatio != tc.ratio {
			t.Fatalf("want ratio=%v got=%v spawns=%d", tc.ratio, cfg.BlordAttackHPRatio, len(s.Spawns))
		}
		v, err := runSim(&s)
		if err != nil {
			t.Fatal(err)
		}
		if v.Deployed != 1 || v.OperatorDeaths != tc.deaths || mrCountEvents(v, "death") != tc.deaths {
			t.Errorf("ratio=%v deployed=%d deaths=%d events=%v", tc.ratio, v.Deployed, v.OperatorDeaths, v.Events)
		}
	}
}

func TestEnemyOverwriteBlordZeroProduction(t *testing.T) {
	for _, level := range []string{"main_14-18", "tough_14-18"} {
		in := newBuildInputs(level, "", "")
		_, raw, err := in.stageData()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(raw["enemyDbRefs"], []byte("Attack.attack@hp_ratio")) {
			t.Fatalf("%s missing explicit threshold", level)
		}
		s := overwriteSpec(t, in, nil, 5)
		if _, active := s.MechConfig[mainVictoriaID]; active {
			t.Fatalf("%s zero ratio activated unrelated chapter mechanics", level)
		}
		if _, err := runSim(&s); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEnemyOverwriteDeferredProduction(t *testing.T) {
	for _, tc := range []struct {
		level, boss, key string
		value            any
	}{
		{"act24side_09", "enemy_1537_mhrors", "SleepListener.check_point", 29.0},
		{"act29side_10", "enemy_1548_ltniak", "Reborn.revive_duration", 7.5},
		{"act29side_ex08", "enemy_1548_ltniak", "SwitchAudioType.type", "depressed"},
		{"act38side_10", "enemy_1560_cnvlap", "blink.l0", "(4,5)"},
		{"act42side_10", "enemy_1567_pope", "M2Reborn.max_respawn_cnt", 0.0},
	} {
		t.Run(tc.level, func(t *testing.T) {
			in := newBuildInputs(tc.level, "", "")
			_, raw, err := in.stageData()
			if err != nil {
				t.Fatal(err)
			}
			withoutBossOverwrite(t, raw, tc.boss)
			base := overwriteSpec(t, in, nil, 1)
			if _, exists := base.MechConfig[bossOverwriteGapsID]; exists {
				t.Fatal("unexpected gap without stage overrides")
			}
			var generic *mechanisms.IncompleteError
			if _, err := runSim(&base); !errors.As(err, &generic) || len(generic.Placeholders) != 1 || generic.Placeholders[0].Source != "activity" {
				t.Fatalf("expected generic activity gap without overrides, got %v", err)
			}
			s := overwriteSpec(t, newBuildInputs(tc.level, "", ""), nil, 1)
			v, err := runSim(&s)
			var incomplete *mechanisms.IncompleteError
			if v != nil || !errors.As(err, &incomplete) {
				t.Fatalf("expected no verdict and IncompleteError, got %v, %v", v, err)
			}
			for _, g := range incomplete.Placeholders {
				if g.SourceID == tc.boss && g.Key == tc.key && g.RawValue == tc.value && g.Status == "unimplemented" {
					return
				}
			}
			t.Fatalf("missing gap %s=%v: %v", tc.key, tc.value, err)
		})
	}
}
