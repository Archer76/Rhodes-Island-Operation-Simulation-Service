package main

import (
	"encoding/json"
	"math"
	"strings"
)

// enemy_act52side.go 实现 SideStory「昨日海」(act52side / YW) 全量活动机制：
// - 塑能砖 (`tile_alchemy_road`/`tile_alchemy_wall`)、能量束 (`trap_338_almytw` + 干员朝向) 与塑能力场（外围泛洪闭合算法）
// - 基质容器体系（小型容器 1/1 失活重生 + 大型容器超限 15s 瘫痪）与塑能基质 (`enemy_10212_klhz`)
// - 基质合成台 (`trap_331_spksum`) 手动技能与不甘的火 (`trap_332_blkcan`) 禁部署格
// - 全 10 组活动敌 + 首领「圣徒瓦列里奥」(`enemy_1594_presaint` / `_now`) P1/P2、【绝罚】灼燃、【审判】、【报偿】

const act52ID = "act52side"

func init() {
	registerActivityMechSpecBuilder(act52ID, buildAct52MechSpec)
	registerActivityBattleHook(act52BattleHook{})
}

type act52BeamSource struct {
	Cell [2]int `json:"cell"`
	Dir  string `json:"dir"`
}

type act52MechConfig struct {
	SynthRoutes  [][][2]int        `json:"synth_routes,omitempty"`
	Matrix       *SpawnSpec        `json:"matrix,omitempty"`
	Enabled      bool              `json:"enabled"`
	MapW         int               `json:"map_w"`
	MapH         int               `json:"map_h"`
	AlchemyCells [][2]int          `json:"alchemy_cells,omitempty"`
	Emitters     []act52BeamSource `json:"emitters,omitempty"`
	Synthesizers [][2]int          `json:"synthesizers,omitempty"`
	KlljsCDMul   float64           `json:"klljs_cd_mul,omitempty"`
	StackAddEX6  int               `json:"stack_add_ex6,omitempty"`
	BossLevel    int               `json:"boss_level,omitempty"` // 0=YW-8, 1=EX-8, 2=EX-8 4*
}

// A synthesizer may be on a wall. Prefer the nearest walkable tile,
// breaking ties in map order, then use the stage's automatic ground route.
func act52SynthRoute(st *Stage, cell [2]int) [][2]int {
	best := math.Inf(1)
	var start [2]int
	for y, row := range st.Map.Tiles {
		for x := range row {
			if d := math.Hypot(float64(x-cell[0]), float64(y-cell[1])); d < best && st.Map.Walkable(x, y) {
				start = [2]int{x, y}
				best = d
			}
		}
	}
	if math.IsInf(best, 1) {
		return nil
	}
	return st.PathFrom(start)
}

func buildAct52MechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	isAct52 := strings.HasPrefix(strings.ToLower(st.Code), "yw-") || strings.Contains(strings.ToLower(st.LevelID), "act52side")
	for _, r := range st.Runes {
		if r.Key == "env_system_new" && maskApplies(r.DifficultyMask, difficulty) {
			for _, b := range r.Blackboard {
				if b.Key == "key" && strings.TrimSpace(b.ValueStr) == "env_044_act52side" {
					isAct52 = true
				}
			}
		}
	}
	if !isAct52 {
		return nil
	}
	cfg := act52MechConfig{
		Enabled:    true,
		MapW:       st.Map.Width,
		MapH:       st.Map.Height,
		KlljsCDMul: 1.0,
	}
	for y := 0; y < st.Map.Height && y < len(st.Map.Tiles); y++ {
		for x := 0; x < st.Map.Width && x < len(st.Map.Tiles[y]); x++ {
			tk := st.Map.Tiles[y][x].Key
			if tk == "tile_alchemy_road" || tk == "tile_alchemy_wall" {
				cfg.AlchemyCells = append(cfg.AlchemyCells, [2]int{x, y})
			}
		}
	}
	if raw != nil && len(raw["predefines"]) > 0 {
		pre, err := parseChapterPredefines(raw["predefines"], st.Map.Height)
		if err != nil {
			return err
		}
		for _, tk := range pre.Tokens {
			cell := tk.Cell
			switch tk.Key {
			case "trap_338_almytw":
				cfg.Emitters = append(cfg.Emitters, act52BeamSource{
					Cell: cell, Dir: act52NormalizeDir(tk.Direction),
				})
			case "trap_331_spksum":
				cfg.Synthesizers = append(cfg.Synthesizers, cell)
				cfg.SynthRoutes = append(cfg.SynthRoutes, act52SynthRoute(st, cell))
			}
		}
	}
	if len(cfg.Synthesizers) > 0 {
		lib, err := LoadEnemyLibrary()
		if err != nil {
			return err
		}
		es, err := StatsForSpawn(lib, st, "enemy_10212_klhz", 0)
		if err != nil {
			return err
		}
		es = ApplyAttrMuls(es, ParseRuneMuls(st.Runes, difficulty))
		v := viewOf(es, es.EnemyID, es.Level, nil, nil, lib, false)
		if err := json.Unmarshal(mustJSON(unitSpecOf(v, 0, nil)), &cfg.Matrix); err != nil {
			return err
		}
	}
	for _, r := range st.Runes {
		if !maskApplies(r.DifficultyMask, difficulty) {
			continue
		}
		switch r.Key {
		case "enemy_skill_cd_mul":
			if v := bbNumber(r.Blackboard, "scale"); v != nil && *v > 0 {
				cfg.KlljsCDMul = *v
			}
		case "enemy_talent_blackb_add":
			if v := bbNumber(r.Blackboard, "init_stack_cnt"); v != nil && *v > 0 {
				cfg.StackAddEX6 = int(math.Round(*v))
			}
		}
	}
	if strings.Contains(strings.ToLower(st.LevelID), "ex08") || strings.EqualFold(st.Code, "YW-EX-8") {
		if difficulty == "FOUR_STAR" {
			cfg.BossLevel = 2
		} else {
			cfg.BossLevel = 1
		}
	}
	blob, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if out.MechConfig == nil {
		out.MechConfig = map[string]json.RawMessage{}
	}
	out.Mechanisms = append(out.Mechanisms, act52ID)
	out.MechConfig[act52ID] = blob
	return nil
}

