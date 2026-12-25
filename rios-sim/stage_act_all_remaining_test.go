package main

import (
	"testing"
)

func TestAll79OfficialActivitiesStagePackLoadSmoke(t *testing.T) {
	samples := []string{
		"act37side_01", "act36side_01", "act35side_01", "act17mini_01", "act34side_01",
		"easy_14-01", "act33side_01", "act32side_01", "act16mini_01", "act30side_01",
		"act29side_01", "act28side_01", "act27side_01", "act15mini_01", "act26side_01",
		"act25side_01", "act24side_01", "act14mini_01", "act23side_01", "act22side_01",
		"act21side_01", "act13mini_01", "act12mini_01", "act20side_01", "act11mini_01",
		"act19side_01", "act18side_01", "act17side_01", "act16side_01", "act10mini_01",
		"act15side_01", "act14side_01", "act13side_01", "act9mini_01", "act12side_01",
		"act8mini_01", "act7mini_01", "act18d3_01", "act18d0_01", "act16d5_01",
		"act17d0_01", "act15d5_01", "act15d0_01", "act13d5_01", "act13d0_01",
		"act12d0_01", "act11d0_01", "act10d5_01", "act9d0_01", "act5d0_01",
		"a003_01", "a001_01",
	}
	for _, stage := range samples {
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
