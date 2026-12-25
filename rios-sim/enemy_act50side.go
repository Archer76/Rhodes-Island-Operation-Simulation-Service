package main

import (
	"encoding/json"
	"math"
	"strings"
)

// enemy_act50side.go 实现 SideStory「泡影苍霆」(act50side / PY，怪物猎人联动) 全量三层活动插件：
//
// 1. 环境与装置机制：
//    - env_039_act50side（翔虫与御龙系统）：
//      * 4 种翔虫技装置：trap_273_pycgp（不完全充能反击）、trap_274_pyctrn（泡影流大冲击）、
//        trap_275_pycfly（翔虫闪击）、trap_276_pycstp（束缚铁虫丝）——造成伤害并积累御龙值
//      * 4 种御龙指令装置：trap_281_ctlrol（反壳龟滚动）、trap_282_ctlspy（影丝蛛束缚）、
//        trap_283_ctlblk（岩甲兽高台）、trap_284_ctlzog（雷狼龙撞墙倒地）
//      * 岩甲兽生成地形封锁：trap_277_pycblk（盘踞岩峰，禁止地面部署；EX-5 突袭不可撤退）
//    - env_008_lightning_ally_enemy（PY-EX-8 落雷环境）：interval=30s / delay=5s / times=3 / cnt=2 / value=800
//    - env_gbuff_new_with_verify（sandbox_rain / character_not_withdrawable）
//    - PY-P-1 预置装置：trap_012_mine（干扰地雷 25s 装填 / 2000 真伤 + 15s 1.5x 脆弱）与 trap_097_hstone（城防路障）
//    - 特殊地块：tile_fence_bound / tile_wall（雷狼龙 ReinRush 撞墙判定）
//
// 2. 全量活动敌人（10 组活动敌 + 2 组 PY-S-1 覆写客串敌）：
//    - enemy_10129_pycdog / _2 / _2_b（冠鸣龙 / 冠鸣龙王）：周围 2 格敌方阵亡时战栗停攻 3s（雷之主阵亡 30s）
//    - enemy_10130_pycpok / _2 / _2_b（碎壳螈 / 大名碎壳螈）：周围 1.5 格有我方单位时缩壳停攻
//    - enemy_10131_pycshd / _2（盗壳虫 / 横纲盗壳虫）：12000 / 16000 屏障（EX-2 突袭 ×1.5），半破/全破追踪
//    - enemy_10132_pyceat / _2（大喰怪 / 荒神大喰怪）：Eat（initCD=2, CD=5）吞食 0.8 格内重量<=2 敌方→下次 1.5x 远程溅射+3s 眩晕
//    - enemy_10133_pycrol / _2（反壳龟 / 反壳龟·缚）：移动碾压（0.5 格 1.0x ATK）+ 御龙 300 阈值（CrushEnemy 15x/污染 20x + 2s 束缚）
//    - enemy_10134_pycspy / _2（影丝蛛 / 影丝蛛·怨）：飞行 + Lasso（CD=8, 3 格, 0.45x ATK + 10s 眩晕）+ 御龙 300 阈值（Lasso2 3 目标 5x/10x）
//    - enemy_10135_pycjmp / _2（咒鬼 / 咒鬼·真）：3 连击法术 + 受击降攻（-6%×10 / -5%×12）
//    - enemy_10136_pycblk / _2（岩甲兽 / 岩甲兽·咒）：Spawn1（initCD=20）封锁周围 4 格地面 + 御龙 300 阈值
//    - enemy_10137_pycvol（“异兽”熔火蜗）：半血 +40 ASPD + 普攻 10s 灼伤 DoT + 10s 周期 1000 范围伤害 + Pollute（CD=20 污染 3 敌）
//    - enemy_1573_pyczog（“雷之主”/雷狼龙，L0/L1/L2）：5 项控制免疫、断尾（7000 累计伤）、蓄电→超带电状态（5s 无敌 + +50% 攻 + 5s 全场眩晕，
//      90000 伤害解除超带电）、Roar1/2、Slap1/2、ElectricBall1/2、Rush1/2、御龙 ReinRush 撞墙（HitWall 20000 → 2 次 HitDown 50000 + 20s 倒地 -80% 防 -30 抗）
//    - enemy_7010_bldrgn / _b（巨翼兽）：受击起飞 150s 远程并附带 10% ATK 灼燃损伤
//    - enemy_7054_xbsmi / _b（香草翼兽）：<=20% HP 触发 Blooming（12s 80% 减伤 + 2 格 2.5x 伤害）与 SunshineFlames（双目标 1.5x）

const act50ID = "act50side"

func init() {
	registerActivityMechSpecBuilder(act50ID, buildAct50MechSpec)
	registerActivityBattleHook(act50BattleHook{})
}

type act50LightningConfig struct {
	Interval float64 `json:"interval"`
	Delay    float64 `json:"delay"`
	Value    float64 `json:"value"`
	Times    int     `json:"times"`
	Cnt      int     `json:"cnt"`
	Level    int     `json:"level"`
}

type act50MechConfig struct {
	Enabled               bool                  `json:"enabled"`
	StageCode             string                `json:"stage_code,omitempty"`
	MapW                  int                   `json:"map_w,omitempty"`
	MapH                  int                   `json:"map_h,omitempty"`
	Env039                bool                  `json:"env_039,omitempty"`
	SandboxRain           bool                  `json:"sandbox_rain,omitempty"`
	Lightning             *act50LightningConfig `json:"lightning,omitempty"`
	PycshdShieldMul       float64               `json:"pycshd_shield_mul,omitempty"`
	PycblkNotWithdrawable bool                  `json:"pycblk_not_withdrawable,omitempty"`
	CtlblkCostAdd         int                   `json:"ctlblk_cost_add,omitempty"`
	HstoneHPMul           float64               `json:"hstone_hp_mul,omitempty"`
	HstoneDefMul          float64               `json:"hstone_def_mul,omitempty"`
	BossLevel             int                   `json:"boss_level,omitempty"` // 0=PY-8, 1=PY-EX-8, 2=PY-S-1
	WallCells             [][2]int              `json:"wall_cells,omitempty"`
	FenceBoundCells       [][2]int              `json:"fence_bound_cells,omitempty"`
	Mines                 [][2]int              `json:"mines,omitempty"`
	Hstones               [][2]int              `json:"hstones,omitempty"`
	AvailableTokens       []string              `json:"available_tokens,omitempty"`
}