func act52NormalizeDir(v any) string {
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

type act52BurnZone struct {
	Cell      [2]int
	Rem       float64
	TickAccum float64
	MagicDPS  float64
	BurnEPS   float64
}

type act52SynthState struct {
	Route [][2]int
	Cell  [2]int
	SP    float64
}

type act52CtxState struct {
	Matrix       *SpawnSpec
	SynthRNG     *probRNG
	Enabled      bool
	MapW, MapH   int
	AlchemyCells map[[2]int]bool
	Emitters     []act52BeamSource
	Synths       []*act52SynthState
	OpBeams      map[*operator]string
	LassoStunned map[*operator]bool
	BlockedCells map[[2]int]bool // trap_332_blkcan
	BurnZones    []*act52BurnZone

	BeamCells  map[[2]int]bool
	FieldCells map[[2]int]bool
	FieldDirty bool

	KlljsCDMul  float64
	StackAddEX6 int
	BossLevel   int
}

type act52EnemyState struct {
	BaseKind    string
	IsEliteVar  bool // _2 变体
	IsContainer bool
	IsLarge     bool
	FieldDrains bool // 是否在塑能力场内流失基质

	Stacks      int
	MaxStacks   int
	AtkPerStack float64
	DRPerStack  float64

	Inactive        bool
	Reborning       bool
	RebornRem       float64
	ParalyzeStunRem float64
	ScanAccum       float64
	FieldDrainAccum float64
	HitCount        int

	// 特定敌人技能冷却
	SkillCD      float64
	LassoTarget  *operator
	LassoRem     float64
	LassoTickAcc float64

	// 首领圣徒瓦列里奥
	IsBoss         bool
	BossLevel      int
	BossPhase      int // 1 | 2
	BossSP         int
	HeadshotRem    float64
	ShotgunCD      float64
	ShotgunRem     float64
	ShotgunTargets [][2]int
	AuraTickAcc    float64
}

func act52BaseKind(id string) (base string, isVar2 bool, initZero bool) {
	s := strings.TrimSpace(id)
	if strings.HasSuffix(s, "_a") || strings.HasSuffix(s, "_2_2") {
		initZero = true
		s = strings.TrimSuffix(s, "_a")
		s = strings.TrimSuffix(s, "_2_2")
	}
	if strings.HasSuffix(s, "_now") {
		s = strings.TrimSuffix(s, "_now")
	}
	if strings.HasSuffix(s, "_2") {
		isVar2 = true
		s = strings.TrimSuffix(s, "_2")
	}
	return s, isVar2, initZero
}

func act52DirVec(dir string) (int, int) {
	switch dir {
	case "Up":
		return 0, 1
	case "Down":
		return 0, -1
	case "Left":
		return -1, 0
	default:
		return 1, 0
	}
}

func (cs *act52CtxState) recomputeField(ctx *simCtx) {
	if cs.MapW <= 0 || cs.MapH <= 0 {
		return
	}
	// 1. 收集当前活跃 klhjd 阻断格
	shieldCells := map[[2]int]bool{}
	if ctx != nil && ctx.enemies != nil {
		for _, e := range *ctx.enemies {
			if e == nil || !e.alive() || e.leaked || e.offMap {
				continue
			}
			if st, ok := getEnemyActState[act52EnemyState](e, act52ID); ok && st.BaseKind == "enemy_10215_klhjd" && !st.Inactive && !st.Reborning {
				c := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				shieldCells[c] = true
			}
		}
	}

	beams := map[[2]int]bool{}
	traceBeam := func(start [2]int, dir string) {
		dx, dy := act52DirVec(dir)
		x, y := start[0], start[1]
		for x >= 0 && x < cs.MapW && y >= 0 && y < cs.MapH {
			c := [2]int{x, y}
			if shieldCells[c] {
				break
			}
			beams[c] = true
			x += dx
			y += dy
		}
	}
	for _, em := range cs.Emitters {
		traceBeam(em.Cell, em.Dir)
	}
	for op, dir := range cs.OpBeams {
		if op == nil || !op.alive() || cs.LassoStunned[op] {
			continue
		}
		oc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
		traceBeam(oc, dir)
	}
	cs.BeamCells = beams

	// 2. 外围 4 邻域泛洪求闭合内部格 + 直接围成闭合区的边界格
	outside := make([][]bool, cs.MapH)
	for y := 0; y < cs.MapH; y++ {
		outside[y] = make([]bool, cs.MapW)
	}
	queue := make([][2]int, 0, (cs.MapW+cs.MapH)*2)
	push := func(x, y int) {
		if x < 0 || x >= cs.MapW || y < 0 || y >= cs.MapH || outside[y][x] || beams[[2]int{x, y}] {
			return
		}
		outside[y][x] = true
		queue = append(queue, [2]int{x, y})
	}
	for x := 0; x < cs.MapW; x++ {
		push(x, 0)
		push(x, cs.MapH-1)
	}
	for y := 0; y < cs.MapH; y++ {
		push(0, y)
		push(cs.MapW-1, y)
	}
	dirs := [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, d := range dirs {
			push(cur[0]+d[0], cur[1]+d[1])
		}
	}

	field := map[[2]int]bool{}
	for y := 0; y < cs.MapH; y++ {
		for x := 0; x < cs.MapW; x++ {
			c := [2]int{x, y}
			if !beams[c] && !outside[y][x] {
				field[c] = true
				for _, d := range dirs {
					nc := [2]int{x + d[0], y + d[1]}
					if beams[nc] {
						field[nc] = true
					}
				}
			}
		}
	}
	cs.FieldCells = field
	cs.FieldDirty = false
}

type act52BattleHook struct{}

func (act52BattleHook) ActivityID() string { return act52ID }

func (act52BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	raw, ok := spec.MechConfig[act52ID]
	if !ok || len(raw) == 0 {
		return
	}
	var cfg act52MechConfig
	if err := json.Unmarshal(raw, &cfg); err != nil || !cfg.Enabled {
		return
	}
	ac := make(map[[2]int]bool, len(cfg.AlchemyCells))
	for _, c := range cfg.AlchemyCells {
		ac[c] = true
	}
	synths := make([]*act52SynthState, 0, len(cfg.Synthesizers))
	for i, sc := range cfg.Synthesizers {
		synth := &act52SynthState{Cell: sc}
		if i < len(cfg.SynthRoutes) {
			synth.Route = cfg.SynthRoutes[i]
		}
		synths = append(synths, synth)
	}
	cs := &act52CtxState{
		Matrix:       cfg.Matrix,
		Enabled:      true,
		MapW:         cfg.MapW,
		MapH:         cfg.MapH,
		AlchemyCells: ac,
		Emitters:     cfg.Emitters,
		Synths:       synths,
		OpBeams:      map[*operator]string{},
		LassoStunned: map[*operator]bool{},
		BlockedCells: map[[2]int]bool{},
		BeamCells:    map[[2]int]bool{},
		FieldCells:   map[[2]int]bool{},
		FieldDirty:   true,
		KlljsCDMul:   cfg.KlljsCDMul,
		StackAddEX6:  cfg.StackAddEX6,
		BossLevel:    cfg.BossLevel,
	}
	if cs.KlljsCDMul <= 0 {
		cs.KlljsCDMul = 1.0
	}
	cs.recomputeField(ctx)
	setCtxActState(ctx, act52ID, cs)
}

func (act52BattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs, ok := getCtxActState[act52CtxState](e.sim, act52ID)
	if !ok || !cs.Enabled {
		return
	}
	base, isVar2, initZero := act52BaseKind(e.spec.EnemyID)
	st := &act52EnemyState{
		BaseKind:   base,
		IsEliteVar: isVar2,
	}
	switch base {
	case "enemy_10212_klhz":
		// 塑能基质
	case "enemy_10213_klbm":
		e.spec.Unblockable = true
		st.IsContainer, st.FieldDrains = true, true
		st.Stacks, st.MaxStacks = 1, 1
	case "enemy_10214_klgn":
		st.IsContainer, st.FieldDrains = true, true
		st.Stacks, st.MaxStacks = 1, 1
	case "enemy_10215_klhjd":
		st.IsContainer, st.FieldDrains = true, false
		st.Stacks, st.MaxStacks = 1, 1
		e.blockConsume = 2
	case "enemy_10216_kltwhp":
		st.IsContainer, st.FieldDrains = true, true
		st.Stacks, st.MaxStacks = 1, 1
		st.SkillCD = 0
	case "enemy_10217_klljs":
		st.SkillCD = 10.0
	case "enemy_10218_klxl":
		st.IsContainer, st.IsLarge, st.FieldDrains = true, true, true
		st.Stacks, st.MaxStacks = 4, 5
	case "enemy_10219_klhjdd":
		st.IsContainer, st.IsLarge, st.FieldDrains = true, true, true
		st.Stacks, st.MaxStacks = 4+cs.StackAddEX6, 6+cs.StackAddEX6
		st.AtkPerStack = 180
		if isVar2 {
			st.AtkPerStack = 200
		}
		st.DRPerStack = 0.15
	case "enemy_10220_kljbp":
		st.IsContainer, st.IsLarge, st.FieldDrains = true, true, false
		st.Stacks, st.MaxStacks = 1+cs.StackAddEX6, 8+cs.StackAddEX6
		st.AtkPerStack = 100
		st.DRPerStack = 0.10
	case "enemy_1594_presaint":
		st.IsContainer, st.IsLarge, st.FieldDrains = true, true, true
		st.IsBoss = true
		st.BossLevel = cs.BossLevel
		st.BossPhase = 1
		st.Stacks, st.MaxStacks = 3, 6
		st.AtkPerStack = 100
		if cs.BossLevel > 0 {
			st.AtkPerStack = 130
		}
		st.DRPerStack = 0.12
		switch cs.BossLevel {
		case 0:
			st.ShotgunCD = 60
		case 1:
			st.ShotgunCD = 50
		default:
			st.ShotgunCD = 40
		}
	default:
		return
	}
	if initZero && st.IsContainer && !st.IsLarge {
		st.Stacks = 0
		st.Inactive = true
		e.hp = e.spec.HP * 0.6
		e.spec.Unblockable = true
	}
	setEnemyActState(e, act52ID, st)
}

func (act52BattleHook) ValidateOperatorDeploy(ctx *simCtx, op *operator, cell [2]int, t float64) ActivityDeployDecision {
	cs, ok := getCtxActState[act52CtxState](ctx, act52ID)
	if !ok || !cs.Enabled {
		return ActivityDeployDecision{}
	}
	if cs.BlockedCells[cell] {
		return ActivityDeployDecision{RejectReason: "不甘的火封锁地块，不可部署"}
	}
	return ActivityDeployDecision{}
}

func (act52BattleHook) OnOperatorDeploy(op *operator, ctx *simCtx, t float64) {
	cs, ok := getCtxActState[act52CtxState](ctx, act52ID)
	if !ok || !cs.Enabled || op == nil || op.isSummon {
		return
	}
	oc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
	if cs.AlchemyCells[oc] {
		// 从干员射程推断部署朝向（默认 Right）
		dir := "Right"
		for _, c := range op.spec.Range {
			dx, dy := c[0]-oc[0], c[1]-oc[1]
			if dx > 0 && math.Abs(float64(dx)) >= math.Abs(float64(dy)) {
				dir = "Right"
				break
			}
			if dx < 0 && math.Abs(float64(dx)) >= math.Abs(float64(dy)) {
				dir = "Left"
				break
			}
			if dy > 0 && math.Abs(float64(dy)) > math.Abs(float64(dx)) {
				dir = "Up"
				break
			}
			if dy < 0 && math.Abs(float64(dy)) > math.Abs(float64(dx)) {
				dir = "Down"
				break
			}
		}
		cs.OpBeams[op] = dir
		cs.FieldDirty = true
	}
}

func (act52BattleHook) OnOperatorExit(op *operator, reason string, ctx *simCtx, t float64) {
	cs, ok := getCtxActState[act52CtxState](ctx, act52ID)
	if !ok || !cs.Enabled || op == nil {
		return
	}
	if _, had := cs.OpBeams[op]; had {
		delete(cs.OpBeams, op)
		cs.FieldDirty = true
	}
	delete(cs.LassoStunned, op)

	// 首领【绝罚】：干员离场时若首领在 3.0/3.5 格内且不在塑能力场且非重生态
	if ctx.enemies == nil || op.isSummon {
		return
	}
	oc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
	for _, b := range *ctx.enemies {
		if b == nil || !b.alive() || b.leaked || b.offMap {
			continue
		}
		bst, has := getEnemyActState[act52EnemyState](b, act52ID)
		if !has || !bst.IsBoss || bst.Reborning {
			continue
		}
		bc := [2]int{int(math.RoundToEven(b.position[0])), int(math.RoundToEven(b.position[1]))}
		if cs.FieldCells[bc] {
			continue
		}
		rad := 3.0
		splashScale := 0.6
		if bst.BossPhase >= 2 {
			rad = 3.5
			splashScale = 0.8
		} else if bst.BossLevel > 0 {
			splashScale = 0.7
		}
		dx, dy := b.position[0]-op.cell[0], b.position[1]-op.cell[1]
		if dx*dx+dy*dy > rad*rad+1e-9 {
			continue
		}
		// 1. 周围不在力场的未满层容器 +1 基质
		for _, other := range *ctx.enemies {
			if other == nil || !other.alive() || other.leaked || other.offMap {
				continue
			}
			ost, ohas := getEnemyActState[act52EnemyState](other, act52ID)
			if !ohas || !ost.IsContainer || ost.Reborning || ost.ParalyzeStunRem > 0 {
				continue
			}
			ec := [2]int{int(math.RoundToEven(other.position[0])), int(math.RoundToEven(other.position[1]))}
			if cs.FieldCells[ec] {
				continue
			}
			if !ost.IsLarge && ost.Stacks >= ost.MaxStacks {
				continue
			}
			ost.Stacks++
		}
		// 2. x-5 法术溅射 + 5 格 10s 燃烧区
		magicDPS, burnEPS := 200.0, 50.0
		if bst.BossLevel > 0 {
			magicDPS, burnEPS = 300.0, 60.0
		}
		cross := [][2]int{oc, {oc[0] + 1, oc[1]}, {oc[0] - 1, oc[1]}, {oc[0], oc[1] + 1}, {oc[0], oc[1] - 1}}
		for _, zc := range cross {
			cs.BurnZones = append(cs.BurnZones, &act52BurnZone{
				Cell: zc, Rem: 10.0, MagicDPS: magicDPS, BurnEPS: burnEPS,
			})
			if ctx.ops != nil {
				for _, u := range *ctx.ops {
					if u == nil || !u.alive() || u == op {
						continue
					}
					uc := [2]int{int(math.RoundToEven(u.cell[0])), int(math.RoundToEven(u.cell[1]))}
					if uc == zc {
						dmg := resolveDamage(b.atk()*splashScale, "MAGIC", 1.0, u.defense(), u.res(), u.dodgeVs("MAGIC"))
						u.takeWithMeta(dmg, "MAGIC", nil, 0)
					}
				}
			}
		}
	}
}

func (act52BattleHook) InteractiveDeviceCells(spec *Spec) [][2]int {
	var cfg act52MechConfig
	if spec == nil || json.Unmarshal(spec.MechConfig[act52ID], &cfg) != nil || !cfg.Enabled {
		return nil
	}
	return cfg.Synthesizers
}

func (act52BattleHook) OnDeviceSkillUse(ctx *simCtx, cell [2]int, t float64) bool {
	cs, ok := getCtxActState[act52CtxState](ctx, act52ID)
	if !ok || !cs.Enabled {
		return false
	}
	for _, s := range cs.Synths {
		if s.Cell != cell {
			continue
		}
		if s.SP >= 5.0 && ctx.cost != nil && *ctx.cost >= 12.0 {
			s.SP = 0
			*ctx.cost -= 12.0
			// sktok_spksum_1: cnt=3, enemy_key=enemy_10212_klhz.
			for i := 0; i < 3; i++ {
				sp := SpawnSpec{EnemyID: "enemy_10212_klhz", Name: "塑能基质", HP: 3000, ATK: 300, DEF: 300, RES: 50, Interval: 1.8, DamageType: "PHYSICAL"}
				if cs.Matrix != nil {
					sp = *cs.Matrix
				}
				sp.Time = t
				pos := [2]float64{float64(cell[0]), float64(cell[1])}
				if len(s.Route) > 1 {
					if cs.SynthRNG == nil {
						seed := defaultProbRNGSeed
						for _, op := range ctx.spec.Operators {
							if op.RNGSeed != 0 {
								seed = op.RNGSeed
								break
							}
						}
						cs.SynthRNG = newProbRNG(seed)
					}
					points := make([][2]float64, len(s.Route))
					for j, c := range s.Route {
						points[j] = [2]float64{float64(c[0]), float64(c[1])}
					}
					for k := range points[0] {
						points[0][k] += 0.6 * (cs.SynthRNG.float() - 0.5)
					}
					pos = points[0]
					sp.Legs = []LegSpec{{Kind: "walk", Points: points, Length: legLength(points)}}
				} else {
					// Coordinate-only fixtures do not carry a map or a protection point.
					sp.MoveSpeed = 0
					sp.NotCountInTotal = true
					sp.LifeCost = 0
					sp.Legs = []LegSpec{{Kind: "static", Points: [][2]float64{pos}}}
				}
				e := newEnemy(sp, ctx.nextEnemyIndex, pos, ctx)
				ctx.nextEnemyIndex++
				*ctx.enemies = append(*ctx.enemies, e)
			}
			if ctx.verdict != nil {
				ctx.verdict.Events = append(ctx.verdict.Events, Event{
					T: t, Kind: "act52_spksum_activate", Who: "基质合成台",
				})
			}
			return true
		}
		return true
	}
	return false
}

func (act52BattleHook) EnemyBlockCost(e *enemy) int {
	st, ok := getEnemyActState[act52EnemyState](e, act52ID)
	if !ok {
		return 0
	}
	if st.BaseKind == "enemy_10215_klhjd" && !st.Inactive && !st.Reborning {
		return 2
	}
	return 0
}

func (act52BattleHook) EnemyStatDeltas(e *enemy) (atkD, defD, resD, weightD float64) {
	st, ok := getEnemyActState[act52EnemyState](e, act52ID)
	if !ok {
		return 0, 0, 0, 0
	}
	if st.AtkPerStack > 0 && st.Stacks > 0 {
		atkD += float64(st.Stacks) * st.AtkPerStack
	}
	if st.IsBoss && st.BossPhase >= 2 {
		if st.BossLevel == 0 {
			defD -= 700
		} else {
			defD -= 600
		}
		resD += 40
	}
	return atkD, defD, resD, 0
}

func (act52BattleHook) EnemyAspdDelta(e *enemy) float64 {
	if e == nil || e.sim == nil {
		return 0
	}
	cs, ok := getCtxActState[act52CtxState](e.sim, act52ID)
	if !ok || !cs.Enabled {
		return 0
	}
	st, has := getEnemyActState[act52EnemyState](e, act52ID)
	if !has || st.BaseKind != "enemy_10219_klhjdd" {
		return 0
	}
	ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
	if cs.FieldCells[ec] {
		return -60.0
	}
	return 0
}

var _ ActivityEnemyTypedDamageHook = act52BattleHook{}

func (act52BattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if amount <= 0 {
		return amount
	}
	st, ok := getEnemyActState[act52EnemyState](e, act52ID)
	if !ok {
		return amount
	}
	if st.Reborning {
		return 0
	}
	if isTypedPhysOrArtsDamage(dmgType) && st.DRPerStack > 0 && st.Stacks > 0 {
		dr := math.Min(0.95, st.DRPerStack*float64(st.Stacks))
		amount *= (1.0 - dr)
	}
	return amount
}

func (act52BattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
}

func (act52BattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if amount <= 0 {
		return amount
	}
	st, ok := getEnemyActState[act52EnemyState](e, act52ID)
	if !ok {
		return amount
	}
	if st.BaseKind == "enemy_10220_kljbp" && st.ParalyzeStunRem <= 0 {
		st.HitCount++
		if st.HitCount >= 5 {
			st.HitCount = 0
			act52AddStack(e, st)
		}
	}
	// 小型容器首次致命伤：进入 1s 重生 → 失活模式
	if st.IsContainer && !st.IsLarge && !st.Inactive && amount >= e.hp {
		st.Reborning = true
		st.RebornRem = 1.0
		st.Stacks = 0
		e.hp = 1
		e.invincible = true
		releaseEnemyBlock(e)
		return 0
	}
	// 首领 P1 致命伤：进入 10s 重生 → P2
	if st.IsBoss && st.BossPhase == 1 && amount >= e.hp {
		st.Reborning = true
		st.RebornRem = 10.0
		st.BossPhase = 2
		st.Stacks = 4
		st.MaxStacks = 7
		st.BossSP = 0
		e.hp = 1
		e.invincible = true
		releaseEnemyBlock(e)
		return 0
	}
	return amount
}

func act52AddStack(e *enemy, st *act52EnemyState) {
	if !st.IsContainer || st.Reborning || st.ParalyzeStunRem > 0 {
		return
	}
	if st.IsLarge {
		if st.Stacks >= st.MaxStacks {
			// 超限瘫痪：清空基质 + 15s 晕眩（穿透首领晕眩免疫）
			st.Stacks = 0
			st.ParalyzeStunRem = 15.0
			e.applyDowned(15.0)
			return
		}
		st.Stacks++
		return
	}
	if st.Inactive {
		st.Inactive = false
		st.Reborning = true
		st.RebornRem = 1.0
		st.Stacks = 1
		e.invincible = true
		return
	}
	if st.Stacks < st.MaxStacks {
		st.Stacks++
	}
}

func (act52BattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	st, ok := getEnemyActState[act52EnemyState](e, act52ID)
	if !ok {
		return false
	}
	if st.Inactive || st.Reborning || st.ParalyzeStunRem > 0 {
		return true
	}
	if st.IsBoss {
		st.BossSP++
		if st.BossPhase >= 2 && op != nil {
			// P2 普攻：法术伤害 + 20% ATK 灼燃损伤
			dmg := resolveDamage(e.atk(), "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
			op.takeWithMeta(dmg, "MAGIC", nil, 0)
			op.applyElementDamage(elemFire, e.atk()*0.20, t)
			return true
		}
	}
	return false
}

func (act52BattleHook) OnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	if e == nil || e.sim == nil || op == nil {
		return
	}
	cs, ok := getCtxActState[act52CtxState](e.sim, act52ID)
	if !ok || !cs.Enabled {
		return
	}
	st, has := getEnemyActState[act52EnemyState](e, act52ID)
	if !has {
		return
	}
	if st.BaseKind == "enemy_10214_klgn" {
		tc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
		if !cs.FieldCells[tc] {
			for _, u := range ops {
				if u == nil || !u.alive() || u == op {
					continue
				}
				uc := [2]int{int(math.RoundToEven(u.cell[0])), int(math.RoundToEven(u.cell[1]))}
				md := int(math.Abs(float64(uc[0]-tc[0])) + math.Abs(float64(uc[1]-tc[1])))
				if md == 1 {
					dmg := resolveDamage(e.atk(), "PHYSICAL", 1.0, u.defense(), u.res(), u.dodgeVs("PHYSICAL"))
					u.takeWithMeta(dmg, "PHYSICAL", nil, 0)
				}
			}
		}
	}
}

func (act52BattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	cs, ok := getCtxActState[act52CtxState](ctx, act52ID)
	if !ok || !cs.Enabled || e == nil {
		return
	}
	st, has := getEnemyActState[act52EnemyState](e, act52ID)
	if !has {
		return
	}
	if st.BaseKind == "enemy_10212_klhz" && ctx.ops != nil {
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if cs.FieldCells[ec] {
			for _, u := range *ctx.ops {
				if u == nil || !u.alive() || u.spec.Skill == nil {
					continue
				}
				uc := [2]int{int(math.RoundToEven(u.cell[0])), int(math.RoundToEven(u.cell[1]))}
				if cs.FieldCells[uc] {
					u.sp = math.Min(u.spec.Skill.SPCost*float64(max(1, u.spec.Skill.MaxCharge)), u.sp+2.0)
				}
			}
		} else if e.lastHitBy != nil && e.lastHitBy.alive() && e.lastHitBy.spec.Skill != nil {
			u := e.lastHitBy
			u.sp = math.Min(u.spec.Skill.SPCost*float64(max(1, u.spec.Skill.MaxCharge)), u.sp+2.0)
		}
	}
}

func (act52BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	cs, ok := getCtxActState[act52CtxState](ctx, act52ID)
	if !ok || !cs.Enabled || ctx.enemies == nil {
		return
	}
	// 1. 合成台 SP 充能 + 燃烧区结算
	for _, s := range cs.Synths {
		if s.SP < 5.0 {
			s.SP = math.Min(5.0, s.SP+dt)
		}
	}
	kept := cs.BurnZones[:0]
	for _, bz := range cs.BurnZones {
		bz.Rem -= dt
		if bz.Rem <= 0 {
			continue
		}
		bz.TickAccum += dt
		for bz.TickAccum >= 1.0 {
			bz.TickAccum -= 1.0
			if ctx.ops != nil {
				for _, u := range *ctx.ops {
					if u == nil || !u.alive() {
						continue
					}
					uc := [2]int{int(math.RoundToEven(u.cell[0])), int(math.RoundToEven(u.cell[1]))}
					if uc == bz.Cell {
						dmg := resolveDamage(bz.MagicDPS, "MAGIC", 1.0, u.defense(), u.res(), u.dodgeVs("MAGIC"))
						if u.takeWithMeta(dmg, "MAGIC", nil, 0) > 0 {
							u.applyElementDamage(elemFire, bz.BurnEPS, t)
						}
					}
				}
			}
		}
		kept = append(kept, bz)
	}
	cs.BurnZones = kept

	// 2. 重算能量束与塑能力场（仪仗盾移动或干员变化时）
	cs.recomputeField(ctx)

	// 3. 逐敌推进基质吸收/流失/重生/瘫痪与首领光环
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		st, has := getEnemyActState[act52EnemyState](e, act52ID)
		if !has {
			continue
		}
		if st.ParalyzeStunRem > 0 {
			st.ParalyzeStunRem = math.Max(0, st.ParalyzeStunRem-dt)
		}
		if st.Reborning {
			st.RebornRem -= dt
			if st.RebornRem <= 0 {
				st.Reborning = false
				e.invincible = false
				if st.IsBoss {
					e.hp = e.spec.HP + 25000
					if st.BossLevel > 0 {
						e.hp = e.spec.HP + 35000
					}
					e.invincibleUntil = math.Max(e.invincibleUntil, t+10.0)
				} else if st.Stacks == 0 {
					st.Inactive = true
					e.hp = e.spec.HP * 0.6
					e.spec.Unblockable = true
				} else {
					st.Inactive = false
					e.hp = e.spec.HP
					e.spec.Unblockable = (st.BaseKind == "enemy_10213_klbm")
				}
			}
			continue
		}

		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		inField := cs.FieldCells[ec]

		// 塑能基质 klhz：每 0.25s 检测位于力场内或被力场内干员阻挡即死亡回 SP
		if st.BaseKind == "enemy_10212_klhz" {
			st.ScanAccum += dt
			if st.ScanAccum >= 0.25 {
				st.ScanAccum = 0
				blockedInField := false
				if e.blockedBy != nil && e.blockedBy.alive() {
					bc := [2]int{int(math.RoundToEven(e.blockedBy.cell[0])), int(math.RoundToEven(e.blockedBy.cell[1]))}
					blockedInField = cs.FieldCells[bc]
				}
				if inField || blockedInField {
					ctx.DamageEnemyTrue(e, e.hp+1, t)
				}
			}
			continue
		}

		if st.IsContainer {
			// 力场内流失基质
			if inField && st.FieldDrains && !st.Inactive && st.Stacks > 0 {
				st.FieldDrainAccum += dt
				if st.IsLarge {
					if st.FieldDrainAccum >= 3.0 {
						st.FieldDrainAccum = 0
						st.Stacks--
					}
				} else if st.FieldDrainAccum >= 1.0 {
					st.FieldDrainAccum = 0
					st.Stacks = 0
					st.Reborning = true
					st.RebornRem = 1.0
					e.invincible = true
					releaseEnemyBlock(e)
					continue
				}
			} else {
				st.FieldDrainAccum = 0
			}

			// 场外吸收半径 0.7 内 klhz
			scanInt := 0.25
			if st.IsBoss {
				scanInt = 0.10
			}
			st.ScanAccum += dt
			if !inField && st.ParalyzeStunRem <= 0 && st.ScanAccum >= scanInt {
				st.ScanAccum = 0
				for _, hz := range *ctx.enemies {
					if hz == nil || !hz.alive() || hz.leaked || hz.offMap {
						continue
					}
					hst, hok := getEnemyActState[act52EnemyState](hz, act52ID)
					if !hok || hst.BaseKind != "enemy_10212_klhz" {
						continue
					}
					dx, dy := hz.position[0]-e.position[0], hz.position[1]-e.position[1]
					if dx*dx+dy*dy <= 0.7*0.7+1e-9 {
						if !st.IsLarge && !st.Inactive && st.Stacks >= st.MaxStacks {
							continue
						}
						hz.hp = 0
						act52AddStack(e, st)
					}
				}
			}
		}

		// 首领 P2 内圈 1.25r 灼燃光环
		if st.IsBoss && st.BossPhase >= 2 && ctx.ops != nil {
			st.AuraTickAcc += dt
			if st.AuraTickAcc >= 1.0 {
				st.AuraTickAcc = 0
				magicDPS, burnEPS := 200.0, 50.0
				if st.BossLevel > 0 {
					magicDPS, burnEPS = 300.0, 60.0
				}
				for _, u := range *ctx.ops {
					if u == nil || !u.alive() {
						continue
					}
					dx, dy := u.cell[0]-e.position[0], u.cell[1]-e.position[1]
					if dx*dx+dy*dy <= 1.25*1.25+1e-9 {
						dmg := resolveDamage(magicDPS, "MAGIC", 1.0, u.defense(), u.res(), u.dodgeVs("MAGIC"))
						if u.takeWithMeta(dmg, "MAGIC", nil, 0) > 0 {
							u.applyElementDamage(elemFire, burnEPS, t)
						}
					}
				}
			}
		}
	}
}
