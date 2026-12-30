package main

import (
	"encoding/json"
	"math"
	"strings"
)

// enemy_act1mainss.go 实现主线第十四章「慈悲灯塔」(act1mainss) 完整活动机制：
// - 源石污染 (`tile_toxic*` + `trap_162_lrctrl`): 污染格干员自然回技速度 -80% + 每秒 50 真实伤害
// - 魔王/阿米娅对决 (`enemy_1553_lrdead_2` P1 / `enemy_1553_lrdead` P2 + `env_v050_mainline14_lrdeadP2Ctrl`):
//   P1 无敌直至击破 4 个 `trap_159_lrcore`（500s/400s 超时 -99 生命）；
//   P2 激光对波（enemy_energy vs ally_energy，红区 min(bound, base+step*E) 法伤/s，金区 min(bound, base+step*A) 真伤/s 对 lrdead ×100/×60，200s/350s Suicide -99 生命）
// - 特蕾西娅 (`enemy_1554_lrtsia`): 永恒尘埃 90°/s 环绕（P1 r=1.0 / P2 r=1.0+2.0，触碰 100% ATK 法伤，攻击射线穿过护盾弧段 90% DR）；
//   P1 干员阵亡或每失 55%(Lv1 35%)HP 产茧(`enemy_1432_lrccon`)，0HP→10s重生→P2；
//   P2 最大生命+200%(Lv1 +250%) / DEF+1000(Lv1 +2000) / RES-40 / 产茧(cd=45/init=10 及每失30%HP)，0HP→5s重生→P3(13s无敌→胜利)
// - `enemy_1555_lrking`: 无敌、不可阻挡、非核心目标(life=0)

const act1MainID = "act1mainss"

func init() {
	registerActivityMechSpecBuilder(act1MainID, buildAct1MainMechSpec)
	registerActivityBattleHook(act1MainBattleHook{})
}

type act1MainMechConfig struct {
	CocoonTiles     [][2]int  `json:"cocoon_tiles,omitempty"`
	CoreHP          []float64 `json:"core_hp,omitempty"`
	Enabled         bool      `json:"enabled"`
	StageCode       string    `json:"stage_code,omitempty"`
	IsHard          bool      `json:"is_hard,omitempty"`
	TsiaLevel       int       `json:"tsia_level,omitempty"` // 0=标准, 1=磨难/Lv1
	PollutedCells   [][2]int  `json:"polluted_cells,omitempty"`
	CoreCells       [][2]int  `json:"core_cells,omitempty"`
	InitialCoresBrk int       `json:"initial_cores_broken,omitempty"`
	P1Timeout       float64   `json:"p1_timeout,omitempty"` // 默认 500s (hard 400s)
	P2SuicideTime   float64   `json:"p2_suicide,omitempty"` // 默认 200s (hard 350s)
	InitialAllyEng  float64   `json:"initial_ally_energy,omitempty"`
	InitialEnemyEng float64   `json:"initial_enemy_energy,omitempty"`
	LaserBase       float64   `json:"laser_base,omitempty"`
	LaserStep       float64   `json:"laser_step,omitempty"`
	LaserBound      float64   `json:"laser_bound,omitempty"`
}