func buildAct50MechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	isAct50 := strings.Contains(strings.ToLower(st.LevelID), "act50side") ||
		strings.HasPrefix(strings.ToLower(st.Code), "td-") ||
		strings.HasPrefix(strings.ToLower(st.Code), "py-")
	env039 := false
	sandboxRain := false
	var lightning *act50LightningConfig
	shieldMul := 1.0
	notWithdrawable := false
	ctlblkCostAdd := 0
	hstoneHPMul := 1.0
	hstoneDefMul := 1.0

	for _, r := range st.Runes {
		if !maskApplies(r.DifficultyMask, difficulty) {
			continue
		}
		switch r.Key {
		case "env_system_new":
			key := ""
			for _, b := range r.Blackboard {
				if b.Key == "key" {
					key = strings.TrimSpace(b.ValueStr)
				}
			}
			switch key {
			case "env_039_act50side":
				isAct50 = true
				env039 = true
			case "env_008_lightning_ally_enemy":
				lc := &act50LightningConfig{
					Interval: 30.0,
					Delay:    5.0,
					Value:    800.0,
					Times:    3,
					Cnt:      2,
					Level:    2,
				}
				if v := bbNumber(r.Blackboard, "interval"); v != nil && *v > 0 {
					lc.Interval = *v
				}
				if v := bbNumber(r.Blackboard, "delay"); v != nil && *v > 0 {
					lc.Delay = *v
				}
				if v := bbNumber(r.Blackboard, "value"); v != nil && *v > 0 {
					lc.Value = *v
				}
				if v := bbNumber(r.Blackboard, "times"); v != nil && *v > 0 {
					lc.Times = int(math.Round(*v))
				}
				if v := bbNumber(r.Blackboard, "cnt"); v != nil && *v > 0 {
					lc.Cnt = int(math.Round(*v))
				}
				if v := bbNumber(r.Blackboard, "level"); v != nil && *v > 0 {
					lc.Level = int(math.Round(*v))
				}
				lightning = lc
			}
		case "env_gbuff_new_with_verify":
			key, ch := "", ""
			for _, b := range r.Blackboard {
				switch b.Key {
				case "key":
					key = strings.TrimSpace(b.ValueStr)
				case "char":
					ch = strings.TrimSpace(b.ValueStr)
				}
			}
			if key == "sandbox_rain" {
				sandboxRain = true
			}
			if key == "character_not_withdrawable" && ch == "trap_277_pycblk" {
				notWithdrawable = true
			}
		case "enemy_talent_blackb_mul":
			enemyKey := ""
			for _, b := range r.Blackboard {
				if b.Key == "enemy" {
					enemyKey = strings.TrimSpace(b.ValueStr)
				}
			}
			if enemyKey == "enemy_10131_pycshd_2" {
				if v := bbNumber(r.Blackboard, "Shield.dynamic"); v != nil && *v > 0 {
					shieldMul = *v
				}
			}
		case "char_cost_add":
			ch := ""
			for _, b := range r.Blackboard {
				if b.Key == "char" {
					ch = strings.TrimSpace(b.ValueStr)
				}
			}
			if ch == "trap_283_ctlblk" {
				if v := bbNumber(r.Blackboard, "value"); v != nil {
					ctlblkCostAdd = int(math.Round(*v))
				}
			}
		case "char_attribute_mul":
			ch := ""
			for _, b := range r.Blackboard {
				if b.Key == "char" {
					ch = strings.TrimSpace(b.ValueStr)
				}
			}
			if ch == "trap_097_hstone" {
				if v := bbNumber(r.Blackboard, "max_hp"); v != nil && *v > 0 {
					hstoneHPMul = *v
				}
				if v := bbNumber(r.Blackboard, "def"); v != nil && *v > 0 {
					hstoneDefMul = *v
				}
			}
		}
	}
	if !isAct50 {
		return nil
	}

	cfg := act50MechConfig{
		Enabled:               true,
		StageCode:             st.Code,
		MapW:                  st.Map.Width,
		MapH:                  st.Map.Height,
		Env039:                env039,
		SandboxRain:           sandboxRain,
		Lightning:             lightning,
		PycshdShieldMul:       shieldMul,
		PycblkNotWithdrawable: notWithdrawable,
		CtlblkCostAdd:         ctlblkCostAdd,
		HstoneHPMul:           hstoneHPMul,
		HstoneDefMul:          hstoneDefMul,
	}

	lowID := strings.ToLower(st.LevelID)
	switch {
	case strings.Contains(lowID, "sub-1-1") || strings.EqualFold(st.Code, "TD-S-1") || strings.EqualFold(st.Code, "PY-S-1"):
		cfg.BossLevel = 2
	case strings.Contains(lowID, "ex08") || strings.EqualFold(st.Code, "TD-EX-8") || strings.EqualFold(st.Code, "PY-EX-8"):
		cfg.BossLevel = 1
	}

	for y := 0; y < st.Map.Height && y < len(st.Map.Tiles); y++ {
		for x := 0; x < st.Map.Width && x < len(st.Map.Tiles[y]); x++ {
			tk := st.Map.Tiles[y][x].Key
			switch tk {
			case "tile_wall", "tile_forbidden":
				cfg.WallCells = append(cfg.WallCells, [2]int{x, y})
			case "tile_fence_bound":
				cfg.WallCells = append(cfg.WallCells, [2]int{x, y})
				cfg.FenceBoundCells = append(cfg.FenceBoundCells, [2]int{x, y})
			}
		}
	}

	if raw != nil && len(raw["predefines"]) > 0 {
		var pre struct {
			TokenInsts []struct {
				Position struct {
					Row int `json:"row"`
					Col int `json:"col"`
				} `json:"position"`
				Inst struct {
					CharacterKey string `json:"characterKey"`
				} `json:"inst"`
			} `json:"tokenInsts"`
			TokenCards []struct {
				Inst struct {
					CharacterKey string `json:"characterKey"`
				} `json:"inst"`
			} `json:"tokenCards"`
		}
		if json.Unmarshal(raw["predefines"], &pre) == nil {
			for _, tk := range pre.TokenInsts {
				cell := [2]int{tk.Position.Col, tk.Position.Row}
				switch tk.Inst.CharacterKey {
				case "trap_012_mine":
					cfg.Mines = append(cfg.Mines, cell)
				case "trap_097_hstone":
					cfg.Hstones = append(cfg.Hstones, cell)
				}
			}
			seen := map[string]bool{}
			for _, tc := range pre.TokenCards {
				k := tc.Inst.CharacterKey
				if k != "" && !seen[k] {
					seen[k] = true
					cfg.AvailableTokens = append(cfg.AvailableTokens, k)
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
	out.Mechanisms = append(out.Mechanisms, act50ID)
	out.MechConfig[act50ID] = blob
	return nil
}

// =========================================================================
// 运行期状态结构
// =========================================================================

type act50MineState struct {
	Cell   [2]int
	ArmRem float64 // 25s
	Used   bool
}

type act50OpDot struct {
	Rem      float64
	TickAcc  float64
	Damage   float64
	Interval float64
}

type act50CounterBuff struct {
	Rem      float64
	AtkScale float64 // 2.0
	SPGain   float64 // 5.0
	RideVal  float64 // 80.0
}

type act50CtxState struct {
	Enabled         bool
	MapW, MapH      int
	BossLevel       int
	PycshdShieldMul float64
	Lightning       *act50LightningConfig

	// env_008_lightning_ally_enemy 状态机
	LightRNG      *probRNG
	LightCycleRem float64
	LightWavesRem int
	LightWaveAcc  float64
	LightStrikes  int

	// 场地与装置
	WallCells    map[[2]int]bool
	SealedCells  map[[2]int]bool // enemy_10136_pycblk / trap_277_pycblk 封锁的地面
	Mines        []*act50MineState
	OpDots       map[*operator]*act50OpDot
	CounterBuffs map[*operator]*act50CounterBuff
}

type act50EnemyState struct {
	BaseKind   string
	IsEliteVar bool // _2 变体
	BossLevel  int

	// 通用：地雷脆弱（1.5x / 15s）与熔火蜗污染增益（+1.0 移速、1.2x 伤害、增强御龙）
	MineFragileRem float64
	Polluted       bool

	// 冠鸣龙（pycdog）：战栗停攻
	DisarmedRem float64

	// 碎壳螈（pycpok）：周围 1.5 格有干员时缩壳停攻
	CurledUp bool

	// 盗壳虫（pycshd）：动态屏障
	ShieldHP      float64
	ShieldMax     float64
	ShieldHalfVal float64
	HalfBroken    bool
	ShieldBroken  bool

	// 大喰怪（pyceat）：Eat 冷却与强化远程攻状态
	EatCD   float64
	AteBuff bool

	// 反壳龟（pycrol）：滚动碾压计时
	CrushAcc float64

	// 影丝蛛（pycspy）：Lasso 冷却
	LassoCD float64

	// 咒鬼（pycjmp）：受击降攻层数
	DebuffStacks    int
	DebuffMaxStacks int
	DebuffAtkPer    float64 // -0.06 or -0.05

	// 岩甲兽（pycblk）：Spawn1 封锁周围 4 格
	Spawn1CD   float64
	Spawn1Done bool

	// 通用御龙体系（反壳龟 / 影丝蛛 / 岩甲兽 / 雷之主）
	Rideable       bool
	RidingVal      float64
	RidingMax      float64
	RidingReady    bool
	RidingReadyRem float64
	RidingReadyDur float64
	RidingDone     bool

	// 熔火蜗（pycvol）
	VolRangeCD   float64
	VolPolluteCD float64

	// 雷之主（pyczog）
	IsBoss            bool
	TailCutAccum      float64
	TailCutDone       bool
	Supercharged      bool
	SuperchargeInvRem float64
	SuperchargeDmgAcc float64
	SuperchargeMaxDmg float64 // 90000
	SuperchargeAtkRem float64 // Electrify +50% ATK (10s)
	Roar2AtkRem       float64 // Roar2 +20% ATK (50s)
	ChargeCD          float64
	ChargeStacks      int
	RoarCD            float64
	SlapCD            float64
	BallCD            float64
	RushCD            float64
	WallHitCount      int
	HitDownRem        float64 // 20s 倒地（-80% 防、-30 抗）

	// 巨翼兽（bldrgn）与香草翼兽（xbsmi）
	BldrgnFlyRem  float64
	XbsmiBloomed  bool
	XbsmiBloomRem float64
	XbsmiFlameAcc float64
}

func act50BaseKind(enemyID string) (base string, isVar2 bool) {
	s := strings.TrimSpace(enemyID)
	s = strings.TrimSuffix(s, "_b")
	if strings.HasSuffix(s, "_2") {
		return strings.TrimSuffix(s, "_2"), true
	}
	return s, false
}

func isAct50TrapKey(charID string) bool {
	switch charID {
	case "trap_273_pycgp", "trap_274_pyctrn", "trap_275_pycfly", "trap_276_pycstp",
		"trap_277_pycblk",
		"trap_281_ctlrol", "trap_282_ctlspy", "trap_283_ctlblk", "trap_284_ctlzog":
		return true
	}
	return false
}

// =========================================================================
// ActivityBattleHook 实现
// =========================================================================

type act50BattleHook struct{}

func (act50BattleHook) ActivityID() string { return act50ID }

func (act50BattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	raw, ok := spec.MechConfig[act50ID]
	if !ok || len(raw) == 0 {
		return
	}
	var cfg act50MechConfig
	if err := json.Unmarshal(raw, &cfg); err != nil || !cfg.Enabled {
		return
	}
	if cfg.PycshdShieldMul <= 0 {
		cfg.PycshdShieldMul = 1.0
	}
	walls := make(map[[2]int]bool, len(cfg.WallCells))
	for _, wc := range cfg.WallCells {
		walls[wc] = true
	}
	mines := make([]*act50MineState, 0, len(cfg.Mines))
	for _, mc := range cfg.Mines {
		mines = append(mines, &act50MineState{Cell: mc, ArmRem: 25.0})
	}
	cs := &act50CtxState{
		Enabled:         true,
		MapW:            cfg.MapW,
		MapH:            cfg.MapH,
		BossLevel:       cfg.BossLevel,
		PycshdShieldMul: cfg.PycshdShieldMul,
		Lightning:       cfg.Lightning,
		WallCells:       walls,
		SealedCells:     map[[2]int]bool{},
		Mines:           mines,
		OpDots:          map[*operator]*act50OpDot{},
		CounterBuffs:    map[*operator]*act50CounterBuff{},
	}
	if cfg.Lightning != nil {
		cs.LightRNG = newProbRNG(defaultProbRNGSeed)
		cs.LightCycleRem = cfg.Lightning.Delay
		if cs.LightCycleRem <= 0 {
			cs.LightCycleRem = cfg.Lightning.Interval
		}
	}
	setCtxActState(ctx, act50ID, cs)
}

func (act50BattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs, ok := getCtxActState[act50CtxState](e.sim, act50ID)
	if !ok || !cs.Enabled {
		return
	}
	base, isVar2 := act50BaseKind(e.spec.EnemyID)
	st := &act50EnemyState{
		BaseKind:   base,
		IsEliteVar: isVar2,
		BossLevel:  cs.BossLevel,
	}

	switch base {
	case "enemy_10129_pycdog":
		// 冠鸣龙 / 冠鸣龙王
	case "enemy_10130_pycpok":
		// 碎壳螈 / 大名碎壳螈
	case "enemy_10131_pycshd":
		if isVar2 {
			st.ShieldMax = 16000.0 * cs.PycshdShieldMul
			st.ShieldHalfVal = 8000.0 * cs.PycshdShieldMul
		} else {
			st.ShieldMax = 12000.0
			st.ShieldHalfVal = 6000.0
		}
		st.ShieldHP = st.ShieldMax
	case "enemy_10132_pyceat":
		st.EatCD = 2.0 // initCD = 2
	case "enemy_10133_pycrol":
		st.Rideable = true
		st.RidingMax = 300.0
		st.RidingReadyDur = 30.0
	case "enemy_10134_pycspy":
		e.spec.IsFlying = true
		st.LassoCD = 0.0 // initCD = 0, cd = 8
		st.Rideable = true
		st.RidingMax = 300.0
		st.RidingReadyDur = 30.0
	case "enemy_10135_pycjmp":
		if isVar2 {
			st.DebuffMaxStacks = 12
			st.DebuffAtkPer = -0.05
		} else {
			st.DebuffMaxStacks = 10
			st.DebuffAtkPer = -0.06
		}
	case "enemy_10136_pycblk":
		st.Spawn1CD = 20.0
		st.Rideable = true
		st.RidingMax = 300.0
		st.RidingReadyDur = 30.0
	case "enemy_10137_pycvol":
		st.VolRangeCD = 10.0
		st.VolPolluteCD = 0.0 // initCD = 0, cd = 20
	case "enemy_1573_pyczog":
		st.IsBoss = true
		st.Rideable = true
		if cs.BossLevel >= 2 {
			st.RidingMax = 1500.0
		} else {
			st.RidingMax = 1000.0
		}
		st.RidingReadyDur = 25.0
		st.SuperchargeMaxDmg = 90000.0
		st.ChargeCD = 50.0
		st.RoarCD = 0.0
		st.SlapCD = 18.0
		st.BallCD = 7.0
		st.RushCD = 12.0
		if e.spec.Immunities == nil {
			e.spec.Immunities = map[string]bool{}
		}
		for _, k := range []string{"stunImmune", "silenceImmune", "sleepImmune", "frozenImmune", "levitateImmune"} {
			e.spec.Immunities[k] = true
		}
	case "enemy_7010_bldrgn":
		// 巨翼兽
	case "enemy_7054_xbsmi":
		// 香草翼兽
	default:
		// 其他客串小怪仍挂状态以支持地雷脆弱/熔火蜗污染
	}
	setEnemyActState(e, act50ID, st)
}

func (act50BattleHook) IsStageTrapKey(charID string) bool {
	return isAct50TrapKey(charID)
}

func (act50BattleHook) ValidateOperatorDeploy(ctx *simCtx, op *operator, cell [2]int, t float64) ActivityDeployDecision {
	cs, ok := getCtxActState[act50CtxState](ctx, act50ID)
	if !ok || !cs.Enabled {
		return ActivityDeployDecision{}
	}
	if cs.SealedCells[cell] {
		return ActivityDeployDecision{RejectReason: "岩甲兽盘踞岩峰封锁地块，不可部署"}
	}
	return ActivityDeployDecision{}
}

func (act50BattleHook) DeployStageTrap(ctx *simCtx, charID string, cell [2]int) bool {
	if ctx == nil || !isAct50TrapKey(charID) {
		return false
	}
	cs, ok := getCtxActState[act50CtxState](ctx, act50ID)
	if !ok || !cs.Enabled {
		return false
	}
	t := ctx.Time()

	// 查找部署格上或最近的存活干员（翔虫技以干员攻击力为基准）
	findOp := func() *operator {
		if ctx.ops == nil {
			return nil
		}
		var best *operator
		bestD := math.Inf(1)
		for _, op := range *ctx.ops {
			if op == nil || !op.alive() {
				continue
			}
			d := math.Hypot(op.cell[0]-float64(cell[0]), op.cell[1]-float64(cell[1]))
			if d < bestD {
				bestD = d
				best = op
			}
		}
		if bestD <= 1.5 {
			return best
		}
		return nil
	}

	switch charID {
	case "trap_273_pycgp": // 不完全充能反击
		if op := findOp(); op != nil {
			cs.CounterBuffs[op] = &act50CounterBuff{
				Rem:      10.0,
				AtkScale: 2.0,
				SPGain:   5.0,
				RideVal:  80.0,
			}
		}
		act50EmitEvent(ctx, t, "act50_wirebug_pycgp", charID)
		return true

	case "trap_274_pyctrn": // 泡影流大冲击：2.0x ATK + 500 御龙值 + 停顿
		op := findOp()
		baseDmg := 500.0
		if op != nil && op.atk() > 0 {
			baseDmg = op.atk() * 2.0
		}
		if ctx.enemies != nil {
			for _, e := range *ctx.enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap {
					continue
				}
				if math.Hypot(e.position[0]-float64(cell[0]), e.position[1]-float64(cell[1])) <= 2.5 {
					dmg := resolveDamage(baseDmg, "PHYSICAL", 1.0, e.def(), e.res(), 0)
					e.takeTyped(dmg, "PHYSICAL", op, false)
					e.sluggishTimer = math.Max(e.sluggishTimer, 3.0)
					act50AddRidingValue(e, 500.0, ctx, t)
				}
			}
		}
		act50EmitEvent(ctx, t, "act50_wirebug_pyctrn", charID)
		return true

	case "trap_275_pycfly": // 翔虫闪击：同行 2.0x ATK + 400 御龙值
		op := findOp()
		baseDmg := 400.0
		if op != nil && op.atk() > 0 {
			baseDmg = op.atk() * 2.0
		}
		if ctx.enemies != nil {
			for _, e := range *ctx.enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap {
					continue
				}
				if math.Abs(e.position[1]-float64(cell[1])) <= 0.65 {
					dmg := resolveDamage(baseDmg, "PHYSICAL", 1.0, e.def(), e.res(), 0)
					e.takeTyped(dmg, "PHYSICAL", op, false)
					act50AddRidingValue(e, 400.0, ctx, t)
				}
			}
		}
		act50EmitEvent(ctx, t, "act50_wirebug_pycfly", charID)
		return true

	case "trap_276_pycstp": // 束缚铁虫丝：范围内 2.0x ATK + 350 御龙值 + 束缚
		op := findOp()
		baseDmg := 350.0
		if op != nil && op.atk() > 0 {
			baseDmg = op.atk() * 2.0
		}
		if ctx.enemies != nil {
			for _, e := range *ctx.enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap {
					continue
				}
				if math.Hypot(e.position[0]-float64(cell[0]), e.position[1]-float64(cell[1])) <= 2.5 {
					dmg := resolveDamage(baseDmg, "PHYSICAL", 1.0, e.def(), e.res(), 0)
					e.takeTyped(dmg, "PHYSICAL", op, false)
					e.applyBind(4.0)
					act50AddRidingValue(e, 350.0, ctx, t)
				}
			}
		}
		act50EmitEvent(ctx, t, "act50_wirebug_pycstp", charID)
		return true

	case "trap_277_pycblk": // 盘踞岩峰
		cs.SealedCells[cell] = true
		act50EmitEvent(ctx, t, "act50_trap_pycblk", charID)
		return true

	case "trap_281_ctlrol": // 御龙：反壳龟（滚动至目标格，对路径/目标敌方造成 15x/20x CrushEnemy + 2s 束缚）
		act50ExecuteRideRoll(ctx, cell, t)
		return true

	case "trap_282_ctlspy": // 御龙：影丝蛛（传送至目标格并束缚最多 3 个敌方，5x/10x 伤害 + 10s/20s 束缚）
		act50ExecuteRideSpy(ctx, cell, t)
		return true

	case "trap_283_ctlblk": // 御龙：岩甲兽（传送至目标格并在周围 4 格生成高台/解除封锁）
		act50ExecuteRideBlk(ctx, cs, cell, t)
		return true

	case "trap_284_ctlzog": // 御龙：雷狼龙（冲刺撞墙 HitWall 20000 → 第 2 次 HitDown 50000 + 20s 倒地 -80% 防 -30 抗）
		act50ExecuteRideZog(ctx, cs, cell, t)
		return true
	}
	return false
}

