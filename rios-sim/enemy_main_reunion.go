package main

import (
	"encoding/json"
	"math"
	"sort"
	"strings"

	"rios-sim/mech"
)

// enemy_main_reunion.go 实现主线第 1–8 章（整合运动篇，main_1..main_8 / hard_05..hard_08）
// 首领战斗机制、共享机制（烈焚灼息 dragon_fire / 寒冷冻结）与章节场地装置。

const mainReunionID = "main_reunion"

type mainReunionMechMarker struct{}

func (mainReunionMechMarker) ID() mech.ID { return mech.ID(mainReunionID) }

const (
	mrBossTalula  = "enemy_1503_talula"
	mrBossSmephi  = "enemy_1514_smephi"
	mrBossBsnake  = "enemy_1515_bsnake"
	mrBossPatrt   = "enemy_1506_patrt"
	mrBossFrstar2 = "enemy_1510_frstar2"
	mrBossMephi   = "enemy_1507_mephi"
	mrBossFaust   = "enemy_1508_faust"
	mrBossFrstar  = "enemy_1505_frstar"
	mrBossCrowns  = "enemy_1502_crowns"
	mrBossCqbw    = "enemy_1504_cqbw"
	mrBossSkulsr  = "enemy_1500_skulsr"
	mrBossDemonk  = "enemy_1501_demonk"
)

func init() {
	mech.Register(mainReunionMechMarker{})
	registerActivityMechSpecBuilder(mainReunionID, buildMainReunionMechSpec)
	registerActivityBattleHook(mainReunionBattleHook{})
}

type mainReunionTrapSpec struct {
	Key  string `json:"key"`
	Cell [2]int `json:"cell"`
	Dir  string `json:"dir,omitempty"`
}

type mainReunionMechConfig struct {
	SingerStops     [][2]int              `json:"singer_stops,omitempty"`
	FlameGroups     [][][2]int            `json:"flame_groups,omitempty"`
	Enabled         bool                  `json:"enabled"`
	StageCode       string                `json:"stage_code,omitempty"`
	LevelID         string                `json:"level_id,omitempty"`
	Difficulty      string                `json:"difficulty,omitempty"`
	MapW            int                   `json:"map_w,omitempty"`
	MapH            int                   `json:"map_h,omitempty"`
	HighGroundCells [][2]int              `json:"high_ground_cells,omitempty"`
	DeployableCells [][2]int              `json:"deployable_cells,omitempty"`
	Traps           []mainReunionTrapSpec `json:"traps,omitempty"`
}

// isMainReunionStageMatch 精确匹配主线第 1–8 章（main_01..main_08、hard_05..hard_08、
// 关卡代号 1-..8-、R8-、M8-、JT8-、H5-..H8-），并显式排除 act* 支线活动。
func isMainReunionStageMatch(levelID, code string) bool {
	lid := strings.ToLower(strings.TrimSpace(levelID))
	cd := strings.ToUpper(strings.TrimSpace(code))

	// 显式排除支线/微型活动，防止误伤 act* 关卡
	if strings.Contains(lid, "act") || strings.HasPrefix(lid, "a00") {
		return false
	}

	for ch := '1'; ch <= '8'; ch++ {
		if strings.Contains(lid, "main_0"+string(ch)) {
			return true
		}
		if strings.HasPrefix(cd, string(ch)+"-") {
			return true
		}
	}
	for ch := '5'; ch <= '8'; ch++ {
		if strings.Contains(lid, "hard_0"+string(ch)) {
			return true
		}
		if strings.HasPrefix(cd, "H"+string(ch)+"-") {
			return true
		}
	}
	if strings.HasPrefix(cd, "R8-") || strings.HasPrefix(cd, "M8-") || strings.HasPrefix(cd, "JT8-") {
		return true
	}
	return false
}

func isMainReunionTrapKey(key string) bool {
	switch key {
	case "trap_021_flame", "trap_022_frosts_friend", "trap_023_ore_friend",
		"trap_011_ore", "trap_012_mine",
		"trap_010_frosts",
		"trap_007_ballis",
		"trap_002_emp":
		return true
	}
	return false
}

func mainReunionNormalizeDir(v any) string {
	switch d := v.(type) {
	case string:
		switch strings.ToUpper(strings.TrimSpace(d)) {
		case "UP", "0":
			return "Up"
		case "RIGHT", "1":
			return "Right"
		case "DOWN", "2":
			return "Down"
		case "LEFT", "3":
			return "Left"
		}
	case float64:
		switch int(d) {
		case 0:
			return "Up"
		case 1:
			return "Right"
		case 2:
			return "Down"
		case 3:
			return "Left"
		}
	}
	return "Right"
}

func buildMainReunionMechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	if !isMainReunionStageMatch(st.LevelID, st.Code) {
		return nil
	}
	cfg := mainReunionMechConfig{
		Enabled:    true,
		StageCode:  st.Code,
		LevelID:    st.LevelID,
		Difficulty: difficulty,
		MapW:       st.Map.Width,
		MapH:       st.Map.Height,
	}
	// GroundPath inserts pathfinding vertices between actual MOVE checkpoints.
	for _, spawn := range st.Spawns {
		if spawn.EnemyID != mrBossSmephi || spawn.RouteIndex < 0 || spawn.RouteIndex >= len(st.Routes) {
			continue
		}
		route := st.Routes[spawn.RouteIndex]
		for _, cp := range route.Checkpoints {
			if cp.Type == "MOVE" && cp.Position != nil {
				cfg.SingerStops = append(cfg.SingerStops, *cp.Position)
			}
		}
		if len(cfg.SingerStops) == 0 || cfg.SingerStops[len(cfg.SingerStops)-1] != route.End {
			cfg.SingerStops = append(cfg.SingerStops, route.End)
		}
		break
	}
	for y := 0; y < st.Map.Height && y < len(st.Map.Tiles); y++ {
		for x := 0; x < st.Map.Width && x < len(st.Map.Tiles[y]); x++ {
			tile := st.Map.Tiles[y][x]
			if strings.EqualFold(tile.Height, "HIGHLAND") {
				cfg.HighGroundCells = append(cfg.HighGroundCells, [2]int{x, y})
			}
			if tile.Buildable != "" && !strings.EqualFold(tile.Buildable, "NONE") {
				cfg.DeployableCells = append(cfg.DeployableCells, [2]int{x, y})
			}
		}
	}
	if raw != nil && len(raw["predefines"]) > 0 {
		pre, err := parseChapterPredefines(raw["predefines"], st.Map.Height)
		if err != nil {
			return err
		}
		hidden := map[string][2]int{}
		for _, tk := range pre.Tokens {
			if tk.Hidden && tk.Key == "trap_021_flame" {
				hidden[tk.Alias] = tk.Cell
				continue
			}
			if isMainReunionTrapKey(tk.Key) {
				cfg.Traps = append(cfg.Traps, mainReunionTrapSpec{
					Key:  tk.Key,
					Cell: tk.Cell,
					Dir:  mainReunionNormalizeDir(tk.Direction),
				})
			}
		}
		if len(hidden) > 0 {
			var branches map[string]struct {
				Phases []struct{ Actions []waveAction }
			}
			if err := json.Unmarshal(raw["branches"], &branches); err != nil {
				return err
			}
			for _, ph := range branches["bsnake_flame"].Phases {
				var cells [][2]int
				for _, a := range ph.Actions {
					if cell, ok := hidden[a.Key]; ok {
						cells = append(cells, cell)
					}
				}
				cfg.FlameGroups = append(cfg.FlameGroups, cells)
			}
		}
	}
	blob, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if out.MechConfig == nil {
		out.MechConfig = map[string]json.RawMessage{}
	}
	out.Mechanisms = append(out.Mechanisms, mainReunionID)
	out.MechConfig[mainReunionID] = blob
	return nil
}

// ---- 运行时状态定义 ----

type mainReunionDragonFire struct {
	Elapsed   float64 // 累计经过时间（用于 50 + 6*t 线性爬坡，上限 30s）
	Rem       float64 // 剩余持续时间（30.5s，重复施加刷新）
	TickAccum float64 // 每 1.0s 触发一次真实伤害
}

type mainReunionDefDebuff struct {
	Rem   float64
	Delta float64 // 已加到 op.elemDefDown 的精确减防值，到期/离场时归还
}

type mainReunionAspdDebuff struct {
	Rem   float64
	Delta float64 // 负值，例如 -50
}

type mainReunionC4Bomb struct {
	Target *operator
	Owner  *enemy
	Rem    float64
	ATK    float64
}

type mainReunionTrapRuntime struct {
	Key    string
	Cell   [2]int
	Dir    string
	Timer  float64
	ArmRem float64 // trap_012_mine 装填倒计时（25s）
	Used   bool    // trap_012_mine 引爆后消耗
}

type mainReunionCtxState struct {
	SingerStops     [][2]int
	FlameGroups     [][][2]int
	MapW            int
	MapH            int
	Enabled         bool
	HardMode        bool
	HighGroundCells map[[2]int]bool
	DeployableCells map[[2]int]bool
	SealedCells     map[[2]int]bool
	Traps           []*mainReunionTrapRuntime

	// 干员级状态
	DragonFire   map[*operator]*mainReunionDragonFire
	OpCold       map[*operator]float64
	OpAspdDebuff map[*operator]*mainReunionAspdDebuff
	OpDefDebuff  map[*operator]*mainReunionDefDebuff
	C4Bombs      []*mainReunionC4Bomb

	// 全局在场光环统计（每帧刷新）
	PatriotAlive    bool
	SmephiAuraPhase int // 0=无, 1=一阶段(+10%ATK/+10ASPD), 3=三阶段(+20%ATK/+20ASPD)
	MephiAlive      bool
}

type mainReunionEnemyState struct {
	BossKind        string // 归一化后的首领前缀（空串表示普通敌人）
	IsFrostNovaS    bool   // enemy_1510_frstar2_s (6-17 每秒流失 2000 HP)
	IsHostEnemy     bool   // 宿主类敌人（吃梅菲斯特·歌者光环）
	BaseHPRegen     float64
	OrigUnblockable bool

	// 通用阶段与重生状态
	Phase       int // 1, 2, 3
	Reborning   bool
	RebornRem   float64
	PendingNext int // 下一个阶段编号

	// 通用减益：源石地雷易伤 (1.5x for 15s)
	MineVulnRem float64

	// 塔露拉 (enemy_1503_talula)
	HalfHP          bool
	DragonFireTimer float64
	DanceFireTimer  float64

	// 梅菲斯特·歌者 (enemy_1514_smephi)
	BlinkCD, BlinkPeriod, BlinkRem     float64
	BlinkStop                          int
	BlinkImmunities                    map[string]bool
	BlinkInvincible, BlinkUntargetable bool

	PoisonStacks  []float64 // 每层独立 30s 计时，最多 5 层
	PoisonTick    float64
	NextThreshold float64 // 血线阈值：P1 每 20%，P3 每 15%
	DormantRem    float64 // P2 最长 100s
	DormantExitHP float64
	HealTimer     float64

	// 不死的黑蛇 (enemy_1515_bsnake)
	FlameTimer         float64
	FlameIndex         int
	SnakeVanishAt      float64
	ScreenActive       bool
	ScreenRem          float64
	ScreenWaveTimer    float64
	ScreenWavesLeft    int
	ScreenReturnInvinc float64
	DieAfterScreen     bool
	IgniteTimer        float64
	ExplodeTimer       float64

	// 爱国者 (enemy_1506_patrt)
	ImmoTimer     float64
	SpearTimer    float64
	P2Applied     bool
	OrigMoveSpeed float64

	// 霜星·冬痕 / 霜星 Ch4 (enemy_1510_frstar2 / enemy_1505_frstar)
	IceBurstCD, IceShieldCD, BloodDamage float64
	IceBurstTimer                        float64
	IceShieldTimer                       float64
	ArcticBlastTimer                     float64

	// 梅菲斯特 Ch5 (enemy_1507_mephi)
	MephiHealTimer float64

	// 浮士德 (enemy_1508_faust)
	CritTimer float64

	// 弑君者 (enemy_1502_crowns)
	BlinkTimer      float64
	BlinkUnblockRem float64

	// W (enemy_1504_cqbw)
	C4Timer float64
}

