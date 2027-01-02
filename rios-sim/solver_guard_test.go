package main

import (
	"errors"
	"testing"
)

func TestCheckPureLowRarityGuard(t *testing.T) {
	chars, err := loadCharTable()
	if err != nil || len(chars) == 0 {
		t.Skipf("character table unavailable: %v", err)
	}

	// 1. Pure 3★ squad without support -> blocked.
	err = checkPureLowRarityGuard([]string{"芬", "克洛丝", "米格鲁", "芙蓉"}, "", chars)
	if !errors.Is(err, ErrPureLowRaritySquad) {
		t.Fatalf("pure 3★ without support: got %v, want ErrPureLowRaritySquad", err)
	}

	// 2. Pure 3★ squad WITH support -> allowed (beginner copy-guide flow).
	if err := checkPureLowRarityGuard([]string{"芬", "克洛丝", "米格鲁"}, "维什戴尔", chars); err != nil {
		t.Fatalf("pure 3★ with support should be allowed, got %v", err)
	}

	// 3. 3★ squad + 4★/6★ core without support -> allowed.
	if err := checkPureLowRarityGuard([]string{"芬", "克洛丝", "桃金娘"}, "", chars); err != nil {
		t.Fatalf("3★ + 4★ operator should be allowed, got %v", err)
	}
	if err := checkPureLowRarityGuard([]string{"芬", "克洛丝", "圣聆初雪"}, "", chars); err != nil {
		t.Fatalf("3★ + 6★ core should be allowed, got %v", err)
	}

	// 4. Empty squad -> allowed (handled by downstream empty-squad check).
	if err := checkPureLowRarityGuard(nil, "", chars); err != nil {
		t.Fatalf("empty squad should be allowed, got %v", err)
	}
}

func TestSolveWithProgressBlocksPureLowRaritySquad(t *testing.T) {
	chdirRepoRootForData(t)
	roster := writeTempRoster(t, `[{"name":"玫兰莎","charId":"char_208_melan","elite":1,"level":55,"potential":6}]`)
	_, err := SolveWithProgress("main_01-07", "", SolveQuery{
		Roster: roster, Operators: []string{"玫兰莎"}, PerOp: 2, MaxOps: 1,
	}, nil)
	if !errors.Is(err, ErrPureLowRaritySquad) {
		t.Fatalf("SolveWithProgress pure 3★ without support: got %v, want ErrPureLowRaritySquad", err)
	}
}
