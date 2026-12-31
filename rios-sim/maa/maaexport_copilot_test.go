package maa

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"rios-sim/core"
)

func copilotJob(t *testing.T, p core.PlayPlan, opt MaaOptions) MaaJob {
	t.Helper()
	job, err := ToMaa(p, nil, handTable(), nil, opt)
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func TestCopilotSequentialGolden(t *testing.T) {
	p := automaticGoldenPlan()
	opt := MaaOptions{Difficulty: "NORMAL", Title: "测试", Details: "详情"}
	for i, d := range p.Deploys {
		opt.ActionTraces = append(opt.ActionTraces, core.ActionTrace{Kind: "deploy", Operator: d.Operator, OrderIndex: i, Time: float64(i + 1), Kills: i, Cost: 10})
	}
	job := copilotJob(t, p, opt)
	got, err := MarshalJob(job)
	if err != nil {
		t.Fatal(err)
	}
	if want := automaticGoldenFixture(t, "maajob_golden_noroster.json"); !bytes.Equal(got, want) {
		t.Fatal(firstDiff(got, want))
	}
}

func TestCopilotTimeline(t *testing.T) {
	p := core.PlayPlan{
		Deploys: []core.DeployOrder{
			{Operator: "玫兰莎", Skill: 1, AutoSkill: true, Position: [2]int{1, 2}, Direction: "Up", Time: ptr(2.25)},
			{Operator: "玫兰莎", Skill: 1, Position: [2]int{3, 4}, Direction: "Down", Time: ptr(90.0)},
		},
		Retreats:      []core.RetreatOrder{{Operator: "玫兰莎", Time: 10}},
		Skills:        []core.SkillOrder{{Operator: "玫兰莎", Time: 93}},
		DeviceSkills:  []core.DeviceSkillOrder{{Cell: [2]int{0, 0}, Time: 6}},
		EntityDeploys: []core.EntityDeployOrder{{Owner: "玫兰莎", Position: [2]int{4, 5}, Direction: "Left", Time: 5}},
		SkillStops:    []core.SkillStopOrder{{Operator: "玫兰莎", Time: 98}},
	}
	job := copilotJob(t, p, MaaOptions{BulletTime: ptr(false), EntityNames: map[int]string{0: "小车"}})
	if len(job.Opers) != 1 || job.Opers[0].SkillUsage != 1 || job.MinimumRequired != TacticalMinimumRequired {
		t.Fatalf("%+v", job)
	}
	var kinds []string
	var delays []int
	for _, a := range job.Actions {
		kinds = append(kinds, a.Type)
		delays = append(delays, a.PreDelay)
	}
	if !reflect.DeepEqual(kinds, []string{"Deploy", "Deploy", "Skill", "Retreat", "SkillUsage", "Deploy", "Skill", "Skill", "SpeedUp", "SkillDaemon"}) ||
		!reflect.DeepEqual(delays, []int{2250, 2750, 1000, 4000, 0, 80000, 3000, 5000, 0, 0}) {
		t.Fatalf("%v %v", kinds, delays)
	}
	a := job.Actions
	if a[1].Name != "小车" || a[1].Direction != "Left" || !reflect.DeepEqual(a[1].Location, []int{4, 5}) ||
		a[2].Name != "" || !reflect.DeepEqual(a[2].Location, []int{0, 0}) || a[3].Name != "玫兰莎" ||
		a[4].SkillUsage == nil || *a[4].SkillUsage != 0 || a[5].Direction != "Down" || !reflect.DeepEqual(a[5].Location, []int{3, 4}) || a[6].Name != "玫兰莎" {
		t.Fatalf("%+v", a)
	}
	blob, err := MarshalJob(job)
	if err != nil || !bytes.Contains(blob, []byte(`"skill_usage": 0`)) {
		t.Fatalf("%v %s", err, blob)
	}
}

func TestCopilotSnapshots(t *testing.T) {
	cell := [2]int{1, 2}
	p := core.PlayPlan{
		Deploys:       []core.DeployOrder{{Operator: "芬", Time: ptr(1.0), Direction: "Right"}},
		Skills:        []core.SkillOrder{{Operator: "芬", Time: 10}, {Operator: "芬", Time: 220}},
		DeviceSkills:  []core.DeviceSkillOrder{{Cell: cell, Time: 15}},
		Retreats:      []core.RetreatOrder{{Operator: "芬", Time: 220.125}},
		EntityDeploys: []core.EntityDeployOrder{{Owner: "芬", Position: cell, Time: 200}},
		SkillStops:    []core.SkillStopOrder{{Operator: "芬", Time: 220.05}},
	}
	traces := []core.ActionTrace{
		{Kind: "entity_deploy", Time: 200, Position: &cell, Operator: "小车", Direction: "Down", Kills: 20, Cost: 22},
		{Kind: "deploy", Time: 2, Operator: "芬", Cost: 12},
		{Kind: "skill", Time: 10, Operator: "芬", Cost: 14, CoolingCount: 2},
		{Kind: "device_skill", Time: 15, Position: &cell, Cost: 19, CostDelta: 5, CoolingCount: 2},
		{Kind: "skill", Time: 220, Operator: "芬", Kills: 20},
		{Kind: "retreat", Time: 220.125, Operator: "芬", Kills: 19, CoolingCount: 1},
	}
	job := copilotJob(t, p, MaaOptions{ActionTraces: traces, BulletTime: ptr(false)})
	a := job.Actions
	if traces[0].Time != 200 || len(a) != 9 || a[0].Costs != 12 || a[1].Cooling != 2 || a[2].CostChanges != 5 || a[2].Costs != 0 ||
		a[3].Kills != 20 || a[3].Name != "小车" || a[3].Direction != "Down" || a[4].Kills != 0 || a[4].PreDelay != 20000 ||
		a[5].PreDelay != 50 || a[6].PreDelay != 75 || a[6].Cooling != 0 || a[6].Kills != 0 {
		t.Fatalf("%+v", a)
	}
	for _, act := range a[:4] {
		if act.PreDelay != 0 {
			t.Fatalf("double wait %+v", act)
		}
	}
	// Never measure a DP increase from the pre-deploy balance.
	p.Skills = p.Skills[1:]
	traces = append(traces[:2], traces[3:]...)
	traces[2].CostDelta = 7
	a = copilotJob(t, p, MaaOptions{ActionTraces: traces}).Actions
	if a[1].Costs != 19 || a[1].CostChanges != 0 {
		t.Fatalf("%+v", a)
	}
}

func TestCopilotControls(t *testing.T) {
	p := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "芬", Direction: "Up", Time: ptr(2.0)}}, Skills: []core.SkillOrder{{Operator: "芬", Time: 10}}}
	opt := MaaOptions{SpeedUpTimes: []float64{6, 0}, BulletTime: ptr(true), DeployBulletTarget: "玫兰莎"}
	job := copilotJob(t, p, opt)
	a := job.Actions
	if job.MinimumRequired != BulletTimeMinimumRequired || len(a) != 7 || a[0].Type != "SpeedUp" ||
		a[1].Type != "BulletTime" || a[1].Name != "玫兰莎" || a[1].PreDelay != 1000 || a[2].PreDelay != 0 ||
		a[3].Type != "SpeedUp" || a[3].PreDelay != 2000 || a[4].Type != "BulletTime" || a[4].PreDelay != 4000 ||
		a[4].Name != a[5].Name || a[5].Type != "Skill" || a[6].Type != "SkillDaemon" {
		t.Fatalf("%+v", job)
	}
	job = copilotJob(t, p, MaaOptions{SpeedUpTimes: []float64{}})
	if len(job.Actions) != 3 || job.MinimumRequired != DefaultMinimumRequired {
		t.Fatalf("%+v", job)
	}
}