func mainReunionNormalizeBossKind(enemyID string) (string, bool) {
	id := strings.ToLower(strings.TrimSpace(enemyID))
	switch {
	case strings.HasPrefix(id, mrBossTalula):
		return mrBossTalula, false
	case strings.HasPrefix(id, mrBossSmephi):
		return mrBossSmephi, false
	case strings.HasPrefix(id, mrBossBsnake):
		return mrBossBsnake, false
	case strings.HasPrefix(id, mrBossPatrt):
		return mrBossPatrt, false
	case strings.HasPrefix(id, mrBossFrstar2):
		return mrBossFrstar2, strings.HasSuffix(id, "_s")
	case strings.HasPrefix(id, mrBossMephi):
		return mrBossMephi, false
	case strings.HasPrefix(id, mrBossFaust):
		return mrBossFaust, false
	case strings.HasPrefix(id, mrBossFrstar):
		return mrBossFrstar, false
	case strings.HasPrefix(id, mrBossCrowns):
		return mrBossCrowns, false
	case strings.HasPrefix(id, mrBossCqbw):
		return mrBossCqbw, false
	case strings.HasPrefix(id, mrBossSkulsr):
		return mrBossSkulsr, false
	case strings.HasPrefix(id, mrBossDemonk):
		return mrBossDemonk, false
	}
	return "", false
}

func isMainReunionHostEnemy(e *enemy) bool {
	if e == nil {
		return false
	}
	if strings.Contains(e.spec.Name, "宿主") {
		return true
	}
	id := strings.ToLower(e.spec.EnemyID)
	return strings.Contains(id, "zomb") || strings.Contains(id, "host")
}

func extractEnemyBaseHPRegen(e *enemy) float64 {
	if e == nil || len(e.spec.RawSources) == 0 {
		return 0
	}
	regen := 0.0
	for _, src := range e.spec.RawSources {
		if len(src.Raw) == 0 {
			continue
		}
		var obj map[string]any
		if json.Unmarshal(src.Raw, &obj) != nil {
			continue
		}
		if v, ok := obj["hp_recovery_per_sec"].(float64); ok && v > 0 {
			regen = v
		}
		if attrs, ok := obj["attributes"].(map[string]any); ok {
			if rawRegen, ok := attrs["hpRecoveryPerSec"]; ok {
				switch rv := rawRegen.(type) {
				case float64:
					if rv > 0 {
						regen = rv
					}
				case map[string]any:
					if def, ok := rv["m_defined"].(bool); ok && def {
						if val, ok := rv["m_value"].(float64); ok && val > 0 {
							regen = val
						}
					}
				}
			}
		}
	}
	return regen
}

func mrDist(a, b [2]float64) float64 {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	return math.Hypot(dx, dy)
}

func mrOpCell(op *operator) [2]int {
	return [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
}

func mrEnemyCell(e *enemy) [2]int {
	return [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
}

func (cs *mainReunionCtxState) isHighGroundOp(op *operator) bool {
	if op == nil {
		return false
	}
	if len(cs.HighGroundCells) > 0 {
		return cs.HighGroundCells[mrOpCell(op)]
	}
	if op.spec.BlockCnt == 0 {
		return true
	}
	switch strings.ToUpper(op.spec.Profession) {
	case "SNIPER", "CASTER", "MEDIC", "SUPPORTER":
		return true
	}
	return false
}

func (cs *mainReunionCtxState) hasDragonFire(op *operator) bool {
	if cs == nil || op == nil {
		return false
	}
	df, ok := cs.DragonFire[op]
	return ok && df != nil && df.Rem > 0
}

func (cs *mainReunionCtxState) applyDragonFire(op *operator) {
	if cs == nil || op == nil || !op.alive() {
		return
	}
	if cs.DragonFire == nil {
		cs.DragonFire = map[*operator]*mainReunionDragonFire{}
	}
	if existing, ok := cs.DragonFire[op]; ok && existing != nil && existing.Rem > 0 {
		// 不可叠加，重复施加刷新持续时间至 30.5s
		existing.Rem = 30.5
		return
	}
	cs.DragonFire[op] = &mainReunionDragonFire{
		Elapsed:   0,
		Rem:       30.5,
		TickAccum: 0,
	}
}

func (cs *mainReunionCtxState) applyOperatorCold(op *operator, dur float64) {
	if cs == nil || op == nil || !op.alive() || dur <= 0 {
		return
	}
	if cs.OpCold == nil {
		cs.OpCold = map[*operator]float64{}
	}
	if cs.OpCold[op] > 0 || op.freezeTimer > 0 {
		// 已有寒冷或冻结 → 转为冻结
		op.freezeTimer = math.Max(op.freezeTimer, dur)
		delete(cs.OpCold, op)
		return
	}
	cs.OpCold[op] = math.Max(cs.OpCold[op], dur)
}

func (cs *mainReunionCtxState) applyOperatorDefDebuff(op *operator, ratio, dur float64) {
	if cs == nil || op == nil || !op.alive() || dur <= 0 || ratio <= 0 {
		return
	}
	if cs.OpDefDebuff == nil {
		cs.OpDefDebuff = map[*operator]*mainReunionDefDebuff{}
	}
	if existing, ok := cs.OpDefDebuff[op]; ok && existing != nil {
		existing.Rem = math.Max(existing.Rem, dur)
		return
	}
	delta := op.spec.DEF * ratio
	if delta <= 0 {
		return
	}
	op.elemDefDown += delta
	cs.OpDefDebuff[op] = &mainReunionDefDebuff{
		Rem:   dur,
		Delta: delta,
	}
}

func (cs *mainReunionCtxState) clearOperatorDefDebuff(op *operator) {
	if cs == nil || op == nil || cs.OpDefDebuff == nil {
		return
	}
	if d, ok := cs.OpDefDebuff[op]; ok && d != nil {
		op.elemDefDown = math.Max(0, op.elemDefDown-d.Delta)
		delete(cs.OpDefDebuff, op)
	}
}

func (cs *mainReunionCtxState) applyOperatorAspdDebuff(op *operator, delta, dur float64) {
	if cs == nil || op == nil || !op.alive() || dur <= 0 {
		return
	}
	if cs.OpAspdDebuff == nil {
		cs.OpAspdDebuff = map[*operator]*mainReunionAspdDebuff{}
	}
	if existing, ok := cs.OpAspdDebuff[op]; ok && existing != nil {
		existing.Rem = math.Max(existing.Rem, dur)
		if delta < existing.Delta {
			existing.Delta = delta
		}
		return
	}
	cs.OpAspdDebuff[op] = &mainReunionAspdDebuff{
		Rem:   dur,
		Delta: delta,
	}
}

func mrEmitEvent(ctx *simCtx, t float64, kind, who string) {
	if ctx != nil && ctx.verdict != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: kind, Who: who})
	}
}

func mrScreenEvent(ctx *simCtx, t float64, kind string, e *enemy) {
	if ctx != nil && ctx.verdict != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: kind, Who: e.spec.Name, enemyIndex: e.index})
	}
}

// ---- BattleHook 实现 ----

type mainReunionBattleHook struct{}

func (mainReunionBattleHook) ActivityID() string { return mainReunionID }

func (mainReunionBattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil {
		return
	}
	var cfg mainReunionMechConfig
	matched := false
	if raw, ok := spec.MechConfig[mainReunionID]; ok && len(raw) > 0 {
		if json.Unmarshal(raw, &cfg) == nil && cfg.Enabled {
			matched = true
		}
	}
	if !matched {
		for _, m := range spec.Mechanisms {
			if m == mainReunionID {
				matched = true
				cfg.Enabled = true
				break
			}
		}
	}
	if !matched && isMainReunionStageMatch(spec.Stage, "") {
		matched = true
		cfg.Enabled = true
	}
	if !matched {
		return
	}

	cs := &mainReunionCtxState{
		SingerStops: cfg.SingerStops,
		Enabled:     true,
		MapW:        cfg.MapW, MapH: cfg.MapH, FlameGroups: cfg.FlameGroups, HardMode: cfg.StageCode == "H8-4" || strings.EqualFold(cfg.Difficulty, "FOUR_STAR") || strings.EqualFold(cfg.Difficulty, "HARD"),
		HighGroundCells: make(map[[2]int]bool, len(cfg.HighGroundCells)),
		DeployableCells: make(map[[2]int]bool, len(cfg.DeployableCells)),
		SealedCells:     map[[2]int]bool{},
		DragonFire:      map[*operator]*mainReunionDragonFire{},
		OpCold:          map[*operator]float64{},
		OpAspdDebuff:    map[*operator]*mainReunionAspdDebuff{},
		OpDefDebuff:     map[*operator]*mainReunionDefDebuff{},
	}
	for _, c := range cfg.HighGroundCells {
		cs.HighGroundCells[c] = true
	}
	for _, c := range cfg.DeployableCells {
		cs.DeployableCells[c] = true
	}
	for _, tr := range cfg.Traps {
		rt := &mainReunionTrapRuntime{
			Key:  tr.Key,
			Cell: tr.Cell,
			Dir:  tr.Dir,
		}
		switch tr.Key {
		case "trap_021_flame":
			rt.Timer = 25.0
		case "trap_022_frosts_friend", "trap_023_ore_friend", "trap_010_frosts":
			rt.Timer = 15.0
		case "trap_011_ore":
			rt.Timer = 7.0
		case "trap_012_mine":
			rt.ArmRem = 25.0
		case "trap_007_ballis":
			rt.Timer = 5.0
		}
		cs.Traps = append(cs.Traps, rt)
	}
	setCtxActState(ctx, mainReunionID, cs)
}