func act50EmitEvent(ctx *simCtx, t float64, kind, who string) {
	if ctx != nil && ctx.verdict != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: kind, Who: who})
	}
}

func act50AddRidingValue(e *enemy, val float64, ctx *simCtx, t float64) {
	if e == nil || !e.alive() || val <= 0 {
		return
	}
	st, ok := getEnemyActState[act50EnemyState](e, act50ID)
	if !ok || !st.Rideable || st.RidingReady || st.RidingDone {
		return
	}
	st.RidingVal += val
	if st.RidingVal >= st.RidingMax {
		st.RidingVal = st.RidingMax
		st.RidingReady = true
		st.RidingReadyRem = st.RidingReadyDur
		if st.RidingReadyRem <= 0 {
			st.RidingReadyRem = 25.0
		}
		e.applyDowned(st.RidingReadyRem)
		act50EmitEvent(ctx, t, "act50_riding_ready", e.spec.Name)
	}
}

func act50ExecuteRideRoll(ctx *simCtx, cell [2]int, t float64) {
	if ctx == nil || ctx.enemies == nil {
		return
	}
	for _, r := range *ctx.enemies {
		if r == nil || !r.alive() || r.leaked || r.offMap {
			continue
		}
		st, ok := getEnemyActState[act50EnemyState](r, act50ID)
		if !ok || st.BaseKind != "enemy_10133_pycrol" || !st.RidingReady {
			continue
		}
		st.RidingReady = false
		st.RidingDone = true
		st.RidingVal = 0
		r.downedTimer = 0
		scale := 15.0
		if st.Polluted {
			scale = 20.0
		}
		r.position = [2]float64{float64(cell[0]), float64(cell[1])}
		for _, other := range *ctx.enemies {
			if other == nil || other == r || !other.alive() || other.leaked || other.offMap {
				continue
			}
			if math.Hypot(other.position[0]-float64(cell[0]), other.position[1]-float64(cell[1])) <= 1.2 {
				dmg := resolveDamage(r.atk()*scale, "PHYSICAL", 1.0, other.def(), other.res(), 0)
				other.takeTyped(dmg, "PHYSICAL", nil, false)
				other.applyBind(2.0)
			}
		}
		act50EmitEvent(ctx, t, "act50_ride_pycrol", r.spec.Name)
	}
}

