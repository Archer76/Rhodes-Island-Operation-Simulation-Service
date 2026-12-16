package main

import (
	"path/filepath"
	"testing"

	"rios-sim/app/account"
	"rios-sim/app/workspace"
)

func TestWorkspaceAPIRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "tui.json")
	api := &WorkspaceAPI{store: &workspace.ConfigStore{ConfigPathOverride: cfgPath}}

	if got := api.GetConfigPath(); got != cfgPath {
		t.Fatalf("expected config path %q, got %q", cfgPath, got)
	}
	target := filepath.Join(dir, "MyGuides")
	saved, err := api.SetGuidesDir(target)
	if err != nil {
		t.Fatalf("SetGuidesDir failed: %v", err)
	}
	if saved != target || api.GetGuidesDir() != target {
		t.Fatalf("guides dir mismatch: saved=%q got=%q", saved, api.GetGuidesDir())
	}
}

func TestSolverAPIPreviewAndLadder(t *testing.T) {
	api := NewSolverAPI()
	ladder := api.DepthLadder(8)
	if len(ladder) != 3 || ladder[0] != 4 || ladder[2] != 8 {
		t.Fatalf("unexpected ladder: %v", ladder)
	}

	roster := &account.RosterData{
		Source: "selftest",
		Operators: []account.RosterOperator{
			{CharID: "char_001", Name: "银灰", Elite: 2, Level: 90},
			{CharID: "char_002", Name: "能天使", Elite: 2, Level: 80},
		},
	}
	prev := api.PreviewPool([]string{"银灰"}, "only", roster)
	if len(prev.Pool) != 1 || prev.Pool[0] != "银灰" {
		t.Fatalf("unexpected pool preview: %+v", prev)
	}
}