func (mainReunionBattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs, ok := getCtxActState[mainReunionCtxState](e.sim, mainReunionID)
	if !ok || !cs.Enabled {
		return
	}
	if strings.HasPrefix(e.spec.EnemyID, "enemy_1114_ursciv") {
		e.friendlyNeutral = true
		e.spec.LifeCost = 0
	}
	bossKind, isFrstar2S := mainReunionNormalizeBossKind(e.spec.EnemyID)
	st := &mainReunionEnemyState{
		BossKind:        bossKind,
		IsFrostNovaS:    isFrstar2S,
		IsHostEnemy:     isMainReunionHostEnemy(e),
		BaseHPRegen:     extractEnemyBaseHPRegen(e),
		OrigUnblockable: e.spec.Unblockable,
		Phase:           1,
		OrigMoveSpeed:   e.spec.MoveSpeed,
	}

	switch bossKind {
	case mrBossTalula:
		st.DragonFireTimer = 19.0
		st.DanceFireTimer = 40.0
	case mrBossSmephi:
		e.spec.Unblockable = true
		e.rebornLeft = 0 // 由本钩子完整管理三形态循环
		st.BlinkCD, st.BlinkPeriod = 30, 15
		if e.spec.Level >= 1 {
			st.BlinkCD, st.BlinkPeriod = 90, 60
		}
		if sk, ok := parseAct55SkillsFromRaw(e.spec.RawSources)["blink"]; ok {
			st.BlinkCD, st.BlinkPeriod = sk.InitCooldown, sk.Cooldown
		}
		st.NextThreshold = 0.8
		st.HealTimer = 0 // init=0, cd=10
	case mrBossBsnake:
		e.rebornLeft = 0 // 由本钩子完整管理两次重生与全屏黑火
		st.FlameTimer = 75
		st.IgniteTimer = 19.0
		st.ExplodeTimer = 35.0
	case mrBossPatrt:
		e.rebornLeft = 0 // 由本钩子完整管理 60s 重生与 P2
		st.ImmoTimer = 0.8
		st.SpearTimer = 15.0
	case mrBossFrstar2:
		e.rebornLeft = 0 // 由本钩子完整管理 10s 重生
		st.IceBurstTimer = 10.5
		st.IceShieldTimer = 35.0
		st.IceBurstCD, st.IceShieldCD = 10.5, 35
		if st.IsFrostNovaS {
			e.spec.SkillAtkNoNormal = true
			st.BloodDamage = 2000
			bb, _ := parseAct56TalentBBFromRaw(e.spec.RawSources)
			if v, ok := bb["blood.damage"]; ok {
				st.BloodDamage = v
			}
			st.IceBurstTimer, st.IceShieldTimer = 16, 23
			st.IceBurstCD, st.IceShieldCD = 1000, 1000
			skills := parseAct55SkillsFromRaw(e.spec.RawSources)
			if sk, ok := skills["IceBurst"]; ok {
				st.IceBurstTimer, st.IceBurstCD = sk.InitCooldown, sk.Cooldown
			}
			if sk, ok := skills["IceShield"]; ok {
				st.IceShieldTimer, st.IceShieldCD = sk.InitCooldown, sk.Cooldown
			}
		}
	case mrBossMephi:
		st.MephiHealTimer = 6.0
	case mrBossFaust:
		e.spec.Unblockable = true
		invDur := 150.0
		if e.spec.Level >= 1 {
			invDur = 120.0
			st.CritTimer = 30.0
		} else {
			st.CritTimer = 17.0
		}
		e.invincibleUntil = math.Max(e.invincibleUntil, e.sim.Time()+invDur)
	case mrBossFrstar:
		e.rebornLeft = 0 // 由本钩子完整管理 5s 重生
		st.ArcticBlastTimer = 8.5
		st.IceShieldTimer = 30.0
	case mrBossCrowns:
		st.BlinkTimer = 15.0
	case mrBossCqbw:
		st.C4Timer = 9.0
	}

	setEnemyActState(e, mainReunionID, st)
}

func (mainReunionBattleHook) OnOperatorExit(op *operator, reason string, ctx *simCtx, t float64) {
	if op == nil || ctx == nil {
		return
	}
	cs, ok := getCtxActState[mainReunionCtxState](ctx, mainReunionID)
	if !ok || !cs.Enabled {
		return
	}
	delete(cs.DragonFire, op)
	delete(cs.OpCold, op)
	delete(cs.OpAspdDebuff, op)
	cs.clearOperatorDefDebuff(op)
}

func (mainReunionBattleHook) IsStageTrapKey(charID string) bool {
	return charID == "trap_012_mine"
}

func (mainReunionBattleHook) DeployStageTrap(ctx *simCtx, charID string, cell [2]int) bool {
	if ctx == nil || charID != "trap_012_mine" {
		return false
	}
	cs, ok := getCtxActState[mainReunionCtxState](ctx, mainReunionID)
	if !ok || !cs.Enabled {
		return false
	}
	cs.Traps = append(cs.Traps, &mainReunionTrapRuntime{
		Key:    "trap_012_mine",
		Cell:   cell,
		ArmRem: 25.0,
	})
	mrEmitEvent(ctx, ctx.Time(), "main_reunion_mine_deploy", "trap_012_mine")
	return true
}

func (mainReunionBattleHook) ValidateOperatorDeploy(ctx *simCtx, op *operator, cell [2]int, t float64) ActivityDeployDecision {
	if ctx == nil {
		return ActivityDeployDecision{}
	}
	cs, ok := getCtxActState[mainReunionCtxState](ctx, mainReunionID)
	if !ok || !cs.Enabled {
		return ActivityDeployDecision{}
	}
	if cs.SealedCells[cell] {
		return ActivityDeployDecision{RejectReason: "tile_sealed_by_ice_shield"}
	}
	return ActivityDeployDecision{}
}

func (mainReunionBattleHook) InteractiveDeviceCells(spec *Spec) [][2]int {
	var cfg mainReunionMechConfig
	if spec == nil || json.Unmarshal(spec.MechConfig[mainReunionID], &cfg) != nil || !cfg.Enabled {
		return nil
	}
	var out [][2]int
	for _, tr := range cfg.Traps {
		if tr.Key == "trap_002_emp" {
			out = append(out, tr.Cell)
		}
	}
	return out
}

func (mainReunionBattleHook) OnDeviceSkillUse(ctx *simCtx, cell [2]int, t float64) bool {
	if ctx == nil || ctx.cost == nil || ctx.enemies == nil {
		return false
	}
	cs, ok := getCtxActState[mainReunionCtxState](ctx, mainReunionID)
	if !ok || !cs.Enabled {
		return false
	}
	for _, tr := range cs.Traps {
		if tr.Key != "trap_002_emp" || tr.Cell != cell {
			continue
		}
		if *ctx.cost < 10.0 {
			return false
		}
		*ctx.cost -= 10.0
		for _, e := range *ctx.enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap {
				continue
			}
			dx := math.Abs(e.position[0] - float64(cell[0]))
			dy := math.Abs(e.position[1] - float64(cell[1]))
			if dx <= 1.5 && dy <= 1.5 {
				e.takeTyped(3000.0, "TRUE", nil, false)
				e.applyStun(7.0)
			}
		}
		mrEmitEvent(ctx, t, "main_reunion_emp_activate", "trap_002_emp")
		return true
	}
	return false
}

func (mainReunionBattleHook) CustomEnemyMove(e *enemy, dt float64) bool {
	if e == nil {
		return false
	}
	st, ok := getEnemyActState[mainReunionEnemyState](e, mainReunionID)
	if !ok {
		return false
	}
	// 重生中、梅菲斯特·歌者（仅闪现移动）、不死的黑蛇全屏黑火期间停止移动
	return st.Reborning || st.ScreenActive || st.BossKind == mrBossSmephi
}

func (mainReunionBattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	if e == nil {
		return 1.0
	}
	st, ok := getEnemyActState[mainReunionEnemyState](e, mainReunionID)
	if !ok {
		return 1.0
	}
	if st.BossKind == mrBossPatrt && st.Phase >= 2 && !st.Reborning && st.OrigMoveSpeed > 0 {
		return (st.OrigMoveSpeed + 0.1) / st.OrigMoveSpeed
	}
	return 1.0
}

func (mainReunionBattleHook) EnemyAspdDelta(e *enemy) float64 {
	if e == nil || e.sim == nil {
		return 0
	}
	cs, ok := getCtxActState[mainReunionCtxState](e.sim, mainReunionID)
	if !ok || !cs.Enabled || cs.SmephiAuraPhase == 0 {
		return 0
	}
	st, ok := getEnemyActState[mainReunionEnemyState](e, mainReunionID)
	if !ok || !st.IsHostEnemy {
		return 0
	}
	if cs.SmephiAuraPhase == 3 {
		return 20.0
	}
	if cs.SmephiAuraPhase == 1 {
		return 10.0
	}
	return 0
}

func (mainReunionBattleHook) OperatorAspdDelta(o *operator) float64 {
	if o == nil || o.sim == nil {
		return 0
	}
	cs, ok := getCtxActState[mainReunionCtxState](o.sim, mainReunionID)
	if !ok || !cs.Enabled {
		return 0
	}
	delta := 0.0
	if cs.OpCold[o] > 0 {
		delta -= 30.0
	}
	if d, ok := cs.OpAspdDebuff[o]; ok && d != nil && d.Rem > 0 {
		delta += d.Delta
	}
	return delta
}

func (mainReunionBattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	if e == nil || e.sim == nil {
		return 0, 0, 0, 0
	}
	cs, ok := getCtxActState[mainReunionCtxState](e.sim, mainReunionID)
	if !ok || !cs.Enabled {
		return 0, 0, 0, 0
	}
	// 爱国者全局光环：全场所有敌人 ATK +20%, DEF +200
	if cs.PatriotAlive {
		atkDelta += e.spec.ATK * 0.2
		defDelta += 200.0
	}

	st, ok := getEnemyActState[mainReunionEnemyState](e, mainReunionID)
	if !ok {
		return atkDelta, defDelta, resDelta, weightDelta
	}

	// 梅菲斯特·歌者宿主光环
	if st.IsHostEnemy {
		if cs.SmephiAuraPhase == 1 {
			atkDelta += e.spec.ATK * 0.1
		} else if cs.SmephiAuraPhase == 3 {
			atkDelta += e.spec.ATK * 0.2
		}
	}

	switch st.BossKind {
	case mrBossTalula:
		if st.HalfHP {
			defDelta += e.spec.DEF * 1.0 // DEF +100%
			resDelta += e.spec.RES * 0.8 // RES +80% (乘算 50 -> 90)
		}
	case mrBossSmephi:
		if st.Phase == 2 {
			defDelta += 2200.0
			resDelta += 50.0
		} else if st.Phase == 3 {
			atkDelta += e.spec.ATK * 0.2
		}
	case mrBossBsnake:
		if st.Phase >= 2 {
			atkDelta += e.spec.ATK * 0.5
		}
	case mrBossPatrt:
		if st.Phase == 1 {
			atkDelta += e.spec.ATK * 0.5 // ATK +50%
			defDelta += e.spec.DEF * 2.0 // DEF +200% (3x base)
			resDelta += e.spec.RES * 1.0 // RES +100% (2x base)
		}
	case mrBossFrstar2, mrBossFrstar:
		if st.Phase >= 2 {
			atkDelta += e.spec.ATK * 0.5
		}
	case mrBossSkulsr:
		if st.HalfHP {
			atkDelta += e.spec.ATK * 0.5
		}
	}
	return atkDelta, defDelta, resDelta, weightDelta
}