func act50ExecuteRideSpy(ctx *simCtx, cell [2]int, t float64) {
	if ctx == nil || ctx.enemies == nil {
		return
	}
	for _, r := range *ctx.enemies {
		if r == nil || !r.alive() || r.leaked || r.offMap {
			continue
		}
		st, ok := getEnemyActState[act50EnemyState](r, act50ID)
		if !ok || st.BaseKind != "enemy_10134_pycspy" || !st.RidingReady {
			continue
		}
		st.RidingReady = false
		st.RidingDone = true
		st.RidingVal = 0
		r.downedTimer = 0
		r.position = [2]float64{float64(cell[0]), float64(cell[1])}
		scale, dur := 5.0, 10.0
		if st.Polluted {
			scale, dur = 10.0, 20.0
		}
		hits := 0
		for _, other := range *ctx.enemies {
			if hits >= 3 {
				break
			}
			if other == nil || other == r || !other.alive() || other.leaked || other.offMap {
				continue
			}
			if math.Hypot(other.position[0]-float64(cell[0]), other.position[1]-float64(cell[1])) <= 3.0 {
				dmg := resolveDamage(r.atk()*scale, "MAGIC", 1.0, other.def(), other.res(), 0)
				other.takeTyped(dmg, "MAGIC", nil, false)
				other.applyBind(dur)
				hits++
			}
		}
		act50EmitEvent(ctx, t, "act50_ride_pycspy", r.spec.Name)
	}
}

