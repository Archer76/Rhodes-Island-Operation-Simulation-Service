package solver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"

	"rios-sim/app/account"
	"rios-sim/app/runtimeenv"
	"rios-sim/mechanisms"
)

func TestDepthLadder(t *testing.T) {
	cases := []struct {
		limit int
		want  []int
	}{
		{0, []int{4, 6, 8, 10, 12}},
		{3, []int{3}},
		{7, []int{4, 6, 7}},
		{8, []int{4, 6, 8}},
		{15, []int{4, 6, 8, 10, 12}},
	}
	for _, tc := range cases {
		if got := DepthLadder(tc.limit); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("DepthLadder(%d) = %v, want %v", tc.limit, got, tc.want)
		}
	}
}

func TestCheckMechanismGapsOnlyBlocksSelectedResult(t *testing.T) {
	gap := mechanisms.Gap{ID: "skill:test", Status: "unimplemented", Source: "skill", Key: "k", Reason: "r"}
	// 完整结果上排除候选的占位不应阻断导出
	blocked, gaps := CheckMechanismGaps("complete", []mechanisms.Gap{gap}, json.RawMessage(`{"won":true}`), json.RawMessage(`{}`))
	if blocked || len(gaps) != 0 {
		t.Fatalf("expected unblocked, got blocked=%v gaps=%v", blocked, gaps)
	}
	// incomplete 结果应阻断导出并返回缺口
	blocked, gaps = CheckMechanismGaps("incomplete", []mechanisms.Gap{gap}, nil, nil)
	if !blocked || len(gaps) != 1 {
		t.Fatalf("expected blocked with 1 gap, got blocked=%v gaps=%v", blocked, gaps)
	}
}

func TestLadderPeer(t *testing.T) {
	mode := os.Getenv("RIOS_APP_SOLVER_PEER")
	if mode == "" {
		return
	}
	var req struct {
		Spec struct {
			MaxOps int `json:"max_ops"`
		} `json:"spec"`
	}
	_ = json.NewDecoder(os.Stdin).Decode(&req)
	fmt.Fprintln(os.Stderr, `{"type":"solve_progress","progress":{"request_id":1,"phase":"evaluating","depth":1,"max_depth":4,"evaluated":1,"completed":1,"total":2}}`)
	if req.Spec.MaxOps == 4 {
		// 第一轮返回完整 2 星解
		fmt.Println(`{"id":1,"ok":true,"solve":{"status":"complete","ok":true,"stars":2,"evaluated":5,"plan":{"deploys":[]},"verdict":{"won":true,"leaks":1}}}`)
	} else {
		// 第二轮返回 incomplete，不应覆盖第一轮完整解
		fmt.Println(`{"id":1,"ok":true,"solve":{"status":"incomplete","ok":false,"stars":0,"evaluated":9,"placeholders":[{"id":"skill:x","status":"unimplemented","source":"skill","key":"k","reason":"r"}]}}`)
	}
	os.Exit(0)
}

func TestRunLadderPreservesEarlierCompletePlan(t *testing.T) {
	t.Setenv("RIOS_APP_SOLVER_PEER", "ladder")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	svc := &Service{Client: runtimeenv.NewCustomEngineClient(exe, []string{"-test.run=^TestLadderPeer$"}, "")}
	var events []SolveEvent
	out, err := svc.RunLadder(context.Background(), 42, SolveParams{
		LevelID: "main_01-07",
		Ladder:  []int{4, 6},
	}, func(ev SolveEvent) {
		events = append(events, ev)
	})
	if err != nil {
		t.Fatalf("RunLadder error: %v", err)
	}
	if out.Status != "complete" || out.Stars != 2 {
		t.Fatalf("expected preserved complete 2-star plan, got %+v", out)
	}
	if len(events) < 4 {
		t.Fatalf("expected round_start/progress/round_done/finished events, got %d", len(events))
	}
}

func TestBuildPoolEnsuresBalancedProfessions(t *testing.T) {
	ops := make([]account.RosterOperator, 0, 40)
	// 25 名精二 90 级纯输出（术师）
	for i := 0; i < 25; i++ {
		ops = append(ops, account.RosterOperator{
			CharID:     fmt.Sprintf("char_dps_%02d", i),
			Name:       fmt.Sprintf("输出%02d", i),
			Profession: "CASTER",
			Elite:      2,
			Level:      90,
		})
	}
	// 医疗/先锋/重装/辅助均为精二 60 级，过去会被 SortByLevelDesc 全部挤出 24 人池
	addGroup := func(prof string, cn string, n int) {
		for i := 0; i < n; i++ {
			ops = append(ops, account.RosterOperator{
				CharID:     fmt.Sprintf("char_%s_%02d", prof, i),
				Name:       fmt.Sprintf("%s%02d", cn, i),
				Profession: prof,
				Elite:      2,
				Level:      60,
			})
		}
	}
	addGroup("MEDIC", "医疗", 5)
	addGroup("PIONEER", "先锋", 4)
	addGroup("TANK", "重装", 4)
	addGroup("SUPPORT", "辅助", 3)

	roster := &account.RosterData{Source: "selftest", Operators: ops}
	pool, _ := BuildPool(nil, "auto", roster)
	if len(pool) != AutoPool {
		t.Fatalf("expected pool size %d, got %d", AutoPool, len(pool))
	}
	byName := map[string]string{}
	for _, op := range ops {
		byName[op.Name] = op.Profession
	}
	counts := map[string]int{}
	for _, n := range pool {
		counts[byName[n]]++
	}
	if counts["MEDIC"] < 4 || counts["PIONEER"] < 3 || counts["TANK"] < 3 || counts["SUPPORT"] < 2 {
		t.Fatalf("expected balanced utility quotas (MEDIC>=4, PIONEER>=3, TANK>=3, SUPPORT>=2), got %v", counts)
	}
}