func (mainReunionBattleHook) EnemyCanTargetOperator(e *enemy, op *operator) bool {
	if e == nil {
		return true
	}
	st, ok := getEnemyActState[mainReunionEnemyState](e, mainReunionID)
	if !ok {
		return true
	}
	if st.IsFrostNovaS || st.BlinkRem > 0 || st.Reborning || st.ScreenActive {
		return false
	}
	if st.BossKind == mrBossSmephi && st.Phase == 2 {
		return false
	}
	return true
}

func (mainReunionBattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil || op == nil || e.sim == nil {
		return false
	}
	cs, ok := getCtxActState[mainReunionCtxState](e.sim, mainReunionID)
	if !ok || !cs.Enabled {
		return false
	}
	st, ok := getEnemyActState[mainReunionEnemyState](e, mainReunionID)
	if !ok || st.BossKind == "" {
		return false
	}
	if st.IsFrostNovaS || st.BlinkRem > 0 || st.Reborning || st.ScreenActive || (st.BossKind == mrBossSmephi && st.Phase == 2) {
		return true
	}
	atk := computeEnemyAttackATK(e, ops)

	switch st.BossKind {
	case mrBossTalula:
		if e.blockedBy != nil {
			// 被阻挡：近战 1.0*ATK 真实伤害
			op.take(atk)
		} else {
			// 未阻挡：远程 0.4*ATK 法术伤害
			deliver := func(float64, *Verdict) {
				dmg := resolveDamage(atk, "MAGIC", 0.4, op.defense(), op.res(), op.dodgeVs("MAGIC"))
				op.take(dmg)
			}
			if !spawnEnemySkillProjectile(e.sim, e, op, [2]float64{}, false, "", "projectile_enemy_talula", e.spec.Name, t, deliver) {
				deliver(t, verdict)
			}
		}
		return true

	case mrBossSmephi:
		// 远程法术，最多同时攻击 2 个目标
		r := e.spec.AttackRange
		if r <= 0 {
			r = 2.5
		}
		targets := []*operator{op}
		for _, cand := range chapterTargets(e, ops, r, t) {
			if len(targets) >= 2 {
				break
			}
			if cand == op {
				continue
			}
			targets = append(targets, cand)
		}
		for _, tgt := range targets {
			dmg := resolveDamage(atk, "MAGIC", 1.0, tgt.defense(), tgt.res(), tgt.dodgeVs("MAGIC"))
			tgt.take(dmg)
		}
		return true

	case mrBossBsnake:
		// 普攻：真实伤害 + 施加烈焚灼息
		op.takeWithMeta(atk, "TRUE", nil, 0)
		cs.applyDragonFire(op)
		return true

	case mrBossPatrt:
		if st.Phase == 1 {
			// 一阶段近战 4 连击物理
			resolveEnemyAttackHits(e, op, ops, enemies, -1.0, 4, "PHYSICAL", 0, t, verdict)
			return true
		}
		return false

	case mrBossFrstar2:
		// 远程法术 + 5s 寒冷
		dmg := resolveDamage(atk, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
		op.take(dmg)
		cs.applyOperatorCold(op, 5.0)
		return true

	case mrBossSkulsr:
		if e.blockedBy != nil {
			// 被阻挡：近战 1.0*ATK 物理
			dmg := resolveDamage(atk, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
			op.take(dmg)
		} else {
			// 未阻挡：远程榴弹 0.26*ATK 物理溅射 + 5s 减防 50%
			for _, cand := range ops {
				if cand == nil || !cand.alive() {
					continue
				}
				if cand == op || mrDist(op.cell, cand.cell) <= 1.0 {
					cs.applyOperatorDefDebuff(cand, 0.5, 5.0)
					dmg := resolveDamage(atk, "PHYSICAL", 0.26, cand.defense(), cand.res(), cand.dodgeVs("PHYSICAL"))
					cand.take(dmg)
				}
			}
		}
		return true

	case mrBossDemonk:
		// 萨卡兹百夫长：法术攻击最多 2 名地面干员
		r := e.spec.AttackRange
		if r <= 0 {
			r = 1.5
		}
		targets := []*operator{}
		if !cs.isHighGroundOp(op) {
			targets = append(targets, op)
		}
		for _, cand := range chapterTargets(e, ops, r, t) {
			if len(targets) >= 2 {
				break
			}
			if cand == op || cs.isHighGroundOp(cand) {
				continue
			}
			targets = append(targets, cand)
		}
		if len(targets) == 0 {
			targets = append(targets, op)
		}
		for _, tgt := range targets {
			dmg := resolveDamage(atk, "MAGIC", 1.0, tgt.defense(), tgt.res(), tgt.dodgeVs("MAGIC"))
			tgt.take(dmg)
		}
		return true
	}

	return false
}

func (mainReunionBattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if e == nil || amount <= 0 || e.sim == nil {
		return amount
	}
	cs, ok := getCtxActState[mainReunionCtxState](e.sim, mainReunionID)
	if !ok || !cs.Enabled {
		return amount
	}
	st, ok := getEnemyActState[mainReunionEnemyState](e, mainReunionID)
	if !ok {
		return amount
	}
	if st.BlinkRem > 0 || st.Reborning || st.ScreenActive {
		return 0
	}

	// 源石地雷易伤 (1.5x)
	if st.MineVulnRem > 0 {
		amount *= 1.5
	}

	// 不死的黑蛇：带有烈焚灼息的干员对其伤害 -50%
	if st.BossKind == mrBossBsnake && src != nil && cs.hasDragonFire(src) {
		amount *= 0.5
	}

	// 致命伤害拦截：各首领重生/转阶段
	if amount >= e.hp {
		t := e.sim.Time()
		switch st.BossKind {
		case mrBossSmephi:
			if st.Phase == 1 {
				st.Reborning = true
				st.RebornRem = 2.6
				st.PendingNext = 2
				e.hp = 1
				e.invincible = true
				releaseEnemyBlock(e)
				mrEmitEvent(e.sim, t, "main_reunion_smephi_reborn_p2", e.spec.Name)
				return 0
			}
			if st.Phase == 2 {
				st.Reborning = true
				st.RebornRem = 2.6
				st.PendingNext = 3
				st.DormantExitHP = 0
				e.hp = 1
				e.invincible = true
				releaseEnemyBlock(e)
				mrEmitEvent(e.sim, t, "main_reunion_smephi_reborn_p3", e.spec.Name)
				return 0
			}

		case mrBossBsnake:
			if st.Phase == 1 || st.Phase == 2 {
				e.routePaused = true
				e.sim.blackSnakeReleases = append(e.sim.blackSnakeReleases, int64(math.Round(t*gameLogicFPS)))
				st.Reborning = true
				st.SnakeVanishAt = t + 5
				st.PendingNext = st.Phase + 1
				e.hp = 1
				e.invincible = true
				e.spec.Unblockable = true
				releaseEnemyBlock(e)
				kind := "main_reunion_bsnake_reborn_p2"
				if st.Phase == 2 {
					kind = "main_reunion_bsnake_reborn_final"
				}
				mrEmitEvent(e.sim, t, kind, e.spec.Name)
				return 0
			}
		case mrBossPatrt:
			if st.Phase == 1 {
				st.Reborning = true
				st.RebornRem = patriotRebornDuration(e)
				st.PendingNext = 2
				st.ImmoTimer = 0.8
				e.hp = 1
				e.invincible = true
				e.spec.Unblockable = true
				releaseEnemyBlock(e)
				mrEmitEvent(e.sim, t, "main_reunion_patriot_reborn", e.spec.Name)
				return 0
			}

		case mrBossFrstar2:
			if !st.IsFrostNovaS && st.Phase == 1 {
				st.Reborning = true
				st.RebornRem = 10.0
				st.PendingNext = 2
				e.hp = 1
				e.invincible = true
				e.spec.Unblockable = true
				releaseEnemyBlock(e)
				mrEmitEvent(e.sim, t, "main_reunion_frstar2_reborn", e.spec.Name)
				return 0
			}

		case mrBossFrstar:
			if st.Phase == 1 {
				st.Reborning = true
				st.RebornRem = 5.0
				st.PendingNext = 2
				e.hp = 1
				e.invincible = true
				e.spec.Unblockable = true
				releaseEnemyBlock(e)
				mrEmitEvent(e.sim, t, "main_reunion_frstar_reborn", e.spec.Name)
				return 0
			}
		}
	}

	return amount
}

func (mainReunionBattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || ctx.enemies == nil || ctx.ops == nil {
		return
	}
	cs, ok := getCtxActState[mainReunionCtxState](ctx, mainReunionID)
	if !ok || !cs.Enabled {
		return
	}
	ops := *ctx.ops
	enemies := *ctx.enemies

	// 1. 结算干员级持续效果：烈焚灼息 / 寒冷 / 攻速减益 / 减防 / W 的 C4 炸弹
	cs.tickOperatorStatuses(ctx, ops, dt, t)

	// 2. 结算章节场地装置
	cs.tickTraps(ctx, ops, enemies, dt, t)

	// 3. 刷新全局在场光环（爱国者、梅菲斯特·歌者、梅菲斯特 Ch5）
	cs.PatriotAlive = false
	cs.SmephiAuraPhase = 0
	cs.MephiAlive = false
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		st, has := getEnemyActState[mainReunionEnemyState](e, mainReunionID)
		if !has {
			continue
		}
		switch st.BossKind {
		case mrBossPatrt:
			cs.PatriotAlive = true
		case mrBossSmephi:
			if !st.Reborning {
				if st.Phase == 3 {
					cs.SmephiAuraPhase = 3
				} else if st.Phase == 1 && cs.SmephiAuraPhase < 1 {
					cs.SmephiAuraPhase = 1
				}
			}
		case mrBossMephi:
			cs.MephiAlive = true
		}
	}

	// 4. 逐敌结算机制与技能
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || (e.offMap && e != ctx.absentSnake) {
			continue
		}
		st, has := getEnemyActState[mainReunionEnemyState](e, mainReunionID)
		if !has {
			continue
		}
		if st.MineVulnRem > 0 {
			st.MineVulnRem = math.Max(0, st.MineVulnRem-dt)
		}
		// 梅菲斯特 Ch5 全局 +100% 敌人自然回血
		if cs.MephiAlive && st.BaseHPRegen > 0 && e.hp < e.spec.HP {
			e.hp = math.Min(e.spec.HP, e.hp+st.BaseHPRegen*dt)
		}

		switch st.BossKind {
		case mrBossTalula:
			cs.tickTalula(ctx, e, st, ops, dt, t)
		case mrBossSmephi:
			cs.tickSmephi(ctx, e, st, ops, enemies, dt, t)
		case mrBossBsnake:
			cs.tickBsnake(ctx, e, st, ops, dt, t)
		case mrBossPatrt:
			cs.tickPatriot(ctx, e, st, ops, dt, t)
		case mrBossFrstar2:
			cs.tickFrstar2(ctx, e, st, ops, dt, t)
		case mrBossMephi:
			cs.tickMephi(ctx, e, st, enemies, dt, t)
		case mrBossFaust:
			cs.tickFaust(ctx, e, st, ops, dt, t)
		case mrBossFrstar:
			cs.tickFrstar(ctx, e, st, ops, dt, t)
		case mrBossCrowns:
			cs.tickCrownslayer(ctx, e, st, dt, t)
		case mrBossCqbw:
			cs.tickW(ctx, e, st, ops, dt, t)
		case mrBossSkulsr:
			if !st.HalfHP && e.hp <= e.spec.HP*0.5 {
				st.HalfHP = true
			}
		}
	}
}