func act50ExecuteRideBlk(ctx *simCtx, cs *act50CtxState, cell [2]int, t float64) {
	if ctx == nil || ctx.enemies == nil {
		return
	}
	for _, r := range *ctx.enemies {
		if r == nil || !r.alive() || r.leaked || r.offMap {
			continue
		}
		st, ok := getEnemyActState[act50EnemyState](r, act50ID)
		if !ok || st.BaseKind != "enemy_10136_pycblk" || !st.RidingReady {
			continue
		}
		st.RidingReady = false
		st.RidingDone = true
		st.RidingVal = 0
		r.downedTimer = 0
		r.position = [2]float64{float64(cell[0]), float64(cell[1])}
		dirs := [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
		for _, d := range dirs {
			nc := [2]int{cell[0] + d[0], cell[1] + d[1]}
			delete(cs.SealedCells, nc)
			cs.WallCells[nc] = true
		}
		act50EmitEvent(ctx, t, "act50_ride_pycblk", r.spec.Name)
		break // 仅传送一只进入御龙状态的岩甲兽
	}
}

func act50ExecuteRideZog(ctx *simCtx, cs *act50CtxState, cell [2]int, t float64) {
	if ctx == nil || ctx.enemies == nil {
		return
	}
	for _, b := range *ctx.enemies {
		if b == nil || !b.alive() || b.leaked || b.offMap {
			continue
		}
		st, ok := getEnemyActState[act50EnemyState](b, act50ID)
		if !ok || !st.IsBoss || !st.RidingReady {
			continue
		}
		// 检查冲刺方向上是否命中高台/墙壁或边界
		hitWall := cs.WallCells[cell] || cell[0] <= 0 || cell[1] <= 0 ||
			(cs.MapW > 0 && cell[0] >= cs.MapW-1) || (cs.MapH > 0 && cell[1] >= cs.MapH-1)
		b.position = [2]float64{float64(cell[0]), float64(cell[1])}

		// 冲刺途中撞击其他敌人（CrushEnemy: 3x / 污染 5x）
		crushScale := 3.0
		if st.Polluted {
			crushScale = 5.0
		}
		for _, other := range *ctx.enemies {
			if other == nil || other == b || !other.alive() || other.leaked || other.offMap {
				continue
			}
			if math.Hypot(other.position[0]-b.position[0], other.position[1]-b.position[1]) <= 0.8 {
				dmg := resolveDamage(b.atk()*crushScale, "PHYSICAL", 1.0, other.def(), other.res(), 0)
				other.takeTyped(dmg, "PHYSICAL", nil, false)
			}
		}

		if hitWall {
			st.WallHitCount++
			if st.WallHitCount < 2 {
				// HitWall: 20000 真实伤害
				b.takeTyped(20000.0, "TRUE", nil, false)
				act50EmitEvent(ctx, t, "act50_pyczog_hit_wall", b.spec.Name)
			} else {
				// HitDown: 50000 真实伤害 + 20s 倒地（-80% 防御、-30 法抗）
				st.RidingReady = false
				st.RidingDone = true
				st.RidingVal = 0
				st.HitDownRem = 20.0
				b.takeTyped(50000.0, "TRUE", nil, false)
				b.applyDowned(20.0)
				act50EmitEvent(ctx, t, "act50_pyczog_hit_down", b.spec.Name)
			}
		}
	}
}

func (act50BattleHook) EnemyStatDeltas(e *enemy) (atkD, defD, resD, weightD float64) {
	st, ok := getEnemyActState[act50EnemyState](e, act50ID)
	if !ok {
		return 0, 0, 0, 0
	}
	if st.BaseKind == "enemy_10135_pycjmp" && st.DebuffStacks > 0 {
		atkD += e.spec.ATK * st.DebuffAtkPer * float64(st.DebuffStacks)
	}
	if st.Polluted {
		atkD += e.spec.ATK * 0.20
	}
	if st.IsBoss {
		if st.SuperchargeAtkRem > 0 {
			atkD += e.spec.ATK * 0.50
		}
		if st.Roar2AtkRem > 0 {
			atkD += e.spec.ATK * 0.20
		}
		if st.HitDownRem > 0 {
			defD -= e.spec.DEF * 0.80
			resD -= 30.0
		}
	}
	return atkD, defD, resD, 0
}

func (act50BattleHook) EnemyAspdDelta(e *enemy) float64 {
	st, ok := getEnemyActState[act50EnemyState](e, act50ID)
	if !ok {
		return 0
	}
	d := 0.0
	if st.BaseKind == "enemy_10137_pycvol" && e.spec.HP > 0 && e.hp/e.spec.HP <= 0.5 {
		d += 40.0
	}
	if st.IsBoss && st.Supercharged {
		d += 30.0
	}
	return d
}

func (act50BattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	st, ok := getEnemyActState[act50EnemyState](e, act50ID)
	if !ok {
		return 1.0
	}
	if st.Polluted && e.spec.MoveSpeed > 0 {
		return (e.spec.MoveSpeed + 1.0) / e.spec.MoveSpeed
	}
	return 1.0
}

func (act50BattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if amount <= 0 {
		return amount
	}
	st, ok := getEnemyActState[act50EnemyState](e, act50ID)
	if !ok {
		return amount
	}
	// 雷之主超带电切换 5s 无敌
	if st.IsBoss && st.SuperchargeInvRem > 0 {
		return 0
	}
	// 地雷脆弱 1.5x
	if st.MineFragileRem > 0 {
		amount *= 1.5
	}
	// 香草翼兽 Blooming 80% 减伤
	if st.BaseKind == "enemy_7054_xbsmi" && st.XbsmiBloomRem > 0 {
		amount *= 0.20
	}
	// 盗壳虫动态屏障吸收
	if st.BaseKind == "enemy_10131_pycshd" && st.ShieldHP > 0 {
		if amount <= st.ShieldHP {
			st.ShieldHP -= amount
			if !st.HalfBroken && st.ShieldHP <= st.ShieldHalfVal {
				st.HalfBroken = true
			}
			if st.ShieldHP <= 0 {
				st.ShieldHP = 0
				st.ShieldBroken = true
			}
			return 0
		}
		rem := amount - st.ShieldHP
		st.ShieldHP = 0
		st.HalfBroken = true
		st.ShieldBroken = true
		return rem
	}
	return amount
}

func (act50BattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	return amount
}

func (act50BattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	if e == nil || dealt <= 0 {
		return
	}
	st, ok := getEnemyActState[act50EnemyState](e, act50ID)
	if !ok {
		return
	}
	switch st.BaseKind {
	case "enemy_10135_pycjmp":
		if st.DebuffStacks < st.DebuffMaxStacks {
			st.DebuffStacks++
		}
	case "enemy_7010_bldrgn":
		if st.BldrgnFlyRem <= 0 {
			st.BldrgnFlyRem = 150.0
			e.spec.IsFlying = true
			e.spec.ApplyWay = "RANGED"
			if e.spec.AttackRange < 2.0 {
				e.spec.AttackRange = 2.5
			}
			releaseEnemyBlock(e)
			act50EmitEvent(e.sim, t, "act50_bldrgn_takeoff", e.spec.Name)
		}
	case "enemy_7054_xbsmi":
		if !st.XbsmiBloomed && e.spec.HP > 0 && e.hp/e.spec.HP <= 0.20 {
			st.XbsmiBloomed = true
			st.XbsmiBloomRem = 12.0
			if e.sim != nil && e.sim.ops != nil {
				for _, op := range *e.sim.ops {
					if op == nil || !op.alive() {
						continue
					}
					if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= 2.0 {
						dmg := resolveDamage(e.atk()*2.5, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
						op.takeWithMeta(dmg, "MAGIC", nil, 0)
					}
				}
			}
			act50EmitEvent(e.sim, t, "act50_xbsmi_bloom", e.spec.Name)
		}
	case "enemy_1573_pyczog":
		if !st.TailCutDone {
			st.TailCutAccum += dealt
			if st.TailCutAccum >= 7000.0 {
				st.TailCutDone = true
				act50EmitEvent(e.sim, t, "act50_pyczog_tail_cut", e.spec.Name)
			}
		}
		if st.Supercharged {
			st.SuperchargeDmgAcc += dealt
			if st.SuperchargeMaxDmg > 0 && st.SuperchargeDmgAcc >= st.SuperchargeMaxDmg {
				st.Supercharged = false
				st.SuperchargeDmgAcc = 0
				st.ChargeStacks = 0
				act50EmitEvent(e.sim, t, "act50_pyczog_electrify_end", e.spec.Name)
			}
		} else if e.spec.HP > 0 && e.hp/e.spec.HP <= 0.50 && st.ChargeStacks < 6 {
			// 半血触发超带电（Electrify）
			act50EnterSupercharge(e, st, t)
		}
	}
}

func act50EnterSupercharge(e *enemy, st *act50EnemyState, t float64) {
	if e == nil || st == nil || st.Supercharged {
		return
	}
	st.Supercharged = true
	st.ChargeStacks = 6
	st.SuperchargeDmgAcc = 0
	st.SuperchargeInvRem = 5.0
	st.SuperchargeAtkRem = 10.0
	st.RoarCD = 2.0
	st.SlapCD = 10.0
	st.RushCD = 15.0
	st.BallCD = 19.0
	e.invincible = true
	if e.sim != nil && e.sim.ops != nil {
		for _, op := range *e.sim.ops {
			if op == nil || !op.alive() {
				continue
			}
			if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= 15.0 {
				if !act50HasCounterStunImm(e.sim, op) {
					op.applyStun(5.0)
				}
			}
		}
	}
	act50EmitEvent(e.sim, t, "act50_pyczog_electrify", e.spec.Name)
}

func act50HasCounterStunImm(ctx *simCtx, op *operator) bool {
	if ctx == nil || op == nil {
		return false
	}
	cs, ok := getCtxActState[act50CtxState](ctx, act50ID)
	if !ok || cs.CounterBuffs == nil {
		return false
	}
	b := cs.CounterBuffs[op]
	return b != nil && b.Rem > 0
}

func (act50BattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	st, ok := getEnemyActState[act50EnemyState](e, act50ID)
	if !ok {
		return false
	}
	// 冠鸣龙战栗 / 碎壳螈缩壳 / 倒地御龙准备态：停止攻击
	if st.DisarmedRem > 0 || st.CurledUp || st.RidingReady || st.HitDownRem > 0 || st.SuperchargeInvRem > 0 {
		return true
	}
	if op == nil {
		return false
	}

	switch st.BaseKind {
	case "enemy_10132_pyceat":
		if st.AteBuff {
			st.AteBuff = false
			// HeavyAttack: 1.5x ATK 物理溅射（半径 1.5）+ 3s 眩晕
			for _, u := range ops {
				if u == nil || !u.alive() {
					continue
				}
				if math.Hypot(u.cell[0]-op.cell[0], u.cell[1]-op.cell[1]) <= 1.5 {
					dmg := resolveDamage(e.atk()*1.5, "PHYSICAL", 1.0, u.defense(), u.res(), u.dodgeVs("PHYSICAL"))
					u.takeWithMeta(dmg, "PHYSICAL", nil, 0)
					if !act50HasCounterStunImm(e.sim, u) {
						u.applyStun(3.0)
					}
				}
			}
			act50ApplyCounterReflect(e, op, t)
			return true
		}

	case "enemy_10135_pycjmp":
		// 咒鬼：三连击法术伤害
		for i := 0; i < 3; i++ {
			if !op.alive() {
				break
			}
			dmg := resolveDamage(e.atk(), "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
			op.takeWithMeta(dmg, "MAGIC", nil, 0)
		}
		act50ApplyCounterReflect(e, op, t)
		return true

	case "enemy_7054_xbsmi":
		// 香草翼兽 SunshineFlames：双目标 1.5x 法术
		hits := 0
		for _, u := range ops {
			if hits >= 2 {
				break
			}
			if u == nil || !u.alive() {
				continue
			}
			if math.Hypot(u.cell[0]-e.position[0], u.cell[1]-e.position[1]) <= math.Max(2.5, e.spec.AttackRange) {
				dmg := resolveDamage(e.atk()*1.5, "MAGIC", 1.0, u.defense(), u.res(), u.dodgeVs("MAGIC"))
				u.takeWithMeta(dmg, "MAGIC", nil, 0)
				hits++
			}
		}
		return hits > 0
	}
	return false
}

func (act50BattleHook) OnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	if e == nil || e.sim == nil || op == nil {
		return
	}
	cs, ok := getCtxActState[act50CtxState](e.sim, act50ID)
	if !ok || !cs.Enabled {
		return
	}
	st, has := getEnemyActState[act50EnemyState](e, act50ID)
	if !has {
		return
	}
	// 不完全充能反击（trap_273_pycgp）反伤与御龙值
	act50ApplyCounterReflect(e, op, t)

	switch st.BaseKind {
	case "enemy_10137_pycvol":
		// Dot: 10s, 每 0.33s 20 点伤害
		cs.OpDots[op] = &act50OpDot{Rem: 10.0, Damage: 20.0, Interval: 0.33}
	case "enemy_7010_bldrgn":
		if st.BldrgnFlyRem > 0 {
			op.applyElementDamage(elemFire, e.atk()*0.10, t)
		}
	}
}

func act50ApplyCounterReflect(e *enemy, op *operator, t float64) {
	if e == nil || e.sim == nil || op == nil {
		return
	}
	cs, ok := getCtxActState[act50CtxState](e.sim, act50ID)
	if !ok || cs.CounterBuffs == nil {
		return
	}
	cb := cs.CounterBuffs[op]
	if cb == nil || cb.Rem <= 0 {
		return
	}
	dmg := resolveDamage(op.atk()*cb.AtkScale, "PHYSICAL", 1.0, e.def(), e.res(), 0)
	e.takeTyped(dmg, "PHYSICAL", op, false)
	if op.spec.Skill != nil {
		op.sp = math.Min(op.spec.Skill.SPCost, op.sp+cb.SPGain)
	}
	act50AddRidingValue(e, cb.RideVal, e.sim, t)
}

func (act50BattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil || ctx.enemies == nil {
		return
	}
	cs, ok := getCtxActState[act50CtxState](ctx, act50ID)
	if !ok || !cs.Enabled {
		return
	}
	isBossDead := strings.HasPrefix(e.spec.EnemyID, "enemy_1573_pyczog")
	for _, other := range *ctx.enemies {
		if other == nil || other == e || !other.alive() || other.leaked || other.offMap {
			continue
		}
		ost, has := getEnemyActState[act50EnemyState](other, act50ID)
		if !has || ost.BaseKind != "enemy_10129_pycdog" {
			continue
		}
		if math.Hypot(other.position[0]-e.position[0], other.position[1]-e.position[1]) <= 2.0 {
			dur := 3.0
			if isBossDead {
				dur = 30.0
			}
			if dur > ost.DisarmedRem {
				ost.DisarmedRem = dur
			}
		}
	}
}

func (act50BattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	cs, ok := getCtxActState[act50CtxState](ctx, act50ID)
	if !ok || !cs.Enabled {
		return
	}

	// 1. 干员 DoT（熔火蜗）与反击 Buff 衰减
	for op, dot := range cs.OpDots {
		if op == nil || !op.alive() {
			delete(cs.OpDots, op)
			continue
		}
		dot.Rem -= dt
		dot.TickAcc += dt
		for dot.TickAcc >= dot.Interval {
			dot.TickAcc -= dot.Interval
			if op.alive() {
				op.takeWithMeta(dot.Damage, "MAGIC", nil, 0)
			}
		}
		if dot.Rem <= 0 {
			delete(cs.OpDots, op)
		}
	}
	for op, cb := range cs.CounterBuffs {
		if op == nil || !op.alive() {
			delete(cs.CounterBuffs, op)
			continue
		}
		cb.Rem -= dt
		if cb.Rem <= 0 {
			delete(cs.CounterBuffs, op)
		}
	}

	// 2. PY-EX-8 落雷环境（env_008_lightning_ally_enemy）
	if cs.Lightning != nil {
		act50TickLightning(ctx, cs, dt, t)
	}

	// 3. PY-P-1 预置干扰地雷（trap_012_mine）
	if len(cs.Mines) > 0 && ctx.enemies != nil {
		for _, m := range cs.Mines {
			if m.Used {
				continue
			}
			if m.ArmRem > 0 {
				m.ArmRem -= dt
				continue
			}
			triggered := false
			for _, e := range *ctx.enemies {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.spec.IsFlying {
					continue
				}
				if math.Hypot(e.position[0]-float64(m.Cell[0]), e.position[1]-float64(m.Cell[1])) <= 0.65 {
					triggered = true
					break
				}
			}
			if triggered {
				m.Used = true
				for _, e := range *ctx.enemies {
					if e == nil || !e.alive() || e.leaked || e.offMap {
						continue
					}
					if math.Hypot(e.position[0]-float64(m.Cell[0]), e.position[1]-float64(m.Cell[1])) <= 1.5 {
						e.takeTyped(2000.0, "TRUE", nil, false)
						if st, has := getEnemyActState[act50EnemyState](e, act50ID); has {
							st.MineFragileRem = math.Max(st.MineFragileRem, 15.0)
						}
					}
				}
				act50EmitEvent(ctx, t, "act50_mine_detonate", "trap_012_mine")
			}
		}
	}

	// 4. 逐敌主循环 Tick
	if ctx.enemies == nil {
		return
	}
	for _, e := range *ctx.enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		st, has := getEnemyActState[act50EnemyState](e, act50ID)
		if !has {
			continue
		}
		if st.MineFragileRem > 0 {
			st.MineFragileRem = math.Max(0, st.MineFragileRem-dt)
		}
		if st.DisarmedRem > 0 {
			st.DisarmedRem = math.Max(0, st.DisarmedRem-dt)
		}
		if st.RidingReady {
			st.RidingReadyRem -= dt
			if st.RidingReadyRem <= 0 {
				st.RidingReady = false
				st.RidingVal = 0
				e.downedTimer = 0
			}
		}
		if st.HitDownRem > 0 {
			st.HitDownRem = math.Max(0, st.HitDownRem-dt)
		}
		if st.BldrgnFlyRem > 0 {
			st.BldrgnFlyRem -= dt
			if st.BldrgnFlyRem <= 0 {
				st.BldrgnFlyRem = 0
				e.spec.IsFlying = false
				e.spec.ApplyWay = "MELEE"
			}
		}
		if st.XbsmiBloomRem > 0 {
			st.XbsmiBloomRem = math.Max(0, st.XbsmiBloomRem-dt)
		}

		switch st.BaseKind {
		case "enemy_10130_pycpok":
			curled := false
			if ctx.ops != nil {
				for _, op := range *ctx.ops {
					if op == nil || !op.alive() {
						continue
					}
					if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= 1.5 {
						curled = true
						break
					}
				}
			}
			st.CurledUp = curled

		case "enemy_10132_pyceat":
			if !st.AteBuff {
				st.EatCD -= dt
				if st.EatCD <= 0 {
					for _, other := range *ctx.enemies {
						if other == nil || other == e || !other.alive() || other.leaked || other.offMap {
							continue
						}
						if other.spec.Weight > 2 || strings.HasPrefix(other.spec.EnemyID, "enemy_1573_") {
							continue
						}
						if math.Hypot(other.position[0]-e.position[0], other.position[1]-e.position[1]) <= 0.8 {
							other.hp = 0
							st.AteBuff = true
							st.EatCD = 5.0
							act50EmitEvent(ctx, t, "act50_pyceat_devour", e.spec.Name)
							break
						}
					}
				}
			}

		case "enemy_10133_pycrol":
			if !st.RidingReady && ctx.ops != nil {
				st.CrushAcc += dt
				if st.CrushAcc >= 0.8 {
					st.CrushAcc -= 0.8
					for _, op := range *ctx.ops {
						if op == nil || !op.alive() {
							continue
						}
						if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= 0.5 {
							dmg := resolveDamage(e.atk(), "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
							op.takeWithMeta(dmg, "PHYSICAL", nil, 0)
						}
					}
				}
			}

		case "enemy_10134_pycspy":
			if !st.RidingReady && ctx.ops != nil {
				st.LassoCD -= dt
				if st.LassoCD <= 0 {
					var tgt *operator
					bestD := 3.0 + 1e-9
					for _, op := range *ctx.ops {
						if op == nil || !op.alive() {
							continue
						}
						d := math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1])
						if d <= bestD {
							bestD = d
							tgt = op
						}
					}
					if tgt != nil {
						st.LassoCD = 8.0
						dmg := resolveDamage(e.atk()*0.45, "MAGIC", 1.0, tgt.defense(), tgt.res(), tgt.dodgeVs("MAGIC"))
						tgt.takeWithMeta(dmg, "MAGIC", nil, 0)
						if !act50HasCounterStunImm(ctx, tgt) {
							tgt.applyStun(10.0)
						}
					}
				}
			}

		case "enemy_10136_pycblk":
			if !st.Spawn1Done && !st.RidingReady {
				st.Spawn1CD -= dt
				if st.Spawn1CD <= 0 {
					st.Spawn1Done = true
					ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
					for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
						cs.SealedCells[[2]int{ec[0] + d[0], ec[1] + d[1]}] = true
					}
					act50EmitEvent(ctx, t, "act50_pycblk_seal", e.spec.Name)
				}
			}

		case "enemy_10137_pycvol":
			// 周期范围伤害（10s / 1000 法术）
			st.VolRangeCD -= dt
			if st.VolRangeCD <= 0 {
				st.VolRangeCD = 10.0
				if ctx.ops != nil {
					for _, op := range *ctx.ops {
						if op == nil || !op.alive() {
							continue
						}
						if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= 3.0 {
							dmg := resolveDamage(1000.0, "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
							op.takeWithMeta(dmg, "MAGIC", nil, 0)
						}
					}
				}
			}
			// Pollute（CD=20, 3 格内最多 3 敌）
			st.VolPolluteCD -= dt
			if st.VolPolluteCD <= 0 {
				st.VolPolluteCD = 20.0
				cnt := 0
				for _, other := range *ctx.enemies {
					if cnt >= 3 {
						break
					}
					if other == nil || other == e || !other.alive() || other.leaked || other.offMap {
						continue
					}
					if math.Hypot(other.position[0]-e.position[0], other.position[1]-e.position[1]) <= 3.0 {
						if ost, ohas := getEnemyActState[act50EnemyState](other, act50ID); ohas && !ost.Polluted {
							ost.Polluted = true
							cnt++
						}
					}
				}
			}

		case "enemy_1573_pyczog":
			act50TickBossZog(ctx, e, st, dt, t)
		}
	}
}