func TestCopilotGuards(t *testing.T) {
	if _, err := ToMaa(core.PlayPlan{}, nil, nil, nil, MaaOptions{}); !errors.Is(err, ErrNoDeploys) {
		t.Fatal(err)
	}
	p := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "芬", Time: ptr(1.0), Module: ptr("unknown"), ModuleLevel: ptr(1)}}}
	if _, err := ToMaa(p, nil, handTable(), nil, MaaOptions{}); !errors.Is(err, ErrModuleRequirement) {
		t.Fatal(err)
	}
}

func TestCopilotPartialTraceLocations(t *testing.T) {
	p := core.PlayPlan{Deploys: []core.DeployOrder{{Operator: "芬", Direction: "Right"}}}
	cell := [2]int{3, 2}
	job := copilotJob(t, p, MaaOptions{ActionTraces: []core.ActionTrace{
		{Kind: "skill", Position: &cell, Time: 3, Kills: 1},
		{Kind: "retreat", Position: &cell, Time: 5, Kills: 2},
	}})
	a := job.Actions
	if len(a) != 5 || a[0].Type != "Deploy" || a[1].Type != "Skill" || a[2].Type != "Retreat" ||
		!reflect.DeepEqual(a[1].Location, cell[:]) || !reflect.DeepEqual(a[2].Location, cell[:]) {
		t.Fatalf("%+v", a)
	}
}