func (cs *mainReunionCtxState) tickOperatorStatuses(ctx *simCtx, ops []*operator, dt, t float64) {
	// 烈焚灼息 (dragon_fire)：每 1.0s 真实伤害 50 + 6*t（30s 内线性爬坡至 230/s），持续 30.5s
	// Simultaneous damage can trigger deaths, summon placement and RNG.
	// Resolve it in deployment order, independent of Go map iteration.
	var burning []*operator
	for op := range cs.DragonFire {
		if op == nil {
			delete(cs.DragonFire, op)
			continue
		}
		burning = append(burning, op)
	}
	sort.Slice(burning, func(i, j int) bool {
		a, b := burning[i], burning[j]
		if a.deploySeq != b.deploySeq {
			return a.deploySeq < b.deploySeq
		}
		return a.spec.Name < b.spec.Name
	})
	for _, op := range burning {
		df := cs.DragonFire[op]
		if df == nil || !op.alive() {
			delete(cs.DragonFire, op)
			continue
		}
		df.Elapsed += dt
		df.Rem -= dt
		df.TickAccum += dt
		for df.TickAccum >= 1.0-1e-9 {
			df.TickAccum -= 1.0
			rampT := math.Min(30.0, math.Max(0.0, df.Elapsed-1.0))
			dmg := 50.0 + 6.0*rampT
			op.takeWithMeta(dmg, "TRUE", nil, 0)
			if !op.alive() {
				break
			}
		}
		if df.Rem <= 0 || !op.alive() {
			delete(cs.DragonFire, op)
		}
	}

	// 寒冷计时
	for op, rem := range cs.OpCold {
		if op == nil || !op.alive() {
			delete(cs.OpCold, op)
			continue
		}
		rem -= dt
		if rem <= 0 {
			delete(cs.OpCold, op)
		} else {
			cs.OpCold[op] = rem
		}
	}

	// 攻速减益计时（如霜星 Ch4 ArcticBlast -50 ASPD）
	for op, d := range cs.OpAspdDebuff {
		if op == nil || !op.alive() {
			delete(cs.OpAspdDebuff, op)
			continue
		}
		d.Rem -= dt
		if d.Rem <= 0 {
			delete(cs.OpAspdDebuff, op)
		}
	}

	// 减防计时（碎骨榴弹 -50% DEF）
	for op, d := range cs.OpDefDebuff {
		if op == nil || !op.alive() {
			cs.clearOperatorDefDebuff(op)
			continue
		}
		d.Rem -= dt
		if d.Rem <= 0 {
			cs.clearOperatorDefDebuff(op)
		}
	}

	// W 的 C4 定时引爆
	if len(cs.C4Bombs) > 0 {
		kept := cs.C4Bombs[:0]
		for _, b := range cs.C4Bombs {
			b.Rem -= dt
			if b.Rem <= 0 {
				if b.Target != nil && b.Target.alive() {
					dmg := resolveDamage(b.ATK, "PHYSICAL", 1.8, b.Target.defense(), b.Target.res(), b.Target.dodgeVs("PHYSICAL"))
					b.Target.take(dmg)
					mrEmitEvent(ctx, t, "main_reunion_w_c4_explode", b.Target.spec.Name)
				}
				continue
			}
			kept = append(kept, b)
		}
		cs.C4Bombs = kept
	}
}

func (cs *mainReunionCtxState) tickTraps(ctx *simCtx, ops []*operator, enemies []*enemy, dt, t float64) {
	for _, tr := range cs.Traps {
		if tr.Used {
			continue
		}
		switch tr.Key {
		case "trap_021_flame":
			if tr.Used {
				continue
			}
			tr.Timer -= dt
			if tr.Timer <= 1e-9 {
				tr.Used = true
				raw := 1000.0
				if cs.HardMode {
					raw = 1500
				}
				for _, dir := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					cs.snakeRay(ctx, ops, tr.Cell, dir, raw, true)
				}
				mrEmitEvent(ctx, t, "main_reunion_flame_pulse", "trap_021_flame")
			}

		case "trap_022_frosts_friend":
			tr.Timer -= dt
			if tr.Timer <= 0 {
				tr.Timer += 15.0
				targetCell := [2]int{tr.Cell[0] - 1, tr.Cell[1]}
				for _, e := range enemies {
					if e == nil || !e.alive() || e.leaked || e.offMap {
						continue
					}
					if mrEnemyCell(e) == targetCell {
						e.applyCold(10.0, true)
					}
				}
				mrEmitEvent(ctx, t, "main_reunion_frosts_friend_pulse", "trap_022_frosts_friend")
			}

		case "trap_023_ore_friend":
			tr.Timer -= dt
			if tr.Timer <= 0 {
				tr.Timer += 15.0
				targetCell := [2]int{tr.Cell[0] - 1, tr.Cell[1]}
				for _, e := range enemies {
					if e == nil || !e.alive() || e.leaked || e.offMap {
						continue
					}
					if mrEnemyCell(e) == targetCell {
						e.takeTyped(2000.0, "TRUE", nil, false)
					}
				}
				mrEmitEvent(ctx, t, "main_reunion_ore_friend_pulse", "trap_023_ore_friend")
			}

		case "trap_011_ore":
			tr.Timer -= dt
			if tr.Timer <= 0 {
				tr.Timer += 7.0
				targetCell := [2]int{tr.Cell[0] - 1, tr.Cell[1]}
				for _, op := range ops {
					if op == nil || !op.alive() {
						continue
					}
					if mrOpCell(op) == targetCell {
						op.take(500.0)
					}
				}
				for _, e := range enemies {
					if e == nil || !e.alive() || e.leaked || e.offMap {
						continue
					}
					// 爱国者免疫源石祭坛脉冲
					if st, has := getEnemyActState[mainReunionEnemyState](e, mainReunionID); has && st.BossKind == mrBossPatrt {
						continue
					}
					if mrEnemyCell(e) == targetCell {
						if notifySotiwzOrePulse(ctx, e) {
							continue
						}
						e.takeTyped(500.0, "TRUE", nil, false)
					}
				}
				mrEmitEvent(ctx, t, "main_reunion_ore_pulse", "trap_011_ore")
			}

		case "trap_012_mine":
			if tr.ArmRem > 0 {
				tr.ArmRem = math.Max(0, tr.ArmRem-dt)
				continue
			}
			triggered := false
			for _, e := range enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.spec.IsFlying {
					continue
				}
				if mrEnemyCell(e) == tr.Cell || mrDist(e.position, [2]float64{float64(tr.Cell[0]), float64(tr.Cell[1])}) <= 0.6 {
					triggered = true
					break
				}
			}
			if triggered {
				tr.Used = true
				minePos := [2]float64{float64(tr.Cell[0]), float64(tr.Cell[1])}
				for _, e := range enemies {
					if e == nil || !e.alive() || e.leaked || e.offMap || e.spec.IsFlying {
						continue
					}
					if mrDist(e.position, minePos) <= 1.0 {
						e.takeTyped(2000.0, "TRUE", nil, false)
						if st, has := getEnemyActState[mainReunionEnemyState](e, mainReunionID); has {
							st.MineVulnRem = math.Max(st.MineVulnRem, 15.0)
						}
					}
				}
				mrEmitEvent(ctx, t, "main_reunion_mine_detonate", "trap_012_mine")
			}

		case "trap_010_frosts":
			tr.Timer -= dt
			if tr.Timer <= 0 {
				tr.Timer += 15.0
				targetCell := [2]int{tr.Cell[0] - 1, tr.Cell[1]}
				for _, op := range ops {
					if op == nil || !op.alive() {
						continue
					}
					if mrOpCell(op) == targetCell {
						cs.applyOperatorCold(op, 10.0)
					}
				}
				mrEmitEvent(ctx, t, "main_reunion_frosts_pulse", "trap_010_frosts")
			}

		case "trap_007_ballis":
			tr.Timer -= dt
			if tr.Timer <= 0 {
				tr.Timer += 5.0
				hit := cs.findFirstOpInDir(ops, tr.Cell, tr.Dir)
				if hit != nil {
					dmg := resolveDamage(3000.0, "PHYSICAL", 1.0, hit.defense(), hit.res(), hit.dodgeVs("PHYSICAL"))
					hit.take(dmg)
					mrEmitEvent(ctx, t, "main_reunion_ballista_hit", hit.spec.Name)
				}
			}
		}
	}
}

func (cs *mainReunionCtxState) findFirstOpInDir(ops []*operator, origin [2]int, dir string) *operator {
	var best *operator
	bestDist := math.MaxFloat64
	for _, op := range ops {
		if op == nil || !op.alive() {
			continue
		}
		oc := mrOpCell(op)
		dx := oc[0] - origin[0]
		dy := oc[1] - origin[1]
		var d float64
		switch dir {
		case "Right":
			if dy != 0 || dx <= 0 {
				continue
			}
			d = float64(dx)
		case "Left":
			if dy != 0 || dx >= 0 {
				continue
			}
			d = float64(-dx)
		case "Up":
			if dx != 0 || dy <= 0 {
				continue
			}
			d = float64(dy)
		case "Down":
			if dx != 0 || dy >= 0 {
				continue
			}
			d = float64(-dy)
		default:
			if dy != 0 || dx <= 0 {
				continue
			}
			d = float64(dx)
		}
		if d < bestDist {
			bestDist = d
			best = op
		}
	}
	return best
}

// ---- 各首领逐帧逻辑 ----