func act50TickLightning(ctx *simCtx, cs *act50CtxState, dt, t float64) {
	lc := cs.Lightning
	if lc == nil {
		return
	}
	if cs.LightWavesRem > 0 {
		cs.LightWaveAcc -= dt
		if cs.LightWaveAcc <= 0 {
			cs.LightWavesRem--
			cs.LightWaveAcc = lc.Delay
			act50FireLightningWave(ctx, cs, lc, t)
		}
		return
	}
	cs.LightCycleRem -= dt
	if cs.LightCycleRem <= 0 {
		cs.LightCycleRem = lc.Interval
		waves := lc.Times
		if waves <= 0 {
			waves = 1
		}
		cs.LightWavesRem = waves - 1
		cs.LightWaveAcc = lc.Delay
		act50FireLightningWave(ctx, cs, lc, t)
	}
}

func act50FireLightningWave(ctx *simCtx, cs *act50CtxState, lc *act50LightningConfig, t float64) {
	type targetRef struct {
		op *operator
		en *enemy
	}
	var pool []targetRef
	if ctx.ops != nil {
		for _, op := range *ctx.ops {
			if op != nil && op.alive() {
				pool = append(pool, targetRef{op: op})
			}
		}
	}
	if ctx.enemies != nil {
		for _, e := range *ctx.enemies {
			if e != nil && e.alive() && !e.leaked && !e.offMap {
				pool = append(pool, targetRef{en: e})
			}
		}
	}
	if len(pool) == 0 {
		return
	}
	cnt := lc.Cnt
	if cnt <= 0 {
		cnt = 1
	}
	if cnt > len(pool) {
		cnt = len(pool)
	}
	for i := 0; i < cnt; i++ {
		idx := 0
		if len(pool) > 1 && cs.LightRNG != nil {
			idx = cs.LightRNG.pick(len(pool))
		}
		chosen := pool[idx]
		pool = append(pool[:idx], pool[idx+1:]...)
		if chosen.op != nil {
			chosen.op.takeWithMeta(lc.Value, "TRUE", nil, 0)
		} else if chosen.en != nil {
			chosen.en.takeTyped(lc.Value, "TRUE", nil, false)
		}
	}
	cs.LightStrikes++
	act50EmitEvent(ctx, t, "act50_lightning_strike", "env_008_lightning_ally_enemy")
}

