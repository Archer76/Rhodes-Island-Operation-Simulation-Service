package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMissingGamedataFileChecksEnemyDatabase(t *testing.T) {
	dir := t.TempDir()

	// 1. 两个文件都缺：先报 _level_index.json
	miss := missingGamedataFile(dir)
	if filepath.Base(miss) != "_level_index.json" {
		t.Fatalf("expected _level_index.json missing first, got %q", miss)
	}

	// 2. 只有 _level_index.json、缺 enemy_database.json：必须报 enemy_database.json
	idxPath := filepath.Join(dir, "gamedata", "_level_index.json")
	if err := os.MkdirAll(filepath.Dir(idxPath), 0o755); err != nil {
		t.Fatalf("mkdir gamedata: %v", err)
	}
	if err := os.WriteFile(idxPath, []byte(`{}`), 0o644); err != nil {
		t.Fatalf("write _level_index.json: %v", err)
	}

	miss = missingGamedataFile(dir)
	if filepath.Base(miss) != "enemy_database.json" {
		t.Fatalf("expected enemy_database.json missing, got %q", miss)
	}
	detail := dataMissDetail(dir, nil, miss)
	if !strings.Contains(detail, "enemy_database.json") {
		t.Fatalf("expected dataMissDetail to name enemy_database.json, got %q", detail)
	}

	// 3. 补齐 enemy_database.json 后：应判定就位
	enemyPath := filepath.Join(dir, "gamedata", "map.ark-nights.com", "levels", "enemydata", "enemy_database.json")
	if err := os.MkdirAll(filepath.Dir(enemyPath), 0o755); err != nil {
		t.Fatalf("mkdir enemydata: %v", err)
	}
	if err := os.WriteFile(enemyPath, []byte(`{"enemies":[]}`), 0o644); err != nil {
		t.Fatalf("write enemy_database.json: %v", err)
	}

	if got := missingGamedataFile(dir); got != "" {
		t.Fatalf("expected all required gamedata files present, got missing %q", got)
	}
}
