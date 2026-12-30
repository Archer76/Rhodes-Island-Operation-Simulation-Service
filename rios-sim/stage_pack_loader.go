package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

// LoadPureEnemyLibrary 从提纯后的 SQLite 敌人库加载所有敌人战斗面板与黑板
func LoadPureEnemyLibrary(dbPath string) (*EnemyLibrary, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("打开纯敌人库失败 (%s): %w", dbPath, err)
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT enemy_id, level, max_hp, atk, def, res, move_speed,
		       attack_interval, block_cnt, life_cost, taunt_level,
		       mass_level, is_flying, range_radius, blackboard, skills
		FROM enemy_stats
	`)
	if err != nil {
		return nil, fmt.Errorf("查询敌人属性表失败: %w", err)
	}
	defer rows.Close()

	lib := &EnemyLibrary{ByKey: make(map[string]map[int]*EnemyStats)}

	for rows.Next() {
		var enemyID string
		var level int
		var maxHP, atk, defVal, resVal, moveSpeed, atkInterval, rangeRadius float64
		var blockCnt, lifeCost, tauntLvl, massLvl int
		var isFlying bool
		var bbJSON, skillsJSON string

		err := rows.Scan(
			&enemyID, &level, &maxHP, &atk, &defVal, &resVal, &moveSpeed,
			&atkInterval, &blockCnt, &lifeCost, &tauntLvl,
			&massLvl, &isFlying, &rangeRadius, &bbJSON, &skillsJSON,
		)
		if err != nil {
			return nil, fmt.Errorf("读取敌人数据行失败: %w", err)
		}

		hp := maxHP
		attack := atk
		defense := defVal
		magicRes := resVal
		ms := moveSpeed
		interval := atkInterval
		radius := rangeRadius
		weight := float64(massLvl)
		cost := float64(lifeCost)

		st := &EnemyStats{
			EnemyID:          enemyID,
			Level:            level,
			Name:             enemyID,
			MaxHP:            &hp,
			Atk:              &attack,
			Defense:          &defense,
			MagicRes:         &magicRes,
			MoveSpeed:        &ms,
			BaseAttackTime:   &interval,
			RangeRadius:      &radius,
			Weight:           &weight,
			LifePointReduce:  &cost,
			TauntLevel:       float64(tauntLvl),
			IsFlying:         isFlying,
			ApplyWay:         "MELEE",
			Immunities:       map[string]bool{},
			TalentBlackboard: map[string]any{},
			Skills:           []any{},
		}
		if isFlying {
			st.ApplyWay = "FLY"
		}

		if bbJSON != "" && bbJSON != "{}" {
			var bb map[string]any
			if err := json.Unmarshal([]byte(bbJSON), &bb); err == nil {
				st.TalentBlackboard = bb
			}
		}

		if skillsJSON != "" && skillsJSON != "[]" {
			var sks []any
			if err := json.Unmarshal([]byte(skillsJSON), &sks); err == nil {
				st.Skills = sks
			}
		}

		st.DeriveBlackboardFields()

		if _, ok := lib.ByKey[enemyID]; !ok {
			lib.ByKey[enemyID] = make(map[int]*EnemyStats)
		}
		lib.ByKey[enemyID][level] = st
	}

	return lib, nil
}

// LoadStageFromPack 从活动关卡包 SQLite 数据库加载特定关卡，并严格校验敌人库依赖
func LoadStageFromPack(packPath string, stageID string, difficulty string, enemyLib *EnemyLibrary) (*Spec, error) {
	db, err := sql.Open("sqlite", packPath)
	if err != nil {
		return nil, fmt.Errorf("打开活动关卡包失败 (%s): %w", packPath, err)
	}
	defer db.Close()

	if difficulty == "" {
		difficulty = "NORMAL"
	}

	var code, name, mechsJSON, mechConfigJSON, reqEnemiesJSON string
	var mapW, mapH, life, deployLimit, fps int
	var costInit, costMax, costTime, speedScale float64

	row := db.QueryRow(`
		SELECT code, name, map_width, map_height, life, cost_init, cost_max,
		       cost_time, deploy_limit, speed_scale, fps, mechanisms,
		       mech_config, required_enemies
		FROM stage
		WHERE stage_id = ? AND difficulty = ?
	`, stageID, difficulty)

	err = row.Scan(
		&code, &name, &mapW, &mapH, &life, &costInit, &costMax,
		&costTime, &deployLimit, &speedScale, &fps, &mechsJSON,
		&mechConfigJSON, &reqEnemiesJSON,
	)
	if err != nil {
		return nil, fmt.Errorf("关卡包中未找到关卡 [%s] 难度 [%s]: %w", stageID, difficulty, err)
	}

	// 1. 解析机制配置（含可选 runes，用于与 JSON 加载同口径的乘区与本地敌人支持）
	spec := &Spec{
		Stage:       stageID,
		Life:        life,
		DeployLimit: deployLimit,
		CostInit:    costInit,
		CostMax:     costMax,
		CostTime:    costTime,
		SpeedScale:  speedScale,
		FPS:         fps,
		MechConfig:  make(map[string]json.RawMessage),
	}

	if mechsJSON != "" {
		_ = json.Unmarshal([]byte(mechsJSON), &spec.Mechanisms)
	}
	var stageRunes []Rune
	if mechConfigJSON != "" {
		var mc map[string]json.RawMessage
		if err := json.Unmarshal([]byte(mechConfigJSON), &mc); err == nil {
			for k, v := range mc {
				spec.MechConfig[k] = v
			}
			if rawRunes, ok := mc["runes"]; ok && len(rawRunes) > 0 {
				_ = json.Unmarshal(rawRunes, &stageRunes)
			}
		}
	}
	muls := ParseRuneMuls(stageRunes, difficulty)

	// 2. 读取出怪表并收集本地敌人覆盖数据
	type packSpawnRow struct {
		enemyID  string
		time     float64
		level    int
		routeIdx int
		owData   string
	}
	spawnRows, err := db.Query(`
		SELECT enemy_id, time, level, route_index, overwritten_data
		FROM stage_spawns
		WHERE stage_id = ? AND difficulty = ?
		ORDER BY spawn_index ASC
	`, stageID, difficulty)
	if err != nil {
		return nil, fmt.Errorf("读取关卡出怪表失败: %w", err)
	}
	defer spawnRows.Close()

	var packSpawns []packSpawnRow
	spawnOwByEnemy := map[string]string{}
	for spawnRows.Next() {
		var r packSpawnRow
		var owData sql.NullString
		if err := spawnRows.Scan(&r.enemyID, &r.time, &r.level, &r.routeIdx, &owData); err != nil {
			return nil, fmt.Errorf("读取出怪行失败: %w", err)
		}
		if owData.Valid {
			r.owData = strings.TrimSpace(owData.String)
			if r.owData != "" && spawnOwByEnemy[r.enemyID] == "" {
				spawnOwByEnemy[r.enemyID] = r.owData
			}
		}
		packSpawns = append(packSpawns, r)
	}

	// 3. 严格依赖断言：校验所有需要的敌人是否存在于中央敌人库（允许 useDb:false 本地敌人凭 prefabKey 校验）
	var requiredEnemies []string
	if reqEnemiesJSON != "" {
		_ = json.Unmarshal([]byte(reqEnemiesJSON), &requiredEnemies)
	}

	var missingEnemies []string
	for _, eID := range requiredEnemies {
		if enemyLib != nil && enemyLib.ByKey != nil && len(enemyLib.ByKey[eID]) > 0 {
			continue
		}
		if owRaw := spawnOwByEnemy[eID]; owRaw != "" {
			var owMap map[string]json.RawMessage
			if uerr := json.Unmarshal([]byte(owRaw), &owMap); uerr == nil && len(owMap) > 0 {
				prefab := asStringRaw(owMap["prefabKey"])
				if prefab == "" || (enemyLib != nil && enemyLib.ByKey != nil && len(enemyLib.ByKey[prefab]) > 0) {
					continue
				}
			}
		}
		missingEnemies = append(missingEnemies, eID)
	}
	if len(missingEnemies) > 0 {
		sort.Strings(missingEnemies)
		return nil, fmt.Errorf("关卡 [%s (%s)] 依赖中央敌人库中缺失的敌人: [%s]，严禁静默伪造或占位放行",
			code, stageID, strings.Join(missingEnemies, ", "))
	}

	for _, rowItem := range packSpawns {
		enemyID := rowItem.enemyID
		spawnTime := rowItem.time
		level := rowItem.level

		var stats *EnemyStats
		if rowItem.owData != "" {
			var owMap map[string]json.RawMessage
			if uerr := json.Unmarshal([]byte(rowItem.owData), &owMap); uerr == nil && len(owMap) > 0 && enemyLib != nil {
				ovStats, owErr := enemyLib.WithOverwrite(enemyID, level, owMap)
				if owErr != nil {
					return nil, fmt.Errorf("应用关卡本地/覆盖敌人 [%s] 失败: %w", enemyID, owErr)
				}
				stats = ovStats
			}
		}
		if stats == nil && enemyLib != nil {
			if atStats, atErr := enemyLib.At(enemyID, level); atErr == nil {
				stats = atStats
			}
		}
		if len(muls) > 0 && stats != nil {
			stats = ApplyAttrMuls(stats, muls)
			stats, _ = ApplyBBMuls(stats, muls)
		}

		hp := 1000.0
		if stats != nil && stats.MaxHP != nil {
			hp = *stats.MaxHP
		}
		atk := 100.0
		if stats != nil && stats.Atk != nil {
			atk = *stats.Atk
		}
		defVal := 0.0
		if stats != nil && stats.Defense != nil {
			defVal = *stats.Defense
		}
		resVal := 0.0
		if stats != nil && stats.MagicRes != nil {
			resVal = *stats.MagicRes
		}
		ms := 1.0
		if stats != nil && stats.MoveSpeed != nil {
			ms = *stats.MoveSpeed
		}
		interval := 1.0
		if stats != nil && stats.BaseAttackTime != nil {
			interval = *stats.BaseAttackTime
		}
		radius := 1.0
		if stats != nil && stats.RangeRadius != nil {
			radius = *stats.RangeRadius
		}
		cost := 1
		if stats != nil && stats.LifePointReduce != nil {
			cost = int(*stats.LifePointReduce)
		} else if stats != nil && stats.NotCountInTotal {
			cost = 0
		}
		weight := 0.0
		if stats != nil && stats.Weight != nil {
			weight = *stats.Weight
		}

		immunities := map[string]bool{}
		if stats != nil {
			for k, v := range stats.Immunities {
				immunities[k] = v
			}
		}
		enemyName := enemyID
		if enemyLib != nil {
			enemyName = enemyLib.Name(enemyID)
		}
		if enemyName == enemyID && stats != nil && stats.Name != "" {
			enemyName = stats.Name
		}
		applyWay := "MELEE"
		if stats != nil && stats.ApplyWay != "" {
			applyWay = stats.ApplyWay
		}
		sp := SpawnSpec{
			Time:            spawnTime,
			Name:            enemyName,
			EnemyID:         enemyID,
			Level:           level,
			HP:              hp,
			ATK:             atk,
			DEF:             defVal,
			RES:             resVal,
			MoveSpeed:       ms,
			Interval:        interval,
			AttackRange:     radius,
			Weight:          weight,
			LifeCost:        cost,
			NotCountInTotal: stats != nil && stats.NotCountInTotal,
			DamageType:      "physical",
			ApplyWay:        applyWay,
			AttackTimes:     1,
			Immunities:      immunities,
			CountVisibility: &CountVisibility{Hidden: false, Camouflage: false},
		}
		if stats != nil {
			sp.PatriotRebornDuration, sp.ManfredDisableDuration = bossTalentDurations(stats)
			sp.IsFlying = stats.IsFlying
			sp.AttackSpeed = stats.AttackSpeed
			sp.TauntLevel = int(stats.TauntLevel)
			sp.KillCost = stats.KillCost
			sp.RawSources = cloneEnemySources(stats.RawSources)
			if stats.IntrinsicCountVisibility != nil {
				sp.IntrinsicCountVisibility = stats.IntrinsicCountVisibility
			}
			if lt, ok := stats.LevelType.(string); ok {
				sp.LevelType = lt
			}
			if stats.EpDamageResistance != nil {
				sp.EpDamageResistance = *stats.EpDamageResistance
			}
			if stats.EpResistance != nil {
				sp.EpResistance = *stats.EpResistance
			}
		}
		if base, _ := act56BaseKind(enemyID); base == act56EnemyDctwch {
			sp.IsFlying = true
			sp.ApplyWay = "RANGED"
			sp.DamageType = "magic"
		} else if base == act56EnemyDctapm || base == act56EnemyDctmst {
			sp.ApplyWay = "RANGED"
		} else if base == act56EnemyDctthf {
			sp.LifeCost = 0
		}

		spec.Spawns = append(spec.Spawns, sp)
	}

	hydratePackedBossData(spec, difficulty)
	return spec, nil
}

// Older SQLite packs omit extraRoutes, branches and some skill rows. Retain
// their combat stats and rune overrides, filling only the missing boss data
// from the same stage. If unavailable, bossMechanismGaps blocks simulation.
func hydratePackedBossData(spec *Spec, difficulty string) {
	needed := false
	for i := range spec.Spawns {
		switch spec.Spawns[i].EnemyID {
		case "enemy_1553_lrdead_2", "enemy_1554_lrtsia", "enemy_1572_folchr", "enemy_1591_mutwin", "enemy_1595_agbmes", act56EnemyDctwch:
			needed = true
		}
	}
	if !needed {
		return
	}
	out, err := BuildSpecFull(spec.Stage, "", BuildSpecQuery{Difficulty: difficulty})
	if err != nil {
		return
	}
	for _, key := range []string{act1MainID, act3MainID, act4MainID, act53ID} {
		if raw := out.Spec.MechConfig[key]; len(raw) > 0 {
			spec.MechConfig[key] = raw
		}
	}
	type spawnKey struct {
		id   string
		time float64
	}
	byKey := map[spawnKey][]int{}
	for i := range spec.Spawns {
		sp := &spec.Spawns[i]
		key := spawnKey{sp.EnemyID, sp.Time}
		byKey[key] = append(byKey[key], i)
	}
	for _, row := range out.Spec.Spawns {
		id, _ := row["enemy_id"].(string)
		tm, _ := row["time"].(float64)
		key := spawnKey{id, tm}
		indices := byKey[key]
		if len(indices) == 0 {
			continue
		}
		sp := &spec.Spawns[indices[0]]
		byKey[key] = indices[1:]
		sp.BossWave, _ = row["boss_wave"].(int)
		if branches, ok := row["boss_branches"].(map[string][]SpawnSpec); ok {
			sp.BossBranches = branches
			sp.RawSources, _ = row["raw_sources"].([]EnemyRawSource)
		}
	}
}

// LoadStageObjectFromPack 从活动关卡包还原标准 *Stage 结构体，供 TUI load/solve 与几何剪枝使用
func LoadStageObjectFromPack(packPath string, query string, difficulty string) (*Stage, error) {
	db, err := sql.Open("sqlite", packPath)
	if err != nil {
		return nil, fmt.Errorf("打开关卡包失败 (%s): %w", packPath, err)
	}
	defer db.Close()

	if difficulty == "" {
		difficulty = "NORMAL"
	}

	var stageID, code, name, mechConfigJSON string
	var mapW, mapH, life, deployLimit int
	var costInit, costMax, costTime, speedScale float64

	row := db.QueryRow(`
		SELECT stage_id, code, name, map_width, map_height, life, cost_init, cost_max,
		       cost_time, deploy_limit, speed_scale, COALESCE(mech_config, '')
		FROM stage
		WHERE (stage_id = ? OR code = ?)
		ORDER BY CASE WHEN stage_id = ? THEN 0 ELSE 1 END,
		         CASE WHEN difficulty = ? THEN 0 ELSE 1 END
		LIMIT 1
	`, query, query, query, difficulty)

	err = row.Scan(&stageID, &code, &name, &mapW, &mapH, &life, &costInit, &costMax,
		&costTime, &deployLimit, &speedScale, &mechConfigJSON)
	if err != nil {
		return nil, fmt.Errorf("关卡包 (%s) 中未找到关卡 [%s]: %w", packPath, query, err)
	}

	var stageRunes []Rune
	routeModes := map[string]string{}
	if mechConfigJSON != "" {
		var mc map[string]json.RawMessage
		if uerr := json.Unmarshal([]byte(mechConfigJSON), &mc); uerr == nil {
			if rawRunes, ok := mc["runes"]; ok && len(rawRunes) > 0 {
				_ = json.Unmarshal(rawRunes, &stageRunes)
			}
			if rawModes, ok := mc["route_modes"]; ok && len(rawModes) > 0 {
				_ = json.Unmarshal(rawModes, &routeModes)
			}
		}
	}

	// 1. 地图网格恢复
	tiles := make([][]Tile, mapH)
	for y := 0; y < mapH; y++ {
		tiles[y] = make([]Tile, mapW)
	}

	tileRows, err := db.Query(`
		SELECT col, row, tile_key, buildable_type
		FROM stage_tiles
		WHERE stage_id = ? AND difficulty = ?
		ORDER BY row ASC, col ASC
	`, stageID, difficulty)
	if err == nil {
		defer tileRows.Close()
		for tileRows.Next() {
			var col, row int
			var k, b string
			if scanErr := tileRows.Scan(&col, &row, &k, &b); scanErr == nil {
				if row >= 0 && row < mapH && col >= 0 && col < mapW {
					passable := "NONE"
					if k != "tile_hole" && k != "tile_wall" && k != "tile_fence_bound" && k != "tile_forbidden" && k != "tile_act56side_dream_wall" {
						passable = "ALL"
					}
					// 战壕地块：保持真实 buildable_type（RANGED；受禁格影响时可为 NONE），敌人可通行（ALL）
					if k == "tile_trench" {
						passable = "ALL"
						if b == "" {
							b = "RANGED"
						}
					}
					tiles[row][col] = Tile{
						Key:       k,
						Buildable: b,
						Passable:  passable,
					}
				}
			}
		}
	}

	// 2. 路线恢复
	var routes []Route
	routeRows, err := db.Query(`
		SELECT route_index, start_col, start_row, end_col, end_row, checkpoints
		FROM stage_routes
		WHERE stage_id = ? AND difficulty = ?
		ORDER BY route_index ASC
	`, stageID, difficulty)
	if err == nil {
		defer routeRows.Close()
		for routeRows.Next() {
			var rIdx int
			var cpJSON string
			var sx, sy, ex, ey float64
			if scanErr := routeRows.Scan(&rIdx, &sx, &sy, &ex, &ey, &cpJSON); scanErr == nil {
				mode := "WALK"
				if m, ok := routeModes[fmt.Sprintf("%d", rIdx)]; ok && m != "" {
					mode = m
				}
				rt := Route{
					Index: rIdx,
					Mode:  mode,
					Start: [2]int{int(sx), int(sy)},
					End:   [2]int{int(ex), int(ey)},
				}
				if cpJSON != "" && cpJSON != "[]" {
					var rawCPs []struct {
						Type any     `json:"type"`
						Time float64 `json:"time"`
						Col  float64 `json:"col"`
						Row  float64 `json:"row"`
					}
					if err := json.Unmarshal([]byte(cpJSON), &rawCPs); err == nil {
						for _, cp := range rawCPs {
							ctype := fmt.Sprintf("%v", cp.Type)
							var posPtr *[2]int
							if ctype == "MOVE" || ctype == "APPEAR_AT_POS" {
								p := [2]int{int(cp.Col), int(cp.Row)}
								posPtr = &p
							}
							rt.Checkpoints = append(rt.Checkpoints, Checkpoint{
								Type:     ctype,
								Position: posPtr,
								Wait:     cp.Time,
							})
						}
					}
				}
				routes = append(routes, rt)
			}
		}
	}

	// 3. 出怪恢复
	var spawns []EnemySpawn
	localEnemies := map[string]map[string]json.RawMessage{}
	spawnRows, err := db.Query(`
		SELECT enemy_id, time, level, route_index, overwritten_data
		FROM stage_spawns
		WHERE stage_id = ? AND difficulty = ?
		ORDER BY spawn_index ASC
	`, stageID, difficulty)
	if err == nil {
		defer spawnRows.Close()
		for spawnRows.Next() {
			var eID string
			var t float64
			var lvl, rIdx int
			var owData sql.NullString
			if scanErr := spawnRows.Scan(&eID, &t, &lvl, &rIdx, &owData); scanErr == nil {
				sp := EnemySpawn{
					EnemyID:       eID,
					Count:         1,
					Interval:      0,
					RouteIndex:    rIdx,
					Level:         lvl,
					PreDelay:      t,
					FragmentStart: t,
				}
				spawns = append(spawns, sp)
				if owData.Valid && strings.TrimSpace(owData.String) != "" {
					if _, exists := localEnemies[eID]; !exists {
						var owMap map[string]json.RawMessage
						if uerr := json.Unmarshal([]byte(owData.String), &owMap); uerr == nil && len(owMap) > 0 {
							localEnemies[eID] = owMap
						}
					}
				}
			}
		}
	}

	st := &Stage{
		LevelID:    stageID,
		Code:       code,
		Difficulty: difficulty,
		Map: StageMap{
			Width:  mapW,
			Height: mapH,
			Tiles:  tiles,
		},
		Routes: routes,
		Spawns: spawns,
		Options: StageOptions{
			CharacterLimit:   deployLimit,
			MaxLifePoint:     life,
			InitialCost:      costInit,
			MaxCost:          costMax,
			CostIncreaseTime: costTime,
			MoveMultiplier:   speedScale,
		},
		Branches:     make(map[string][]BranchAction),
		Runes:        stageRunes,
		LocalEnemies: localEnemies,
	}

	return st, nil
}

// TryLoadStageFromPacks 尝试从已注册的关卡资源包中读取关卡
func TryLoadStageFromPacks(query string) (*Stage, bool, error) {
	// 获取候选资源包目录列表（支持仓根、子目录、发布目录与环境变量）
	var cands []string
	if v := os.Getenv("RIOS_DB"); v != "" {
		cands = append(cands, v)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		cands = append(cands, filepath.Join(dir, "data"), filepath.Join(dir, "eng", "data"), filepath.Join(dir, "..", "data"))
	}
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for i := 0; i < 4; i++ {
			cands = append(cands, filepath.Join(dir, "data"), filepath.Join(dir, "eng", "data"))
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	cands = append(cands, "data")

	// 动态发现与前缀直达：优先按 query 前缀（如 act52side_01 -> stages_act52side.sqlite）直查，
	// 随后扫描 dataDir 下全部 stages_*.sqlite（按字典序稳定排序），新增活动无需再改此文件。
	prefixKey := ""
	cleanQuery := strings.TrimSuffix(strings.TrimSuffix(query, "#f#"), "#s")
	if idx := strings.IndexByte(cleanQuery, '_'); idx > 0 {
		prefixKey = strings.ToLower(cleanQuery[:idx])
	}
	diff := "NORMAL"
	if strings.Contains(query, "#f#") {
		diff = "FOUR_STAR"
	} else if strings.HasSuffix(query, "#s") {
		diff = "SIX_STAR"
	}

	for _, dataDir := range cands {
		var packFiles []string
		seen := map[string]bool{}
		addCandidate := func(fn string) {
			if fn != "" && !seen[fn] {
				seen[fn] = true
				packFiles = append(packFiles, fn)
			}
		}
		if prefixKey != "" {
			addCandidate("stages_" + prefixKey + ".sqlite")
			if strings.HasSuffix(prefixKey, "sre") {
				addCandidate("stages_" + strings.TrimSuffix(prefixKey, "sre") + "side.sqlite")
			} else if strings.HasSuffix(prefixKey, "side") {
				addCandidate("stages_" + strings.TrimSuffix(prefixKey, "side") + "sre.sqlite")
			}
		}
		for _, builtin := range []string{"stages_act31side.sqlite", "stages_act55side.sqlite", "stages_act56side.sqlite"} {
			addCandidate(builtin)
		}
		if entries, err := os.ReadDir(dataDir); err == nil {
			var discovered []string
			for _, ent := range entries {
				if !ent.IsDir() && strings.HasPrefix(ent.Name(), "stages_") && strings.HasSuffix(ent.Name(), ".sqlite") {
					discovered = append(discovered, ent.Name())
				}
			}
			sort.Strings(discovered)
			for _, fn := range discovered {
				addCandidate(fn)
			}
		}
		for _, packFile := range packFiles {
			packPath := filepath.Join(dataDir, packFile)
			if _, err := os.Stat(packPath); err != nil {
				continue
			}
			st, err := LoadStageObjectFromPack(packPath, cleanQuery, diff)
			if err == nil && st != nil {
				return st, true, nil
			}
		}
	}

	return nil, false, nil
}