func (cs *mainReunionCtxState) tickTalula(ctx *simCtx, e *enemy, st *mainReunionEnemyState, ops []*operator, dt, t float64) {
	if !st.HalfHP && e.hp <= e.spec.HP*0.5 {
		st.HalfHP = true
		if st.DragonFireTimer > 7.0 {
			st.DragonFireTimer = 7.0
		}
		if st.DanceFireTimer > 15.0 {
			st.DanceFireTimer = 15.0
		}
		mrEmitEvent(ctx, t, "main_reunion_talula_halfhp", e.spec.Name)
	}

	dfCD := 19.0
	danceCD := 40.0
	if st.HalfHP {
		dfCD = 7.0
		danceCD = 15.0
	}

	st.DragonFireTimer -= dt
	if st.DragonFireTimer <= 0 {
		st.DragonFireTimer += dfCD
		for _, op := range chapterTargets(e, ops, 0, t) {
			if !cs.hasDragonFire(op) {
				cs.applyDragonFire(op)
				mrEmitEvent(ctx, t, "main_reunion_dragon_fire", op.spec.Name)
				break
			}
		}
	}

	st.DanceFireTimer -= dt
	if st.DanceFireTimer <= 0 {
		st.DanceFireTimer += danceCD
		atk := e.atk()
		for _, op := range ops {
			if op == nil || !op.alive() {
				continue
			}
			if mrDist(e.position, op.cell) <= 2.5 {
				dmg := resolveDamage(atk, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
				op.take(dmg)
			}
		}
		mrEmitEvent(ctx, t, "main_reunion_dance_fire", e.spec.Name)
	}
}

// Blink owns route progress. Legacy specs without MOVE metadata use the
// next polyline vertex. The skill delay is internal to the 2.42s absence.
func (cs *mainReunionCtxState) tickSingerBlink(e *enemy, st *mainReunionEnemyState, dt float64) bool {
	st.BlinkCD -= dt
	if st.BlinkRem > 0 {
		st.BlinkRem -= dt
		if st.BlinkRem > 1e-9 {
			return true
		}
		st.BlinkRem = 0
		e.invincible = st.BlinkInvincible
		if !st.BlinkUntargetable {
			e.targetFree &^= tfUntargetable
		}
		e.spec.Immunities = st.BlinkImmunities
		for e.legIndex < len(e.spec.Legs) {
			leg := e.spec.Legs[e.legIndex]
			if leg.Kind != "walk" {
				e.nextLeg()
				continue
			}
			dist := 0.0
			for i := 1; i < len(leg.Points); i++ {
				a, b := leg.Points[i-1], leg.Points[i]
				dist += math.Hypot(b[0]-a[0], b[1]-a[1])
				if dist <= e.legU+1e-9 {
					continue
				}
				if st.BlinkStop < len(cs.SingerStops) && victoriaDistCell(b, cs.SingerStops[st.BlinkStop]) > 1e-6 && i < len(leg.Points)-1 {
					continue
				}
				e.progress += dist - e.legU
				e.position, e.legU = b, dist
				st.BlinkStop++
				if i == len(leg.Points)-1 || (leg.Length > 0 && dist >= leg.Length-1e-9) {
					e.nextLeg()
				}
				return true
			}
			e.nextLeg()
		}
		return true
	}
	if st.BlinkCD > 1e-9 || e.legIndex >= len(e.spec.Legs) || e.spec.Legs[e.legIndex].Kind == "static" {
		return false
	}
	st.BlinkCD += st.BlinkPeriod
	st.BlinkRem = 2.42
	st.BlinkInvincible, st.BlinkUntargetable = e.invincible, e.targetFree&tfUntargetable != 0
	st.BlinkImmunities = e.spec.Immunities
	e.spec.Immunities = make(map[string]bool, len(st.BlinkImmunities)+1)
	for k, v := range st.BlinkImmunities {
		e.spec.Immunities[k] = v
	}
	e.spec.Immunities["unbalancedImmune"] = true
	e.invincible = true
	e.targetFree |= tfUntargetable
	releaseEnemyBlock(e)
	return true
}

func (cs *mainReunionCtxState) tickSmephi(ctx *simCtx, e *enemy, st *mainReunionEnemyState, ops []*operator, enemies []*enemy, dt, t float64) {
	// 1. 毒粉结算（最多 5 层，每层 30s，每秒每层 50 / Lv1 80 真实伤害）
	if len(st.PoisonStacks) > 0 {
		kept := st.PoisonStacks[:0]
		for _, rem := range st.PoisonStacks {
			rem -= dt
			if rem > 0 {
				kept = append(kept, rem)
			}
		}
		st.PoisonStacks = kept
		st.PoisonTick += dt
		for st.PoisonTick >= 1.0-1e-9 {
			st.PoisonTick -= 1.0
			if len(st.PoisonStacks) == 0 {
				break
			}
			perStack := 50.0
			if e.spec.Level >= 1 {
				perStack = 80.0
			}
			dmg := float64(len(st.PoisonStacks)) * perStack
			for _, op := range ops {
				if op != nil && op.alive() {
					op.take(dmg)
				}
			}
		}
	}

	// 2. 重生读秒
	if st.Reborning {
		st.RebornRem -= dt
		if st.RebornRem <= 0 {
			st.Reborning = false
			e.invincible = false
			st.Phase = st.PendingNext
			if st.Phase == 2 {
				e.hp = e.spec.HP
				e.invincibleUntil = math.Max(e.invincibleUntil, t+2.0)
				st.DormantRem = 100.0
				mrEmitEvent(ctx, t, "main_reunion_smephi_phase2", e.spec.Name)
			} else if st.Phase == 3 {
				e.hp = math.Max(e.spec.HP*0.5, st.DormantExitHP)
				e.invincibleUntil = math.Max(e.invincibleUntil, t+2.6)
				st.NextThreshold = (e.hp / e.spec.HP) - 0.15
				mrEmitEvent(ctx, t, "main_reunion_smephi_phase3", e.spec.Name)
			}
		}
		return
	}

	// 3. 阶段逻辑
	switch st.Phase {
	case 1:
		hpRatio := e.hp / math.Max(1.0, e.spec.HP)
		for st.NextThreshold > 0.05 && hpRatio <= st.NextThreshold+1e-9 {
			st.addPoisonStack(30.0)
			e.invincibleUntil = math.Max(e.invincibleUntil, t+1.0)
			st.NextThreshold -= 0.20
			mrEmitEvent(ctx, t, "main_reunion_smephi_poison_stack", e.spec.Name)
		}
	case 2:
		// 休眠态：每秒自回 200 HP，最长 100s
		e.hp = math.Min(e.spec.HP, e.hp+200.0*dt)
		st.DormantRem -= dt
		if st.DormantRem <= 0 {
			st.Reborning = true
			st.RebornRem = 2.6
			st.PendingNext = 3
			st.DormantExitHP = e.hp
			e.invincible = true
			releaseEnemyBlock(e)
			mrEmitEvent(ctx, t, "main_reunion_smephi_dormant_timeout", e.spec.Name)
		}
		return
	case 3:
		hpRatio := e.hp / math.Max(1.0, e.spec.HP)
		for st.NextThreshold > 0.05 && hpRatio <= st.NextThreshold+1e-9 {
			st.addPoisonStack(30.0)
			st.NextThreshold -= 0.15
			mrEmitEvent(ctx, t, "main_reunion_smephi_poison_stack", e.spec.Name)
		}
	}

	if cs.tickSingerBlink(e, st, dt) {
		return
	}
	// 4. 治疗技能 (cd=10 / init=0)
	st.HealTimer -= dt
	if st.HealTimer <= 0 {
		st.HealTimer += 10.0
		healAmt := e.atk()
		for _, ally := range enemies {
			if ally == nil || !ally.alive() || ally.leaked || ally.offMap || ally.hp >= ally.spec.HP {
				continue
			}
			ally.hp = math.Min(ally.spec.HP, ally.hp+healAmt)
		}
		mrEmitEvent(ctx, t, "main_reunion_smephi_heal", e.spec.Name)
	}
}

func (st *mainReunionEnemyState) addPoisonStack(dur float64) {
	if len(st.PoisonStacks) < 5 {
		st.PoisonStacks = append(st.PoisonStacks, dur)
		return
	}
	// 已满 5 层：刷新剩余时间最短的那一层
	minIdx := 0
	for i := 1; i < len(st.PoisonStacks); i++ {
		if st.PoisonStacks[i] < st.PoisonStacks[minIdx] {
			minIdx = i
		}
	}
	st.PoisonStacks[minIdx] = dur
}

func (cs *mainReunionCtxState) tickBsnake(ctx *simCtx, e *enemy, st *mainReunionEnemyState, ops []*operator, dt, t float64) {
	// 1. 重生读秒 (5s)
	if st.Reborning {
		if t+1e-9 >= st.SnakeVanishAt {
			st.Reborning = false
			st.Phase = st.PendingNext
			if st.Phase == 2 {
				e.spec.HP *= 1.5 // P2 maxHP +50%
				e.hp = e.spec.HP
				st.ScreenReturnInvinc = 15.0
				st.DieAfterScreen = false
			} else if st.Phase == 3 {
				e.hp = 1
				st.ScreenReturnInvinc = 0
				st.DieAfterScreen = true
			}
			// 立即进入 28s 全屏黑火 (ScreenAttack)
			st.ScreenActive = true
			e.offMap = true
			ctx.absentSnake = e
			st.ScreenRem = 28.0
			st.ScreenWaveTimer = 2.0
			st.ScreenWavesLeft = 10
			e.invincible = true
			e.spec.Unblockable = true
			releaseEnemyBlock(e)
			mrScreenEvent(ctx, t, "main_reunion_bsnake_screen_start", e)
		}
		return
	}

	// 2. 全屏黑火 (ScreenAttack: 28s 无敌/不可阻挡/缴械，每 2s 一波共 10 波)
	if st.ScreenActive {
		st.ScreenRem -= dt
		if st.ScreenWavesLeft > 0 {
			st.ScreenWaveTimer -= dt
			if st.ScreenWaveTimer <= 1e-9 {
				st.ScreenWaveTimer += 2.0
				st.ScreenWavesLeft--
				cs.snakeWall(ctx, ops, e.atk())
				mrEmitEvent(ctx, t, "main_reunion_bsnake_screen_wave", e.spec.Name)
			}
		}
		if st.ScreenRem <= 1e-9 {
			st.ScreenActive = false
			e.offMap = false
			e.routePaused = false
			ctx.absentSnake = nil
			e.invincible = false
			e.spec.Unblockable = st.OrigUnblockable
			if st.DieAfterScreen {
				e.hp = 0
				e.deathTime = t
				releaseEnemyBlock(e)
				mrScreenEvent(ctx, t, "main_reunion_bsnake_final_death", e)
			} else if st.ScreenReturnInvinc > 0 {
				e.invincibleUntil = math.Max(e.invincibleUntil, t+st.ScreenReturnInvinc)
				mrScreenEvent(ctx, t, "main_reunion_bsnake_screen_end", e)
			}
		}
		return
	}

	if st.Phase == 2 && st.FlameIndex < len(cs.FlameGroups) {
		st.FlameTimer -= dt
		if st.FlameTimer <= 1e-9 {
			for _, cell := range cs.FlameGroups[st.FlameIndex] {
				cs.Traps = append(cs.Traps, &mainReunionTrapRuntime{Key: "trap_021_flame", Cell: cell, Timer: 25})
			}
			st.FlameIndex++
			st.FlameTimer += 50
			mrEmitEvent(ctx, t, "main_reunion_bsnake_summon", e.spec.Name)
		}
	}
	// 3. Ignite (cd=19/init=19)：按嘲讽优先、后部署优先对至多 2 名未携带烈焚灼息的可选中我方单位施加
	st.IgniteTimer -= dt
	if st.IgniteTimer <= 1e-9 {
		st.IgniteTimer += 19.0
		var cands []*operator
		for _, op := range ops {
			if op == nil || !op.alive() || cs.hasDragonFire(op) {
				continue
			}
			if !CanEnemySelectOperator(e, op, selAbility, op.blockCamo, t) {
				continue
			}
			cands = append(cands, op)
		}
		sort.SliceStable(cands, func(i, j int) bool {
			ti := cands[i].tauntLevel() + cands[i].trenchTauntDelta
			tj := cands[j].tauntLevel() + cands[j].trenchTauntDelta
			if ti != tj {
				return ti > tj
			}
			return cands[i].deploySeq > cands[j].deploySeq
		})
		cnt := 0
		for _, op := range cands {
			cs.applyDragonFire(op)
			cnt++
			if cnt >= 2 {
				break
			}
		}
		if cnt > 0 {
			mrEmitEvent(ctx, t, "main_reunion_bsnake_ignite", e.spec.Name)
		}
	}

	// 4. DragonFireExplode (cd=35/init=35)：引爆所有携带烈焚灼息的干员并溅射四邻
	st.ExplodeTimer -= dt
	if st.ExplodeTimer <= 1e-9 {
		st.ExplodeTimer += 35.0
		var afflicted []*operator
		for _, op := range ops {
			if op != nil && op.alive() && cs.hasDragonFire(op) {
				afflicted = append(afflicted, op)
			}
		}
		if len(afflicted) > 0 {
			atk := e.atk()
			for _, srcOp := range afflicted {
				// PRTS「引爆」按目标顺序结算。前一次溅射可能已击倒后续目标。
				if !srcOp.alive() || !cs.hasDragonFire(srcOp) {
					continue
				}
				srcCell := mrOpCell(srcOp)
				dmg := resolveDamage(atk, "MAGIC", 1.0, srcOp.defense(), srcOp.res(), srcOp.dodgeVs("MAGIC"))
				srcOp.takeWithMeta(dmg, "MAGIC", nil, 0)
				// 目标已退场时无法移除灼息，后续溅射中断。
				delete(cs.DragonFire, srcOp)
				if !srcOp.alive() {
					continue
				}
				for _, adj := range ops {
					if adj == nil || !adj.alive() || adj == srcOp {
						continue
					}
					ac := mrOpCell(adj)
					manh := int(math.Abs(float64(ac[0]-srcCell[0])) + math.Abs(float64(ac[1]-srcCell[1])))
					if manh <= 1 {
						admg := resolveDamage(atk, "MAGIC", 1.0, adj.defense(), adj.res(), adj.dodgeVs("MAGIC"))
						adj.takeWithMeta(admg, "MAGIC", nil, 0)
						cs.applyDragonFire(adj)
					}
				}
			}
			mrEmitEvent(ctx, t, "main_reunion_bsnake_explode", e.spec.Name)
		}
	}
}

func patriotRebornDuration(e *enemy) float64 {
	if d := e.spec.PatriotRebornDuration; d > 0 {
		return d
	}
	return 60
}

func (cs *mainReunionCtxState) tickPatriot(ctx *simCtx, e *enemy, st *mainReunionEnemyState, ops []*operator, dt, t float64) {
	// 重生中与 P2 均每 0.8s 触发 Immo[Rage]
	if st.Reborning || st.Phase >= 2 {
		st.ImmoTimer -= dt
		if st.ImmoTimer <= 0 {
			st.ImmoTimer += 0.8
			scale := 0.0521
			if e.spec.Level >= 1 {
				scale = 0.05
			}
			dmg := e.atk() * scale
			for _, op := range ops {
				if op == nil || !op.alive() || cs.isHighGroundOp(op) {
					continue
				}
				if mrDist(e.position, op.cell) <= 1.75 {
					op.take(dmg)
				}
			}
		}
	}

	if st.Reborning {
		// 重生期间逐步回满血
		e.hp = math.Min(e.spec.HP, e.hp+e.spec.HP*(dt/patriotRebornDuration(e)))
		st.RebornRem -= dt
		if st.RebornRem <= 0 {
			st.Reborning = false
			st.Phase = 2
			e.hp = e.spec.HP
			e.invincible = false
			e.spec.Unblockable = st.OrigUnblockable
			e.invincibleUntil = math.Max(e.invincibleUntil, t+15.0)
			if !st.P2Applied {
				st.P2Applied = true
				e.spec.Interval = math.Max(0.2, e.spec.Interval-0.4)
				e.spec.ApplyWay = "RANGED"
				if e.spec.AttackRange < 0.85 {
					e.spec.AttackRange = 0.85
				}
			}
			st.SpearTimer = 15.0
			mrEmitEvent(ctx, t, "main_reunion_patriot_p2", e.spec.Name)
		}
		return
	}

	// P2 throwspear[Rage] (cd=20/init=15)：锁定半径 20 内最远的高台干员，1.35*ATK 物理
	if st.Phase >= 2 {
		st.SpearTimer -= dt
		if st.SpearTimer <= 0 {
			st.SpearTimer += 20.0
			var farthest *operator
			bestDist := -1.0
			for _, op := range ops {
				if op == nil || !CanEnemySelectOperator(e, op, selAbility, op.blockCamo, t) || !cs.isHighGroundOp(op) {
					continue
				}
				d := mrDist(e.position, op.cell)
				if d <= 20.0 && (d > bestDist || d == bestDist && higherEnemyPriority(op, farthest)) {
					bestDist = d
					farthest = op
				}
			}
			if farthest != nil {
				dmg := resolveDamage(e.atk(), "PHYSICAL", 1.35, farthest.defense(), farthest.res(), farthest.dodgeVs("PHYSICAL"))
				farthest.take(dmg)
				mrEmitEvent(ctx, t, "main_reunion_patriot_spear", farthest.spec.Name)
			}
		}
	}
}

func (cs *mainReunionCtxState) tickFrstar2(ctx *simCtx, e *enemy, st *mainReunionEnemyState, ops []*operator, dt, t float64) {
	if st.Reborning {
		st.RebornRem -= dt
		if st.RebornRem <= 0 {
			st.Reborning = false
			st.Phase = 2
			e.hp = e.spec.HP
			e.invincible = false
			e.spec.Unblockable = st.OrigUnblockable
			invDur := 20.0
			if e.spec.Level >= 1 {
				invDur = 25.0
			}
			e.invincibleUntil = math.Max(e.invincibleUntil, t+invDur)
			mrEmitEvent(ctx, t, "main_reunion_frstar2_p2", e.spec.Name)
		}
		return
	}

	// 6-17 特殊体 (enemy_1510_frstar2_s)：每秒流失 2000 HP
	if st.IsFrostNovaS {
		e.hp -= st.BloodDamage * dt
		if e.hp <= 1e-9 {
			e.hp = 0
			e.deathTime = t
			releaseEnemyBlock(e)
			return
		}
	}

	// Preserve the original non-S frame boundary.
	tolerance := 0.0
	if st.IsFrostNovaS {
		tolerance = 1e-9
	}
	// IceBurst (P1 r=2.0 / P2 r=3.3)
	st.IceBurstTimer -= dt
	if st.IceBurstTimer <= tolerance {
		st.IceBurstTimer += st.IceBurstCD
		r := 2.0
		if st.Phase >= 2 {
			r = 3.3
		}
		atk := e.atk()
		for _, op := range ops {
			if op == nil || !op.alive() {
				continue
			}
			if mrDist(e.position, op.cell) <= r {
				scale := 1.0
				if op.freezeTimer > 0 {
					scale = 2.0
				}
				dmg := resolveDamage(atk, "MAGIC", scale, op.defense(), op.res(), op.dodgeVs("MAGIC"))
				op.take(dmg)
				cs.applyOperatorCold(op, 10.0)
			}
		}
		mrEmitEvent(ctx, t, "main_reunion_ice_burst", e.spec.Name)
	}

	// IceShield：封锁半径 2.0 内 2/3 个可部署地块并直接击倒其上干员
	st.IceShieldTimer -= dt
	if st.IceShieldTimer <= tolerance {
		st.IceShieldTimer += st.IceShieldCD
		sealCnt := 2
		if st.IsFrostNovaS || st.Phase >= 2 {
			sealCnt = 3
		}
		cs.sealTilesAround(ctx, e.position, 2.0, sealCnt, ops, t, e.spec.Name)
	}
}

func (cs *mainReunionCtxState) tickFrstar(ctx *simCtx, e *enemy, st *mainReunionEnemyState, ops []*operator, dt, t float64) {
	if st.Reborning {
		st.RebornRem -= dt
		if st.RebornRem <= 0 {
			st.Reborning = false
			st.Phase = 2
			e.hp = e.spec.HP
			e.invincible = false
			e.spec.Unblockable = st.OrigUnblockable
			mrEmitEvent(ctx, t, "main_reunion_frstar_p2", e.spec.Name)
		}
		return
	}

	// ArcticBlast (cd=8.5/init=8.5)：r=2.0 造成 1.5*ATK 法术 + 8s 攻速 -50
	st.ArcticBlastTimer -= dt
	if st.ArcticBlastTimer <= 0 {
		st.ArcticBlastTimer += 8.5
		atk := e.atk()
		for _, op := range ops {
			if op == nil || !op.alive() {
				continue
			}
			if mrDist(e.position, op.cell) <= 2.0 {
				dmg := resolveDamage(atk, "MAGIC", 1.5, op.defense(), op.res(), op.dodgeVs("MAGIC"))
				op.take(dmg)
				cs.applyOperatorAspdDebuff(op, -50.0, 8.0)
			}
		}
		mrEmitEvent(ctx, t, "main_reunion_arctic_blast", e.spec.Name)
	}

	// IceShield (cd=30/init=30)：封锁 2 格
	st.IceShieldTimer -= dt
	if st.IceShieldTimer <= 0 {
		st.IceShieldTimer += 30.0
		cs.sealTilesAround(ctx, e.position, 2.0, 2, ops, t, e.spec.Name)
	}
}

func (cs *mainReunionCtxState) sealTilesAround(ctx *simCtx, center [2]float64, radius float64, count int, ops []*operator, t float64, who string) {
	type candTile struct {
		cell  [2]int
		dist  float64
		hasOp bool
	}
	var cands []candTile
	opAt := map[[2]int]*operator{}
	for _, op := range ops {
		if op != nil && op.alive() {
			opAt[mrOpCell(op)] = op
		}
	}

	if len(cs.DeployableCells) > 0 {
		for cell := range cs.DeployableCells {
			if cs.SealedCells[cell] {
				continue
			}
			d := mrDist(center, [2]float64{float64(cell[0]), float64(cell[1])})
			if d <= radius {
				cands = append(cands, candTile{cell: cell, dist: d, hasOp: opAt[cell] != nil})
			}
		}
	} else {
		// 合成测试未提供地图时，优先候选在场干员所在格与周围格
		seen := map[[2]int]bool{}
		for cell := range opAt {
			if cs.SealedCells[cell] {
				continue
			}
			d := mrDist(center, [2]float64{float64(cell[0]), float64(cell[1])})
			if d <= radius {
				cands = append(cands, candTile{cell: cell, dist: d, hasOp: true})
				seen[cell] = true
			}
		}
		cx, cy := int(math.RoundToEven(center[0])), int(math.RoundToEven(center[1]))
		for dx := -2; dx <= 2; dx++ {
			for dy := -2; dy <= 2; dy++ {
				cell := [2]int{cx + dx, cy + dy}
				if seen[cell] || cs.SealedCells[cell] {
					continue
				}
				d := mrDist(center, [2]float64{float64(cell[0]), float64(cell[1])})
				if d <= radius {
					cands = append(cands, candTile{cell: cell, dist: d})
				}
			}
		}
	}

	// 优先封锁有干员站立的格，其次按距离升序与坐标确定性排序
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].hasOp != cands[j].hasOp {
			return cands[i].hasOp
		}
		if math.Abs(cands[i].dist-cands[j].dist) > 1e-6 {
			return cands[i].dist < cands[j].dist
		}
		if cands[i].cell[0] != cands[j].cell[0] {
			return cands[i].cell[0] < cands[j].cell[0]
		}
		return cands[i].cell[1] < cands[j].cell[1]
	})

	sealed := 0
	for _, ct := range cands {
		if sealed >= count {
			break
		}
		cs.SealedCells[ct.cell] = true
		sealed++
		if op := opAt[ct.cell]; op != nil && op.alive() {
			op.take(op.hp + 999999.0)
		}
	}
	if sealed > 0 {
		mrEmitEvent(ctx, t, "main_reunion_ice_shield", who)
	}
}

