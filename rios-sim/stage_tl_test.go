package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"rios-sim/mech"
)

// RIOS_DB may point to akdb.sqlite or its containing directory.
func stagePackTestDir(fallback string) string {
	db := os.Getenv("RIOS_DB")
	if db == "" {
		return fallback
	}
	if filepath.Base(db) == "akdb.sqlite" {
		return filepath.Dir(db)
	}
	return db
}

type tlStageItem struct {
	ID         string
	Code       string
	Difficulty string
	Name       string
	LevelFile  string
	HasBoss    bool
}

var allTLStages = []tlStageItem{
	{ID: "act55side_tr01", Code: "TL-TR-1", Difficulty: "NORMAL", Name: "战争的艺术", LevelFile: "level_act55side_tr01.json"},
	{ID: "act55side_01", Code: "TL-1", Difficulty: "NORMAL", Name: "庸俗的实践", LevelFile: "level_act55side_01.json"},
	{ID: "act55side_02", Code: "TL-2", Difficulty: "NORMAL", Name: "孑遗的道路", LevelFile: "level_act55side_02.json"},
	{ID: "act55side_03", Code: "TL-3", Difficulty: "NORMAL", Name: "苦难的历程", LevelFile: "level_act55side_03.json"},
	{ID: "act55side_04", Code: "TL-4", Difficulty: "NORMAL", Name: "刻板的争论", LevelFile: "level_act55side_04.json"},
	{ID: "act55side_05", Code: "TL-5", Difficulty: "NORMAL", Name: "轰鸣的沉默", LevelFile: "level_act55side_05.json"},
	{ID: "act55side_06", Code: "TL-6", Difficulty: "NORMAL", Name: "元音的长度", LevelFile: "level_act55side_06.json"},
	{ID: "act55side_07", Code: "TL-7", Difficulty: "NORMAL", Name: "滚烫的双眸", LevelFile: "level_act55side_07.json"},
	{ID: "act55side_08", Code: "TL-8", Difficulty: "NORMAL", Name: "潮湿的火焰", LevelFile: "level_act55side_08.json"},
	{ID: "act55side_09", Code: "TL-9", Difficulty: "NORMAL", Name: "自由的黄昏", LevelFile: "level_act55side_09.json"},
	{ID: "act55side_10", Code: "TL-10", Difficulty: "NORMAL", Name: "活着的重量", LevelFile: "level_act55side_10.json", HasBoss: true},

	// 高难关卡 TL-EX-1 ~ TL-EX-8 (普通与突袭)
	{ID: "act55side_ex01", Code: "TL-EX-1", Difficulty: "NORMAL", Name: "致我的陛下……", LevelFile: "level_act55side_ex01.json"},
	{ID: "act55side_ex01", Code: "TL-EX-1", Difficulty: "FOUR_STAR", Name: "致我的陛下……", LevelFile: "level_act55side_ex01.json"},
	{ID: "act55side_ex02", Code: "TL-EX-2", Difficulty: "NORMAL", Name: "致拉·尼·苏沃林", LevelFile: "level_act55side_ex02.json"},
	{ID: "act55side_ex02", Code: "TL-EX-2", Difficulty: "FOUR_STAR", Name: "致拉·尼·苏沃林", LevelFile: "level_act55side_ex02.json"},
	{ID: "act55side_ex03", Code: "TL-EX-3", Difficulty: "NORMAL", Name: "致马特维", LevelFile: "level_act55side_ex03.json"},
	{ID: "act55side_ex03", Code: "TL-EX-3", Difficulty: "FOUR_STAR", Name: "致马特维", LevelFile: "level_act55side_ex03.json"},
	{ID: "act55side_ex04", Code: "TL-EX-4", Difficulty: "NORMAL", Name: "致谢尔戈·卡拉泽", LevelFile: "level_act55side_ex04.json"},
	{ID: "act55side_ex04", Code: "TL-EX-4", Difficulty: "FOUR_STAR", Name: "致谢尔戈·卡拉泽", LevelFile: "level_act55side_ex04.json"},
	{ID: "act55side_ex05", Code: "TL-EX-5", Difficulty: "NORMAL", Name: "致雷尔金", LevelFile: "level_act55side_ex05.json"},
	{ID: "act55side_ex05", Code: "TL-EX-5", Difficulty: "FOUR_STAR", Name: "致雷尔金", LevelFile: "level_act55side_ex05.json"},
	{ID: "act55side_ex06", Code: "TL-EX-6", Difficulty: "NORMAL", Name: "致雷德先生", LevelFile: "level_act55side_ex06.json"},
	{ID: "act55side_ex06", Code: "TL-EX-6", Difficulty: "FOUR_STAR", Name: "致雷德先生", LevelFile: "level_act55side_ex06.json"},
	{ID: "act55side_ex07", Code: "TL-EX-7", Difficulty: "NORMAL", Name: "致瓦伊凡小姑娘", LevelFile: "level_act55side_ex07.json"},
	{ID: "act55side_ex07", Code: "TL-EX-7", Difficulty: "FOUR_STAR", Name: "致瓦伊凡小姑娘", LevelFile: "level_act55side_ex07.json"},
	{ID: "act55side_ex08", Code: "TL-EX-8", Difficulty: "NORMAL", Name: "致……", LevelFile: "level_act55side_ex08.json", HasBoss: true},
	{ID: "act55side_ex08", Code: "TL-EX-8", Difficulty: "FOUR_STAR", Name: "致……", LevelFile: "level_act55side_ex08.json", HasBoss: true},

	// 突袭附加关 TL-S-1 ~ TL-S-4 (普通与突袭)
	{ID: "act55side_s01", Code: "TL-S-1", Difficulty: "NORMAL", Name: "雪辙", LevelFile: "level_act55side_sub-1-1.json"},
	{ID: "act55side_s01", Code: "TL-S-1", Difficulty: "FOUR_STAR", Name: "雪辙", LevelFile: "level_act55side_sub-1-1.json"},
	{ID: "act55side_s02", Code: "TL-S-2", Difficulty: "NORMAL", Name: "霜解", LevelFile: "level_act55side_sub-1-2.json"},
	{ID: "act55side_s02", Code: "TL-S-2", Difficulty: "FOUR_STAR", Name: "霜解", LevelFile: "level_act55side_sub-1-2.json"},
	{ID: "act55side_s03", Code: "TL-S-3", Difficulty: "NORMAL", Name: "日暖", LevelFile: "level_act55side_sub-1-3.json", HasBoss: true},
	{ID: "act55side_s03", Code: "TL-S-3", Difficulty: "FOUR_STAR", Name: "日暖", LevelFile: "level_act55side_sub-1-3.json", HasBoss: true},
	{ID: "act55side_s04", Code: "TL-S-4", Difficulty: "NORMAL", Name: "汛潮", LevelFile: "level_act55side_sub-1-4.json", HasBoss: true},
	{ID: "act55side_s04", Code: "TL-S-4", Difficulty: "FOUR_STAR", Name: "汛潮", LevelFile: "level_act55side_sub-1-4.json", HasBoss: true},
}

