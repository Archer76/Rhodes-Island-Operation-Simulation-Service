package main

import (
	"testing"
)

func TestActWave3StagePacksSmoke(t *testing.T) {
	for _, stage := range []string{
		"act49side_01", "act49side_08",
		"act48side_01", "act48side_08",
		"act47side_01", "act47side_08",
		"act46side_01", "act46side_08",
		"hard_16-01",
		"act45side_01", "act45side_08",
		"act44side_01", "act19mini_01", "act43side_01", "act42side_01",
		"hard_15-01", "act41side_01", "act18mini_01", "act40side_01",
		"act39side_01", "act38side_01",
	} {
		t.Run(stage, func(t *testing.T) {
			st, err := LoadStage(stage)
			if err != nil {
				t.Fatalf("LoadStage(%s): %v", stage, err)
			}
			if st.Map.Width <= 0 || len(st.Spawns) == 0 {
				t.Fatalf("unexpected empty stage %s", stage)
			}
		})
	}
}