func buildAct1MainMechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	lid := strings.ToLower(st.LevelID)
	code := strings.ToLower(st.Code)
	matched := strings.Contains(lid, "14-") || strings.Contains(lid, "main_14") ||
		strings.Contains(lid, "hard_14") || strings.Contains(lid, "easy_14") || strings.Contains(lid, "tough_14") ||
		strings.HasPrefix(code, "14-") || strings.HasPrefix(code, "h14-")
	if !matched && !stageHasBoss(st, "enemy_1554_lrtsia", "enemy_1553_lrdead_2") {
		return nil
	}
	isHard := strings.Contains(lid, "hard_14") || strings.Contains(lid, "tough_14") || difficulty == "FOUR_STAR"
	if lid == "" && code == "" {
		for _, sp := range st.Spawns {
			if (sp.EnemyID == "enemy_1554_lrtsia" || sp.EnemyID == "enemy_1553_lrdead_2") && sp.Level > 0 {
				isHard = true
			}
		}
	}
	p1Timeout := 500.0
	p2Suicide := 200.0
	tsiaLv := 0
	if isHard {
		p1Timeout = 400.0
		p2Suicide = 350.0
		tsiaLv = 1
	}
	cfg := act1MainMechConfig{
		Enabled:       true,
		StageCode:     st.Code,
		IsHard:        isHard,
		TsiaLevel:     tsiaLv,
		P1Timeout:     p1Timeout,
		P2SuicideTime: p2Suicide,
		LaserBase:     100.0,
		LaserStep:     50.0,
		LaserBound:    600.0,
	}
	for y := 0; y < st.Map.Height && y < len(st.Map.Tiles); y++ {
		for x := 0; x < st.Map.Width && x < len(st.Map.Tiles[y]); x++ {
			tile := st.Map.Tiles[y][x]
			if tile.Key == "tile_floor" || tile.Key == "tile_road" || tile.Key == "tile_start" || tile.Key == "tile_end" || tile.Key == "tile_fence_bound" || (tile.Key == "tile_wall" && tile.Buildable != "NONE") {
				cfg.CocoonTiles = append(cfg.CocoonTiles, [2]int{x, y})
			}
			if strings.HasPrefix(st.Map.Tiles[y][x].Key, "tile_toxic") {
				cfg.PollutedCells = append(cfg.PollutedCells, [2]int{x, y})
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
			case "trap_162_lrctrl":
				cfg.PollutedCells = append(cfg.PollutedCells, cell)
			case "trap_159_lrcore":
				cfg.CoreCells = append(cfg.CoreCells, cell)
				hp := [...]float64{5000, 5000, 15000, 22500, 30000, 25000, 37500, 50000, 62500}
				if tk.Level >= 0 && tk.Level < len(hp) {
					cfg.CoreHP = append(cfg.CoreHP, hp[tk.Level])
				}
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
	out.Mechanisms = append(out.Mechanisms, act1MainID)
	out.MechConfig[act1MainID] = blob
	return nil
}

type act1MainCtxState struct {
	Enabled       bool
	IsHard        bool
	TsiaLevel     int
	PollutedCells map[[2]int]bool
	CoreCells     map[[2]int]bool
	CoreBrokenMap map[[2]int]bool
	CocoonTiles   map[[2]int]bool
	Cores         map[[2]int]*enemy
	P2Active      bool

	P1Timeout     float64
	P2SuicideTime float64

	// P2 激光对波状态
	EnemyEnergy    float64
	AllyEnergy     float64
	LaserBase      float64
	LaserStep      float64
	LaserBound     float64
	LaserTickAccum float64

	// 源石污染每秒真伤累计
	PolluteTickAccum float64
}

type act1MainEnemyState struct {
	Kind string // "lrdead_p1" | "lrdead_p2" | "lrtsia" | "lrking" | "lrccon"

	AliveTime        float64
	TimeoutLimit     float64
	TimeoutTriggered bool

	// lrdead P2 激光技能
	LaserCD         float64
	LaserRem        float64
	HalfHPTriggered bool

	// lrtsia 特蕾西娅
	Phase                                   int // 1, 2, 3
	BaseHP                                  float64
	TsiaLevel                               int
	Reborning                               bool
	RebornRem                               float64
	P3Rem                                   float64
	P3Done                                  bool
	DustAngle                               float64 // rad, 90 deg/s = pi/2 rad/s
	DustHitCD                               map[*operator]float64
	CocoonNextHP                            float64
	CocoonStepP2                            float64
	CocoonStep                              float64
	CocoonSpreadCD                          float64
	CocoonSpreadTm                          float64
	DoomCount, DoomValue                    int
	DoomTriggered                           bool
	P3SpreadCD, RebornDelay, SecondInterval float64
	CoresDown                               bool
}

type act1MainBattleHook struct{}

func (act1MainBattleHook) ActivityID() string { return act1MainID }

func (act1MainBattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	raw, ok := spec.MechConfig[act1MainID]
	if !ok {
		return
	}
	var cfg act1MainMechConfig
	if err := json.Unmarshal(raw, &cfg); err != nil || !cfg.Enabled {
		return
	}
	if cfg.P1Timeout <= 0 {
		if cfg.IsHard {
			cfg.P1Timeout = 400.0
		} else {
			cfg.P1Timeout = 500.0
		}
	}
	if cfg.P2SuicideTime <= 0 {
		if cfg.IsHard {
			cfg.P2SuicideTime = 350.0
		} else {
			cfg.P2SuicideTime = 200.0
		}
	}
	if cfg.LaserBase <= 0 {
		cfg.LaserBase = 100.0
	}
	if cfg.LaserStep <= 0 {
		cfg.LaserStep = 50.0
	}
	if cfg.LaserBound <= 0 {
		cfg.LaserBound = 600.0
	}
	pol := map[[2]int]bool{}
	for _, c := range cfg.PollutedCells {
		pol[c] = true
	}
	tiles := map[[2]int]bool{}
	for _, cell := range cfg.CocoonTiles {
		tiles[cell] = true
	}
	cores := map[[2]int]bool{}
	for _, c := range cfg.CoreCells {
		cores[c] = true
	}
	setCtxActState(ctx, act1MainID, &act1MainCtxState{
		Enabled:       true,
		IsHard:        cfg.IsHard,
		TsiaLevel:     cfg.TsiaLevel,
		PollutedCells: pol,
		CoreCells:     cores,
		CoreBrokenMap: map[[2]int]bool{},
		Cores:         map[[2]int]*enemy{}, CocoonTiles: tiles,
		P1Timeout:     cfg.P1Timeout,
		P2SuicideTime: cfg.P2SuicideTime,
		EnemyEnergy:   cfg.InitialEnemyEng,
		AllyEnergy:    cfg.InitialAllyEng,
		LaserBase:     cfg.LaserBase,
		LaserStep:     cfg.LaserStep,
		LaserBound:    cfg.LaserBound,
	})
}

func (act1MainBattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs, ok := getCtxActState[act1MainCtxState](e.sim, act1MainID)
	if !ok || !cs.Enabled {
		return
	}
	id := e.spec.EnemyID
	switch {
	case strings.HasPrefix(id, "enemy_1553_lrdead_2"):
		setBossImmunity(e, true)
		e.spec.SkillAtkNoNormal = true
		nums, _ := parseAct56TalentBBFromRaw(e.spec.RawSources)
		if e.sim.enemies != nil && e.sim.spec != nil {
			var cfg act1MainMechConfig
			if json.Unmarshal(e.sim.spec.MechConfig[act1MainID], &cfg) == nil {
				for i, cell := range cfg.CoreCells {
					if i < cfg.InitialCoresBrk {
						cs.CoreBrokenMap[cell] = true
						continue
					}
					hp := 5000.0
					if i < len(cfg.CoreHP) {
						hp = cfg.CoreHP[i]
					}
					cs.Cores[cell] = e.sim.spawnBossUnit(SpawnSpec{EnemyID: "trap_159_lrcore", Name: "核心增幅器", HP: hp, DEF: 200, RES: 20, Unblockable: true, NotCountInTotal: true, SkillAtkNoNormal: true}, [2]float64{float64(cell[0]), float64(cell[1])})
				}
			}
		}
		setEnemyActState(e, act1MainID, &act1MainEnemyState{
			Kind:           "lrdead_p1",
			RebornDelay:    bossNum(nums, "CtrlGuns.reborn_interval", 5),
			SecondInterval: bossNum(nums, "CtrlGuns.second_interval", 90),
			TimeoutLimit:   cs.P1Timeout,
		})
	case strings.HasPrefix(id, "enemy_1553_lrdead"):
		cs.P2Active = true
		setEnemyActState(e, act1MainID, &act1MainEnemyState{
			Kind:         "lrdead_p2",
			TimeoutLimit: cs.P2SuicideTime,
			LaserCD:      20.0,
			LaserRem:     10.0,
		})
	case id == "enemy_1554_lrtsia":
		nums, _ := parseAct56TalentBBFromRaw(e.spec.RawSources)
		skills := parseAct56SkillsFromRaw(e.spec.RawSources)
		step := 0.55
		if cs.TsiaLevel > 0 {
			step = 0.35
		}
		setEnemyActState(e, act1MainID, &act1MainEnemyState{
			Kind:           "lrtsia",
			DoomCount:      int(bossNum(nums, "Doom.lrccon_count", 59)),
			DoomValue:      int(bossNum(nums, "Doom.value", -100)),
			P3SpreadCD:     8,
			Phase:          1,
			BaseHP:         e.spec.HP,
			TsiaLevel:      cs.TsiaLevel,
			DustHitCD:      map[*operator]float64{},
			CocoonStepP2:   -bossNum(nums, "HpCounterP2.hp_ratio", -0.3),
			CocoonStep:     -bossNum(nums, "HpCounter.hp_ratio", -step),
			CocoonNextHP:   1.0 + bossNum(nums, "HpCounter.hp_ratio", -step),
			CocoonSpreadCD: 45.0,
			CocoonSpreadTm: 10.0,
		})
		st, _ := getEnemyActState[act1MainEnemyState](e, act1MainID)
		if sk, ok := skills["DuplicateLrcconP3"]; ok {
			st.P3SpreadCD = sk.Cooldown
		}
		if sk, ok := skills["DuplicateLrcconP2"]; ok {
			st.CocoonSpreadCD = sk.Cooldown
			st.CocoonSpreadTm = sk.InitCooldown
		}
	case strings.HasPrefix(id, "enemy_1555_lrking"):
		e.invincible = true
		e.spec.Unblockable = true
		e.spec.LifeCost = 0
		setEnemyActState(e, act1MainID, &act1MainEnemyState{
			Kind: "lrking",
		})
	case id == "enemy_1432_lrccon":
		e.spec.NotCountInTotal = true
		e.spec.LifeCost = 0
		e.spec.Unblockable = true
		e.spec.SkillAtkNoNormal = true
		syncCocoon(e)
		setEnemyActState(e, act1MainID, &act1MainEnemyState{
			Kind: "lrccon",
		})
	}
}

func (act1MainBattleHook) InteractiveDeviceCells(spec *Spec) [][2]int {
	var cfg act1MainMechConfig
	if spec == nil || json.Unmarshal(spec.MechConfig[act1MainID], &cfg) != nil || !cfg.Enabled {
		return nil
	}
	return cfg.CoreCells
}

func (act1MainBattleHook) OnDeviceSkillUse(ctx *simCtx, cell [2]int, t float64) bool {
	cs, ok := getCtxActState[act1MainCtxState](ctx, act1MainID)
	if !ok || !cs.Enabled {
		return false
	}
	if cs.P2Active && cs.CoreCells[cell] {
		// P2 手动激活 lrcore 增加友方激光能量
		cs.AllyEnergy += 3.0
		return true
	}
	return false
}

func (act1MainBattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	st, ok := getEnemyActState[act1MainEnemyState](e, act1MainID)
	if !ok || st.Kind != "lrtsia" {
		return 0, 0, 0, 0
	}
	if st.Phase == 2 {
		if st.TsiaLevel > 0 {
			defDelta += 2000.0
		} else {
			defDelta += 1000.0
		}
		resDelta -= 40.0
	}
	return 0, defDelta, resDelta, 0
}

func (act1MainBattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	st, ok := getEnemyActState[act1MainEnemyState](e, act1MainID)
	if !ok {
		return 1.0
	}
	if st.Kind == "lrccon" || st.Kind == "lrdead_p1" {
		return 0
	}
	if st.Kind == "lrtsia" && (st.Reborning || st.Phase == 3) {
		return 0.0
	}
	return 1.0
}

func act1MainAngleDiff(a, b float64) float64 {
	d := math.Mod(a-b+math.Pi, 2*math.Pi)
	if d < 0 {
		d += 2 * math.Pi
	}
	return math.Abs(d - math.Pi)
}

// act1MainRayCrossesDust 判断从干员到特蕾西娅的攻击射线是否穿过旋转护盾弧段。
// 永恒尘埃每环包含对向两段 90° 护盾弧（中心角 DustAngle 与 DustAngle+π，半角 π/4）。
func act1MainRayCrossesDust(e *enemy, st *act1MainEnemyState, src *operator) bool {
	if e == nil || st == nil || src == nil {
		return false
	}
	dx := src.cell[0] - e.position[0]
	dy := src.cell[1] - e.position[1]
	dist := math.Hypot(dx, dy)
	if dist < 0.8 {
		return false
	}
	rayAngle := math.Atan2(dy, dx)
	// 检查 r=1.0 环（以及 P2 的 r=2.0 环，偏移 90°）
	halfArc := math.Pi / 4.0
	if act1MainAngleDiff(rayAngle, st.DustAngle) <= halfArc ||
		act1MainAngleDiff(rayAngle, st.DustAngle+math.Pi) <= halfArc {
		return true
	}
	if st.Phase >= 2 && dist >= 1.8 {
		ang2 := st.DustAngle + math.Pi/2.0
		if act1MainAngleDiff(rayAngle, ang2) <= halfArc ||
			act1MainAngleDiff(rayAngle, ang2+math.Pi) <= halfArc {
			return true
		}
	}
	return false
}

func (act1MainBattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if e == nil || amount <= 0 {
		return amount
	}
	st, ok := getEnemyActState[act1MainEnemyState](e, act1MainID)
	if !ok {
		return amount
	}
	switch st.Kind {
	case "lrking":
		return 0
	case "lrdead_p1":
		if !st.TimeoutTriggered {
			return 0
		}
	case "lrccon":
		if e.invincible {
			return 0
		}
	case "lrtsia":
		if st.Reborning || (st.Phase == 3 && !st.P3Done) {
			return 0
		}
		// 攻击射线穿过永恒尘埃护盾弧段 → 90% 减伤 (damage_scale = 0.1)
		if src != nil && act1MainRayCrossesDust(e, st, src) {
			amount *= 0.10
		}
	}
	return amount
}

func (act1MainBattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if e == nil || amount <= 0 || amount < e.hp {
		return amount
	}
	st, ok := getEnemyActState[act1MainEnemyState](e, act1MainID)
	if !ok || st.Kind != "lrtsia" {
		return amount
	}
	// P1 -> P2 (10s reborn) / P2 -> P3 (5s reborn -> 13s invincible -> victory)
	if st.Phase == 1 {
		st.Phase = 2
		st.Reborning = true
		st.RebornRem = 10.0
		e.hp = 1
		setBossImmunity(e, true)
		releaseEnemyBlock(e)
		return 0
	}
	if st.Phase == 2 {
		st.Phase = 3
		st.Reborning = true
		st.RebornRem = 5.0
		e.hp = 1
		setBossImmunity(e, true)
		releaseEnemyBlock(e)
		return 0
	}
	return amount
}

func (op *operator) imprisoned() bool { return op.cocoon != nil && liveCocoon(op.cocoon) }
func liveCocoon(e *enemy) bool {
	return e != nil && e.spec.EnemyID == "enemy_1432_lrccon" && e.alive() && !e.offMap && !e.leaked
}
func bossCell(p [2]float64) [2]int {
	return [2]int{int(math.RoundToEven(p[0])), int(math.RoundToEven(p[1]))}
}
func syncCocoon(e *enemy) {
	setBossImmunity(e, true)
	if e.sim == nil || e.sim.ops == nil {
		return
	}
	for _, op := range *e.sim.ops {
		if op == nil {
			continue
		}
		if op.alive() && bossCell(op.cell) == bossCell(e.position) {
			if op.cocoon != e {
				op.cocoon = e
				op.clearBlockingTargets()
			}
			setBossImmunity(e, false)
		} else if op.cocoon == e {
			op.cocoon = nil
		}
	}
}
func (act1MainBattleHook) OnOperatorDeploy(op *operator, ctx *simCtx, t float64) {
	if ctx.enemies != nil {
		for _, e := range *ctx.enemies {
			if liveCocoon(e) && bossCell(e.position) == bossCell(op.cell) {
				op.cocoon = e
				setBossImmunity(e, false)
			}
		}
	}
}
func spreadCocoons(ctx *simCtx, cs *act1MainCtxState) {
	// Range captures the old length. New neighbors cannot spread on this cast.
	for _, e := range *ctx.enemies {
		if !liveCocoon(e) {
			continue
		}
		for _, d := range [][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			p := [2]float64{e.position[0] + d[0], e.position[1] + d[1]}
			if cs.CocoonTiles[bossCell(p)] {
				act1MainSpawnCocoon(ctx, p)
			}
		}
	}
}

func act1MainSpawnCocoon(ctx *simCtx, pos [2]float64) {
	if ctx == nil || ctx.enemies == nil {
		return
	}
	cell := bossCell(pos)
	for _, other := range *ctx.enemies {
		if liveCocoon(other) && bossCell(other.position) == cell {
			return
		}
	}
	pos = [2]float64{float64(cell[0]), float64(cell[1])}
	idx := ctx.nextEnemyIndex
	ctx.nextEnemyIndex++
	sp := SpawnSpec{
		Name: "茧缚", NotCountInTotal: true, Unblockable: true, SkillAtkNoNormal: true,
		EnemyID:    "enemy_1432_lrccon",
		HP:         3500,
		ATK:        0,
		DEF:        100,
		RES:        50,
		MoveSpeed:  0,
		Interval:   3.0,
		DamageType: "PHYSICAL",
		Weight:     1,
		LifeCost:   0,
		Legs:       []LegSpec{{Kind: "static", Points: [][2]float64{pos}, Length: 0}},
	}
	ne := newEnemy(sp, idx, pos, ctx)
	syncCocoon(ne)
	*ctx.enemies = append(*ctx.enemies, ne)
}

func (act1MainBattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	if e == nil || dealt <= 0 {
		return
	}
	st, ok := getEnemyActState[act1MainEnemyState](e, act1MainID)
	if !ok {
		return
	}
	switch st.Kind {
	case "lrdead_p2":
		if !st.HalfHPTriggered && e.spec.HP > 0 && e.hp <= e.spec.HP*0.50 {
			st.HalfHPTriggered = true
			if cs, okCs := getCtxActState[act1MainCtxState](e.sim, act1MainID); okCs {
				cs.EnemyEnergy += 4.0 // LaserHalfHp 脉冲
			}
		}
	case "lrtsia":
		if !st.Reborning && (st.Phase == 1 || st.Phase == 2) && e.spec.HP > 0 && st.CocoonStep > 0 {
			for st.CocoonNextHP > 0.05 && e.hp/e.spec.HP <= st.CocoonNextHP {
				st.CocoonNextHP -= st.CocoonStep
				if st.Phase == 1 && e.sim.ops != nil {
					for _, op := range *e.sim.ops {
						if op != nil && op.alive() && math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= 1.5 {
							act1MainSpawnCocoon(e.sim, op.cell)
						}
					}
				} else if st.Phase == 2 {
					if cs, ok := getCtxActState[act1MainCtxState](e.sim, act1MainID); ok {
						spreadCocoons(e.sim, cs)
					}
				}
			}
		}
	}
}

func (act1MainBattleHook) OnOperatorExit(op *operator, reason string, ctx *simCtx, t float64) {
	if op != nil && op.imprisoned() {
		syncCocoon(op.cocoon)
	}
	if reason != "death" || op == nil || ctx == nil || ctx.enemies == nil {
		return
	}
	cs, ok := getCtxActState[act1MainCtxState](ctx, act1MainID)
	if !ok || !cs.Enabled {
		return
	}
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() {
			continue
		}
		if st, ok2 := getEnemyActState[act1MainEnemyState](e, act1MainID); ok2 && st.Kind == "lrtsia" && st.Phase == 1 && !st.Reborning {
			act1MainSpawnCocoon(ctx, op.cell)
			break
		}
	}
}

func (act1MainBattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil {
		return
	}
	st, ok := getEnemyActState[act1MainEnemyState](e, act1MainID)
	if !ok {
		return
	}
	if st.Kind == "lrccon" && !e.offMap && e.lastHitBy != nil {
		act1MainSpawnCocoon(ctx, e.lastHitBy.cell)
	}
	if (st.Kind == "lrdead_p1" || st.Kind == "lrdead_p2") && st.TimeoutTriggered && life != nil {
		*life -= 99
	}
}

func (act1MainBattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	cs, ok := getCtxActState[act1MainCtxState](ctx, act1MainID)
	if !ok || !cs.Enabled {
		return
	}

	// 1. 源石污染：干员自然回技速度 -80% + 每秒 50 真伤
	if ctx.ops != nil && len(cs.PollutedCells) > 0 {
		for _, op := range *ctx.ops {
			if op == nil || !op.alive() {
				continue
			}
			oc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
			if !cs.PollutedCells[oc] {
				continue
			}
			if op.spec.Skill != nil && op.spec.Skill.SPType == spAuto && !op.skillActive && op.sp > 0 {
				inc := op.spec.Skill.Increment
				if inc <= 0 {
					inc = 1.0
				}
				op.sp = math.Max(0, op.sp-0.80*inc*dt)
				op.spClock.Reset()
			}
		}
		cs.PolluteTickAccum += dt
		for cs.PolluteTickAccum >= 1.0 {
			cs.PolluteTickAccum -= 1.0
			for _, op := range *ctx.ops {
				if op == nil || !op.alive() {
					continue
				}
				oc := [2]int{int(math.RoundToEven(op.cell[0])), int(math.RoundToEven(op.cell[1]))}
				if cs.PollutedCells[oc] {
					op.takeWithMeta(50.0, "TRUE", nil, 0)
				}
			}
		}
	}

	if ctx.enemies == nil {
		return
	}

	// 2. P2 激光对波每秒结算
	var lrdeadP2 *enemy
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		if st, ok2 := getEnemyActState[act1MainEnemyState](e, act1MainID); ok2 && st.Kind == "lrdead_p2" {
			lrdeadP2 = e
			break
		}
	}
	if lrdeadP2 != nil && (cs.EnemyEnergy > 0 || cs.AllyEnergy > 0) {
		cs.LaserTickAccum += dt
		for cs.LaserTickAccum >= 1.0 {
			cs.LaserTickAccum -= 1.0
			if cs.EnemyEnergy > cs.AllyEnergy && ctx.ops != nil {
				// 红区：对干员每秒造成 min(bound, base + step*E_energy) 法术伤害
				rawArts := math.Min(cs.LaserBound, cs.LaserBase+cs.LaserStep*cs.EnemyEnergy)
				for _, op := range *ctx.ops {
					if op == nil || !op.alive() {
						continue
					}
					dmg := resolveDamage(rawArts, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
					op.takeWithMeta(dmg, "MAGIC", nil, 0)
				}
			} else if cs.AllyEnergy > 0 {
				// 金区：对敌方每秒造成 min(bound, base + step*A_energy) 真实伤害（对 lrdead P2 ×100 / 磨难 ×60）
				baseTrue := math.Min(cs.LaserBound, cs.LaserBase+cs.LaserStep*cs.AllyEnergy)
				bossMul := 100.0
				if cs.IsHard {
					bossMul = 60.0
				}
				for _, cand := range *ctx.enemies {
					if cand == nil || !cand.alive() || cand.leaked || cand.offMap {
						continue
					}
					dmg := baseTrue
					if cand == lrdeadP2 {
						dmg = baseTrue * bossMul
					}
					ctx.DamageEnemyTrue(cand, dmg, t)
				}
			}
		}
	}

	var doom *act1MainEnemyState
	// 3. 逐敌推进
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		st, has := getEnemyActState[act1MainEnemyState](e, act1MainID)
		if !has {
			continue
		}

		switch st.Kind {
		case "lrdead_p1":
			st.AliveTime += dt
			allDown := len(cs.CoreCells) > 0
			for cell := range cs.CoreCells {
				if core := cs.Cores[cell]; core != nil && !core.alive() {
					cs.CoreBrokenMap[cell] = true
				}
				if !cs.CoreBrokenMap[cell] {
					allDown = false
				}
			}
			if allDown {
				if !st.CoresDown {
					st.CoresDown = true
					st.RebornRem = st.RebornDelay
				}
				st.RebornRem -= dt
				if st.RebornRem <= 1e-9 {
					p2 := e.spec
					if templates := e.spec.BossBranches["enemy_1553_lrdead"]; len(templates) > 0 {
						p2 = templates[0]
					}
					if ctx.spec != nil {
						for _, sp := range ctx.spec.Spawns {
							if sp.EnemyID == "enemy_1553_lrdead" {
								p2 = sp
								break
							}
						}
					}
					p2.EnemyID = "enemy_1553_lrdead"
					ctx.spawnBossUnit(p2, e.position)
					ctx.releaseBossWave(t)
					e.hp = 0
					e.offMap = true
					e.costAwarded = true
					releaseEnemyBlock(e)
					continue
				}
			}
			setBossImmunity(e, true)
			if st.TimeoutLimit > 0 && st.AliveTime >= st.TimeoutLimit && !st.TimeoutTriggered {
				st.TimeoutTriggered = true
				setBossImmunity(e, false)
				ctx.DamageEnemyTrue(e, e.hp+1, t)
			}

		case "lrdead_p2":
			st.AliveTime += dt
			if st.TimeoutLimit > 0 && st.AliveTime >= st.TimeoutLimit && !st.TimeoutTriggered {
				st.TimeoutTriggered = true
				setBossImmunity(e, false)
				ctx.DamageEnemyTrue(e, e.hp+1, t)
				continue
			}
			st.LaserRem -= dt
			if st.LaserRem <= 0 {
				st.LaserRem = st.LaserCD
				cs.EnemyEnergy += 2.0
			}

		case "lrccon":
			syncCocoon(e)
		case "lrtsia":
			if !st.DoomTriggered {
				doom = st
			}
			if st.Reborning {
				st.RebornRem -= dt
				if st.RebornRem <= 1e-9 {
					st.Reborning = false
					if st.Phase == 2 {
						// P2: maxHP +200% (Lv1 +250%)
						mul := 3.0
						if st.TsiaLevel > 0 {
							mul = 3.5
						}
						e.spec.HP = st.BaseHP * mul
						e.hp = e.spec.HP
						setBossImmunity(e, false)
						st.CocoonStep = st.CocoonStepP2
						st.CocoonNextHP = 1 - st.CocoonStep

					} else if st.Phase == 3 {
						// P3: 13s 无敌 → 胜利退场
						setBossImmunity(e, true)
						st.P3Rem = 13.0
						spreadCocoons(ctx, cs)
						st.CocoonSpreadTm = st.P3SpreadCD
					}
				}
				continue
			}
			if st.Phase == 3 {
				setBossImmunity(e, true)
				st.CocoonSpreadTm -= dt
				if st.CocoonSpreadTm <= 1e-9 {
					spreadCocoons(ctx, cs)
					st.CocoonSpreadTm = st.P3SpreadCD
				}
				st.P3Rem -= dt
				if st.P3Rem <= 1e-9 {
					st.P3Done = true
					setBossImmunity(e, false)
					ctx.DamageEnemyTrue(e, e.hp+1, t)
					// 特蕾西娅退场时，场上所有残留茧/茧缚随之一同消散（避免静态非首要目标拖入 900s 超时）
					if ctx.enemies != nil {
						for _, other := range *ctx.enemies {
							if other == nil || other == e || !other.alive() {
								continue
							}
							if strings.HasPrefix(other.spec.EnemyID, "enemy_1432_lrccon") ||
								other.spec.Name == "茧缚" || other.spec.Name == "茧" {
								other.spec.LifeCost = 0
								other.hp = 0
								other.offMap = true
								releaseEnemyBlock(other)
							}
						}
					}
				}
				continue
			}

			// 永恒尘埃旋转 (90°/s = π/2 rad/s) 与触碰法伤 (100% ATK)
			st.DustAngle = math.Mod(st.DustAngle+(math.Pi/2.0)*dt, 2*math.Pi)
			if ctx.ops != nil {
				for _, op := range *ctx.ops {
					if op == nil || !op.alive() {
						continue
					}
					if cd, okCD := st.DustHitCD[op]; okCD && t < cd {
						continue
					}
					dx := op.cell[0] - e.position[0]
					dy := op.cell[1] - e.position[1]
					dist := math.Hypot(dx, dy)
					hit := math.Abs(dist-1.0) <= 0.35
					if !hit && st.Phase >= 2 {
						hit = math.Abs(dist-2.0) <= 0.35
					}
					if hit {
						dmg := resolveDamage(e.atk(), "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
						op.takeWithMeta(dmg, "MAGIC", nil, 0)
						st.DustHitCD[op] = t + 1.0
					}
				}
			}

			// P2 定期产茧 (cd=45 / init=10)
			if st.Phase == 2 {
				st.CocoonSpreadTm -= dt
				if st.CocoonSpreadTm <= 1e-9 {
					st.CocoonSpreadTm = st.CocoonSpreadCD
					spreadCocoons(ctx, cs)
				}
			}

		case "lrking":
			e.invincible = true
			e.spec.Unblockable = true
			e.spec.LifeCost = 0
		}
	}

	// Count after all spreads, including the immediate P3 cast.
	if doom != nil {
		count := 0
		for _, e := range *ctx.enemies {
			if liveCocoon(e) {
				count++
			}
		}
		if count >= doom.DoomCount {
			ctx.addLife(doom.DoomValue)
			doom.DoomTriggered = true
		}
	}
}