func (cs *mainReunionCtxState) tickMephi(ctx *simCtx, e *enemy, st *mainReunionEnemyState, enemies []*enemy, dt, t float64) {
	st.MephiHealTimer -= dt
	if st.MephiHealTimer <= 0 {
		st.MephiHealTimer += 6.0
		var injured []*enemy
		for _, ally := range enemies {
			if ally == nil || !ally.alive() || ally.leaked || ally.offMap || ally.hp >= ally.spec.HP {
				continue
			}
			injured = append(injured, ally)
		}
		sort.Slice(injured, func(i, j int) bool {
			return injured[i].hp/math.Max(1, injured[i].spec.HP) < injured[j].hp/math.Max(1, injured[j].spec.HP)
		})
		healAmt := e.atk()
		limit := 3
		if len(injured) < limit {
			limit = len(injured)
		}
		for i := 0; i < limit; i++ {
			injured[i].hp = math.Min(injured[i].spec.HP, injured[i].hp+healAmt)
		}
		if limit > 0 {
			mrEmitEvent(ctx, t, "main_reunion_mephi_heal", e.spec.Name)
		}
	}
}

func (cs *mainReunionCtxState) tickFaust(ctx *simCtx, e *enemy, st *mainReunionEnemyState, ops []*operator, dt, t float64) {
	st.CritTimer -= dt
	if st.CritTimer <= 0 {
		cd := 17.0
		scale := 2.0
		if e.spec.Level >= 1 {
			cd = 30.0
			scale = 2.5
		}
		st.CritTimer += cd
		if candidates := chapterTargets(e, ops, e.spec.AttackRange, t); len(candidates) > 0 {
			tgt := candidates[0]
			atkVal := e.atk()
			sc := scale
			deliver := func(hitT float64, _ *Verdict) {
				if tgt == nil || !tgt.alive() {
					return
				}
				dmg := resolveDamage(atkVal, "PHYSICAL", sc, tgt.defense(), tgt.res(), tgt.dodgeVs("PHYSICAL"))
				tgt.take(dmg)
				mrEmitEvent(ctx, hitT, "main_reunion_faust_crit", tgt.spec.Name)
			}
			if !spawnEnemySkillProjectile(ctx, e, tgt, [2]float64{}, false, "CriticalHit", "projectile_faust_s1", e.spec.Name+"→"+tgt.spec.Name, t, deliver) {
				deliver(t, ctx.verdict)
			}
		}
	}
}