func TestSqliteResourcePackAct55Side(t *testing.T) {
	chdirRepoRootForData(t)

	dbRoot := stagePackTestDir("data")
	gamedataDir := os.Getenv("RIOS_DATA")
	if gamedataDir == "" {
		gamedataDir = filepath.Join("data", "gamedata")
	}
	enemyDBPath := filepath.Join(dbRoot, "enemydb_pure.sqlite")
	stagePackPath := filepath.Join(dbRoot, "stages_act55side.sqlite")

	// 1. 纯中央敌人库加载与核心敌人断言
	enemyLib, err := LoadPureEnemyLibrary(enemyDBPath)
	if err != nil {
		t.Fatalf("LoadPureEnemyLibrary failed: %v", err)
	}

	tlRequiredCoreEnemies := []string{
		"enemy_10253_dsjxb",
		"enemy_10254_dsjarc",
		"enemy_10255_dsjmgc",
		"enemy_10256_dsjsld",
		"enemy_10257_dsjtsz",
		"enemy_10258_dsjccs",
		"enemy_10259_dsjpgg",
		"enemy_10260_dsjzds",
		"enemy_10261_dsjcmd",
		"enemy_10261_dsjcmd_2",
		"enemy_10262_dsjred",
		"enemy_10263_dsjblk",
		"enemy_1602_blksnk",
		"enemy_1602_blksnk2",
		"enemy_1603_hlystp",
		"enemy_1603_hlystp2",
		"enemy_1112_emppnt_2",
		"enemy_3001_upeopl",
	}

	for _, eID := range tlRequiredCoreEnemies {
		if len(enemyLib.ByKey[eID]) == 0 {
			t.Fatalf("expected enemy %s in pure enemyLib, but not found", eID)
		}
	}
	t.Logf("Pure enemy library validated: %d total enemies, all act55side core enemies present", len(enemyLib.ByKey))

	// 2. 遍历测试全部 35 个战斗关卡档位装配与启用机制的端到端仿真
	for _, item := range allTLStages {
		t.Run("PackAndSim_"+item.Code+"_"+item.Difficulty, func(t *testing.T) {
			spec, err := LoadStageFromPack(stagePackPath, item.ID, item.Difficulty, enemyLib)
			if err != nil {
				t.Fatalf("LoadStageFromPack failed for %s (%s): %v", item.Code, item.Difficulty, err)
			}
			if spec.Life <= 0 {
				t.Fatalf("[%s] expected positive Life, got %d", item.Code, spec.Life)
			}
			if spec.CostInit < 0 {
				t.Fatalf("[%s] expected non-negative CostInit, got %.1f", item.Code, spec.CostInit)
			}
			if spec.DeployLimit <= 0 {
				t.Fatalf("[%s] expected positive DeployLimit, got %d", item.Code, spec.DeployLimit)
			}
			if len(spec.Spawns) == 0 {
				t.Fatalf("[%s] expected non-empty spawns from pack, got 0", item.Code)
			}
			if !containsStr(spec.Mechanisms, string(mech.Act55TrenchID)) {
				t.Fatalf("[%s %s] expected %s in Mechanisms, got %v", item.Code, item.Difficulty, mech.Act55TrenchID, spec.Mechanisms)
			}
			hasBoss := containsStr(spec.Mechanisms, string(mech.Act55BossID))
			if hasBoss != item.HasBoss {
				t.Fatalf("[%s %s] Act55BossID presence=%v, want=%v (mechs=%v)", item.Code, item.Difficulty, hasBoss, item.HasBoss, spec.Mechanisms)
			}

			// 保留全部机制与配置直接运行仿真（不得剥离 spec.Mechanisms / spec.MechConfig）
			spec.Life = 30
			spec.MaxTime = 20.0
			verdict, err := runSim(spec)
			if err != nil {
				t.Fatalf("[%s %s] runSim WITH mechanisms failed: %v", item.Code, item.Difficulty, err)
			}
			if verdict == nil {
				t.Fatalf("[%s %s] runSim returned nil verdict", item.Code, item.Difficulty)
			}
			if _, ok := verdict.MechState[string(mech.Act55TrenchID)]; !ok {
				t.Fatalf("[%s %s] expected MechState[%s] populated", item.Code, item.Difficulty, mech.Act55TrenchID)
			}
			if item.HasBoss {
				if _, ok := verdict.MechState[string(mech.Act55BossID)]; !ok {
					t.Fatalf("[%s %s] expected MechState[%s] populated", item.Code, item.Difficulty, mech.Act55BossID)
				}
			}
		})
	}

	// 3. 严格依赖断言测试（负向守卫）：当敌人库缺少关卡依赖敌人时，必须具名阻断
	t.Run("MissingEnemyStrictRefusal", func(t *testing.T) {
		incompleteLib := &EnemyLibrary{ByKey: make(map[string]map[int]*EnemyStats)}
		for k, v := range enemyLib.ByKey {
			if k != "enemy_10263_dsjblk" {
				incompleteLib.ByKey[k] = v
			}
		}

		// TL-3 (act55side_03) 依赖 enemy_10263_dsjblk
		_, err := LoadStageFromPack(stagePackPath, "act55side_03", "NORMAL", incompleteLib)
		if err == nil {
			t.Fatalf("expected failure when enemy_10263_dsjblk is missing, but got success")
		}
		if !strings.Contains(err.Error(), "enemy_10263_dsjblk") {
			t.Fatalf("expected error to name missing enemy enemy_10263_dsjblk, got: %v", err)
		}
	})

	// 4. 关键关卡长时段机制联动仿真验证（含翻板、暗阱、榴弹、活性源石、双首领）
	for _, key := range []struct {
		id   string
		diff string
		maxT float64
	}{
		{"act55side_01", "NORMAL", 45.0},
		{"act55side_04", "NORMAL", 45.0},
		{"act55side_ex04", "NORMAL", 45.0},
		{"act55side_ex06", "NORMAL", 45.0},
		{"act55side_10", "NORMAL", 90.0},
		{"act55side_ex08", "NORMAL", 60.0},
		{"act55side_s03", "NORMAL", 60.0},
		{"act55side_s04", "FOUR_STAR", 60.0},
	} {
		t.Run("LongSmokeWithMechs_"+key.id+"_"+key.diff, func(t *testing.T) {
			spec, err := LoadStageFromPack(stagePackPath, key.id, key.diff, enemyLib)
			if err != nil {
				t.Fatalf("LoadStageFromPack %s/%s failed: %v", key.id, key.diff, err)
			}
			spec.Life = 50
			spec.MaxTime = key.maxT
			verdict, err := runSim(spec)
			if err != nil {
				t.Fatalf("runSim %s/%s failed: %v", key.id, key.diff, err)
			}
			if verdict.SpawnsPlaced == 0 {
				t.Fatalf("%s/%s expected SpawnsPlaced > 0, got 0", key.id, key.diff)
			}
			t.Logf("%s/%s completed: SpawnsPlaced=%d, Events=%d, Leaks=%d, MechKeys=%d",
				key.id, key.diff, verdict.SpawnsPlaced, len(verdict.Events), verdict.Leaks, len(verdict.MechState))
		})
	}

	// 5. JSON / MechSpecBuild 同口径验证（与 SQLite 包对拍机制装配）
	t.Run("JsonMechSpecParity", func(t *testing.T) {
		for _, item := range []tlStageItem{
			{ID: "act55side_01", Difficulty: "NORMAL", LevelFile: "level_act55side_01.json", HasBoss: false},
			{ID: "act55side_10", Difficulty: "NORMAL", LevelFile: "level_act55side_10.json", HasBoss: true},
			{ID: "act55side_ex06", Difficulty: "NORMAL", LevelFile: "level_act55side_ex06.json", HasBoss: false},
			{ID: "act55side_ex08", Difficulty: "FOUR_STAR", LevelFile: "level_act55side_ex08.json", HasBoss: true},
			{ID: "act55side_s04", Difficulty: "FOUR_STAR", LevelFile: "level_act55side_sub-1-4.json", HasBoss: true},
		} {
			levelPath := filepath.Join(gamedataDir, "map.ark-nights.com", "levels", "activities", "act55side", item.LevelFile)
			out, err := BuildSpecFull(item.ID, levelPath, BuildSpecQuery{
				Difficulty: item.Difficulty,
				MaxTime:    20.0,
			})
			if err != nil {
				t.Fatalf("BuildSpecFull(%s) failed: %v", item.ID, err)
			}
			if !containsStr(out.Spec.Mechanisms, string(mech.Act55TrenchID)) {
				t.Fatalf("BuildSpecFull(%s) missing %s: %v", item.ID, mech.Act55TrenchID, out.Spec.Mechanisms)
			}
			if containsStr(out.Spec.Mechanisms, string(mech.Act55BossID)) != item.HasBoss {
				t.Fatalf("BuildSpecFull(%s) boss mechanism mismatch: %v", item.ID, out.Spec.Mechanisms)
			}
		}
	})

	// 6. 战壕地块（tile_trench）支持专项测试（高台/远程部署 + 敌人可通行）
	t.Run("TileTrenchProperties", func(t *testing.T) {
		st, err := LoadStageObjectFromPack(stagePackPath, "act55side_01", "NORMAL")
		if err != nil {
			t.Fatalf("LoadStageObjectFromPack(act55side_01) failed: %v", err)
		}

		trenchCount := 0
		for y := 0; y < st.Map.Height; y++ {
			for x := 0; x < st.Map.Width; x++ {
				tile := st.Map.Tiles[y][x]
				if tile.Key == "tile_trench" {
					trenchCount++
					if tile.DeployableMelee() {
						t.Fatalf("tile_trench at (%d, %d) must NOT be DeployableMelee", x, y)
					}
					if !tile.DeployableRanged() {
						t.Fatalf("tile_trench at (%d, %d) must be DeployableRanged", x, y)
					}
					if !st.Map.Walkable(x, y) {
						t.Fatalf("tile_trench at (%d, %d) must be Walkable for enemies", x, y)
					}
				}
			}
		}
		if trenchCount == 0 {
			t.Fatalf("expected tile_trench in act55side_01, got 0")
		}
	})

	// 7. 突袭词条 / 本地敌人覆盖 / 乘数 / hiddenGroup 专项断言
	t.Run("EX08AndRunesParity", func(t *testing.T) {
		specNorm, err := LoadStageFromPack(stagePackPath, "act55side_ex08", "NORMAL", enemyLib)
		if err != nil {
			t.Fatalf("LoadStageFromPack(ex08 NORMAL) failed: %v", err)
		}
		specHard, err := LoadStageFromPack(stagePackPath, "act55side_ex08", "FOUR_STAR", enemyLib)
		if err != nil {
			t.Fatalf("LoadStageFromPack(ex08 FOUR_STAR) failed: %v", err)
		}
		hasID := func(sp *Spec, id string) bool {
			for _, s := range sp.Spawns {
				if s.EnemyID == id {
					return true
				}
			}
			return false
		}
		if !hasID(specNorm, "enemy_1602_blksnk2") || hasID(specNorm, "enemy_1602_blksnk2_1") {
			t.Fatalf("ex08 NORMAL spawns wrong boss group")
		}
		if !hasID(specHard, "enemy_1602_blksnk2_1") || hasID(specHard, "enemy_1602_blksnk2") {
			t.Fatalf("ex08 FOUR_STAR spawns wrong boss group")
		}
		for _, s := range specHard.Spawns {
			if s.EnemyID == "enemy_1602_blksnk2_1" {
				if s.HP != 180000 {
					t.Fatalf("ex08 FOUR_STAR blksnk2_1 expected HP=180000, got %.1f", s.HP)
				}
				if s.ApplyWay != "RANGED" {
					t.Fatalf("ex08 FOUR_STAR blksnk2_1 expected ApplyWay=RANGED, got %s", s.ApplyWay)
				}
			}
		}
	})

	// 8. TUI 顶层 LoadStage 查询与 StageOptions 恢复
	t.Run("LoadStageTUIQuery", func(t *testing.T) {
		for _, q := range []string{"act55side_01", "TL-1", "act55side_10", "TL-10", "act55side_ex01", "TL-EX-1", "act55side_ex08", "TL-EX-8"} {
			st, err := LoadStage(q)
			if err != nil {
				t.Fatalf("LoadStage(%q) failed: %v", q, err)
			}
			if st.Map.Width <= 0 || st.Map.Height <= 0 {
				t.Fatalf("[%s] invalid map dimensions: %dx%d", q, st.Map.Width, st.Map.Height)
			}
			if len(st.Routes) == 0 {
				t.Fatalf("[%s] expected non-empty routes, got 0", q)
			}
			if len(st.Spawns) == 0 {
				t.Fatalf("[%s] expected non-empty spawns, got 0", q)
			}
		}
	})
}