func act50TickBossZog(ctx *simCtx, e *enemy, st *act50EnemyState, dt, t float64) {
	if st.SuperchargeInvRem > 0 {
		st.SuperchargeInvRem -= dt
		if st.SuperchargeInvRem <= 0 {
			st.SuperchargeInvRem = 0
			e.invincible = false
		}
		return
	}
	if st.SuperchargeAtkRem > 0 {
		st.SuperchargeAtkRem = math.Max(0, st.SuperchargeAtkRem-dt)
	}
	if st.Roar2AtkRem > 0 {
		st.Roar2AtkRem = math.Max(0, st.Roar2AtkRem-dt)
	}
	if st.RidingReady || st.HitDownRem > 0 {
		return
	}

	// 蓄电状态机：Normal 下每 50/70s 蓄电进入超带电
	if !st.Supercharged {
		st.ChargeCD -= dt
		if st.ChargeCD <= 0 {
			st.ChargeCD = 70.0
			st.ChargeStacks += 2
			if st.ChargeStacks >= 6 {
				act50EnterSupercharge(e, st, t)
				return
			}
		}
	}

	if ctx.ops == nil {
		return
	}

	// Roar1 (range=5, stun=5, cd=80) / Roar2 (range=15, stun=5, +20% ATK 50s, cd=80)
	st.RoarCD -= dt
	if st.RoarCD <= 0 {
		st.RoarCD = 80.0
		rad := 5.0
		if st.Supercharged {
			rad = 15.0
			st.Roar2AtkRem = 50.0
		}
		for _, op := range *ctx.ops {
			if op == nil || !op.alive() {
				continue
			}
			if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= rad {
				if !act50HasCounterStunImm(ctx, op) {
					op.applyStun(5.0)
				}
			}
		}
		act50EmitEvent(ctx, t, "act50_pyczog_roar", e.spec.Name)
	}

	// Slap1 (range=1.25, 1.5x, cd=52) / Slap2 (range=2.0, 1.0x, cd=30)
	st.SlapCD -= dt
	if st.SlapCD <= 0 {
		rad, scale, cd := 1.25, 1.5, 52.0
		if st.Supercharged {
			rad, scale, cd = 2.0, 1.0, 30.0
		}
		hit := false
		for _, op := range *ctx.ops {
			if op == nil || !op.alive() {
				continue
			}
			if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= rad {
				dmg := resolveDamage(e.atk()*scale, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
				op.takeWithMeta(dmg, "PHYSICAL", nil, 0)
				hit = true
			}
		}
		if hit {
			st.SlapCD = cd
		}
	}

	// ElectricBall1 (cd=50/L2:40) / ElectricBall2 (cd=40/L2:30): 4 格内最多 3 目标法术
	st.BallCD -= dt
	if st.BallCD <= 0 {
		cd := 50.0
		if st.Supercharged {
			cd = 40.0
			if st.BossLevel >= 2 {
				cd = 30.0
			}
		} else if st.BossLevel >= 2 {
			cd = 40.0
		}
		hits := 0
		for _, op := range *ctx.ops {
			if hits >= 3 {
				break
			}
			if op == nil || !op.alive() {
				continue
			}
			if math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1]) <= 4.0 {
				dmg := resolveDamage(e.atk(), "MAGIC", 1.0, op.defense(), op.res(), op.dodgeVs("MAGIC"))
				op.takeWithMeta(dmg, "MAGIC", nil, 0)
				hits++
			}
		}
		if hits > 0 {
			st.BallCD = cd
		}
	}

	// Rush1 (cd=45, 3.0x) / Rush2 (cd=35, 3.0x)
	st.RushCD -= dt
	if st.RushCD <= 0 {
		cd := 45.0
		if st.Supercharged {
			cd = 35.0
		}
		var tgt *operator
		bestD := 5.0 + 1e-9
		for _, op := range *ctx.ops {
			if op == nil || !op.alive() {
				continue
			}
			d := math.Hypot(op.cell[0]-e.position[0], op.cell[1]-e.position[1])
			if d <= bestD {
				bestD = d
				tgt = op
			}
		}
		if tgt != nil {
			st.RushCD = cd
			dmg := resolveDamage(e.atk()*3.0, "PHYSICAL", 1.0, tgt.defense(), tgt.res(), tgt.dodgeVs("PHYSICAL"))
			tgt.takeWithMeta(dmg, "PHYSICAL", nil, 0)
		}
	}
}