func (cs *mainReunionCtxState) tickCrownslayer(ctx *simCtx, e *enemy, st *mainReunionEnemyState, dt, t float64) {
	if st.BlinkUnblockRem > 0 {
		st.BlinkUnblockRem -= dt
		if st.BlinkUnblockRem <= 0 {
			st.BlinkUnblockRem = 0
			e.spec.Unblockable = st.OrigUnblockable
		}
	}
	if st.BlinkTimer > 0 {
		st.BlinkTimer = math.Max(0, st.BlinkTimer-dt)
	}
	if e.blockedBy != nil && st.BlinkTimer <= 0 {
		st.BlinkTimer = 15.0
		st.BlinkUnblockRem = 1.0
		e.spec.Unblockable = true
		releaseEnemyBlock(e)
		mainReunionAdvanceEnemy(e, 1.5)
		mrEmitEvent(ctx, t, "main_reunion_crowns_blink", e.spec.Name)
	}
}

func mainReunionAdvanceEnemy(e *enemy, dist float64) {
	if e == nil || dist <= 0 {
		return
	}
	rem := dist
	for rem > 1e-9 && e.legIndex < len(e.spec.Legs) {
		leg := e.spec.Legs[e.legIndex]
		if leg.Kind != "walk" || len(leg.Points) < 2 || leg.Length <= 0 {
			e.legIndex++
			e.legU = 0
			continue
		}
		avail := leg.Length - e.legU
		if rem < avail {
			e.legU += rem
			e.progress += rem
			rem = 0
		} else {
			e.progress += avail
			rem -= avail
			e.legIndex++
			e.legU = 0
		}
	}
	// 根据最新 legIndex / legU 插值坐标
	if e.legIndex < len(e.spec.Legs) {
		leg := e.spec.Legs[e.legIndex]
		if leg.Kind == "walk" && len(leg.Points) >= 2 && leg.Length > 0 {
			accum := 0.0
			for i := 0; i < len(leg.Points)-1; i++ {
				p0, p1 := leg.Points[i], leg.Points[i+1]
				segLen := mrDist(p0, p1)
				if e.legU <= accum+segLen+1e-9 && segLen > 0 {
					frac := math.Max(0, math.Min(1, (e.legU-accum)/segLen))
					e.position = [2]float64{
						p0[0] + (p1[0]-p0[0])*frac,
						p0[1] + (p1[1]-p0[1])*frac,
					}
					return
				}
				accum += segLen
			}
			e.position = leg.Points[len(leg.Points)-1]
			return
		}
	} else if len(e.spec.Legs) > 0 {
		last := e.spec.Legs[len(e.spec.Legs)-1]
		if len(last.Points) > 0 {
			e.position = last.Points[len(last.Points)-1]
			return
		}
	}
	e.position[0] += dist
}

func (cs *mainReunionCtxState) tickW(ctx *simCtx, e *enemy, st *mainReunionEnemyState, ops []*operator, dt, t float64) {
	if !st.HalfHP && e.hp <= e.spec.HP*0.5 {
		st.HalfHP = true
		st.C4Timer = 0 // 低于 50% HP 立刻重置 C4 冷却并提升至 3 目标
		mrEmitEvent(ctx, t, "main_reunion_w_halfhp", e.spec.Name)
	}
	st.C4Timer -= dt
	if st.C4Timer <= 0 {
		st.C4Timer += 20.0
		maxTargets := 1
		if st.HalfHP {
			maxTargets = 3
		}
		cands := chapterTargets(e, ops, 0, t)
		// C4 prioritizes proximity, retaining normal priority at equal distance.
		sort.SliceStable(cands, func(i, j int) bool {
			return mrDist(e.position, cands[i].cell) < mrDist(e.position, cands[j].cell)
		})
		atk := e.atk()
		planted := 0
		for _, tgt := range cands {
			if planted >= maxTargets {
				break
			}
			cs.C4Bombs = append(cs.C4Bombs, &mainReunionC4Bomb{
				Target: tgt,
				Owner:  e,
				Rem:    3.2,
				ATK:    atk,
			})
			planted++
		}
		if planted > 0 {
			mrEmitEvent(ctx, t, "main_reunion_w_c4_plant", e.spec.Name)
		}
	}
}

func (cs *mainReunionCtxState) snakeWall(ctx *simCtx, ops []*operator, atk float64) {
	h := cs.MapH
	if h == 0 {
		for _, o := range ops {
			if o != nil {
				h = max(h, mrOpCell(o)[1]+1)
			}
		}
	}
	for y := 0; y < h; y++ {
		cs.snakeRay(ctx, ops, [2]int{-1, y}, [2]int{1, 0}, atk, false)
	}
}

// Resolve first collision against the live field, including moving escorts.
func (cs *mainReunionCtxState) snakeRay(ctx *simCtx, _ []*operator, origin, dir [2]int, atk float64, burn bool) {
	hitOp := func(o *operator, hitT float64, verdict *Verdict) {
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: hitT, Kind: "main_reunion_fireball_hit", Who: o.spec.Name})
		} else {
			mrEmitEvent(ctx, hitT, "main_reunion_fireball_hit", o.spec.Name)
		}
		o.takeWithMeta(resolveDamage(atk, "MAGIC", 1, o.defense(), o.res(), o.dodgeVs("MAGIC")), "MAGIC", nil, 0)
		if burn {
			cs.applyDragonFire(o)
		}
	}
	hitCiv := func(c *enemy, hitT float64, verdict *Verdict) {
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: hitT, Kind: "main_reunion_fireball_hit", Who: c.spec.Name})
		} else {
			mrEmitEvent(ctx, hitT, "main_reunion_fireball_hit", c.spec.Name)
		}
		if c.takeTyped(resolveDamage(atk, "MAGIC", 1, c.def(), c.res(), 0), "MAGIC", nil, false) > 0 && !c.alive() && c.act55 != nil {
			c.act55.civilianFatalSource = mrBossBsnake + "/ScreenAttack"
			if burn {
				c.act55.civilianFatalSource = "trap_021_flame"
			}
		}
	}
	projKey := "projectile_enemy_bsnake"
	abilityHint := "ScreenAttack"
	if burn {
		projKey = "projectile_flame"
		abilityHint = ""
	}
	projSpec, _ := resolveEnemyAbilityProjectile(mrBossBsnake, abilityHint, projKey)
	p := enemyShot(projSpec, [2]float64{float64(origin[0]), float64(origin[1])}, projKey, ctx.Time())
	if !burn && ctx.verdict != nil {
		p.barrage = &barragePath{launch: ctx.Time()}
		ctx.verdict.barragePaths = append(ctx.verdict.barragePaths, p.barrage)
	}
	p.Mode = ProjMoveLinear
	p.Dir = [2]float64{float64(dir[0]), float64(dir[1])}
	p.OnHitOp = func(_ *BattleProjectile, o *operator, t float64, v *Verdict) { hitOp(o, t, v) }
	p.OnHitCiv = func(_ *BattleProjectile, c *enemy, t float64, v *Verdict) { hitCiv(c, t, v) }
	ctx.enemyProjectiles.Spawn(p)
}
