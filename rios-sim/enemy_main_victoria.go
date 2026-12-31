package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"rios-sim/mech"
)

// enemy_main_victoria.go 实现主线维多利亚篇（第九章至第十三章：main_9..main_13）的深度机制与首领/装置运行时：
//   - Ch 13 (main_13 恶兆湍流): 杜卡雷·君主之红 (blord / blord_2), 反巫术变位炸弹 (bmbcar1/2), 血珀 (dseed), 血祭坛 (bonore/bldore), 炸弹载荷点 (outset), 城防副炮 (gunctrl)
//   - Ch 12 (main_12 惊霆无声): 侦察/费用上限系统 (sightSystem, max_cost=20..99), 平民 (wdfmr), 补给箱 (wdfarm), 密探隐匿/显形 (1314..1316/wdslm), 变形者集群 (wdslm), 过场单位 (wdncr/wdslms)
//   - Ch 11 (main_11 淬火尘霾): 最后的蒸汽骑士 (stmkgt/stmkgt2), 特雷西斯 (telex), 污染侵蚀 (trap_086_larva), 城防支援屏障 (trap_087_allady)
//   - Ch 10 (main_10 破碎日冕): 曼弗雷德 (manfri), 伦蒂尼姆城防副炮 (trap_058_gunctrl)
//   - Ch  9 (main_9  风暴瞭望): 蔓德拉 (mandra), 破碎支柱 (trap_043_dupilr), 爆破装置 (trap_045_dublst), 深池石像鬼 (dugago)

const mainVictoriaID = "main_victoria"

const blord2ID = "enemy_1547_blord_2"

type victoriaMechMarker struct{}

func (victoriaMechMarker) ID() mech.ID { return mech.ID(mainVictoriaID) }

func init() {
	mech.Register(victoriaMechMarker{})
	registerActivityMechSpecBuilder(mainVictoriaID, buildMainVictoriaMechSpec)
	registerActivityBattleHook(mainVictoriaBattleHook{})
}

// =========================================================================
// 配置与关卡匹配
// =========================================================================

type victoriaPillarSpec struct {
	Cell [2]int `json:"cell"`
	Dir  [2]int `json:"dir"` // {dx, dy}
}

type victoriaGunCtrlSpec struct {
	Cell   [2]int  `json:"cell"`
	InitSP float64 `json:"init_sp,omitempty"`
	SPCost float64 `json:"sp_cost,omitempty"`
}

type mainVictoriaConfig struct {
	HighGroundCells    [][2]int `json:"high_ground_cells,omitempty"`
	BlordAttackHPRatio float64  `json:"blord_attack_hp_ratio,omitempty"`

	Bombs        *heroBombConfig       `json:"hero_bomb,omitempty"`
	Wdslm        *wdslmConfig          `json:"wdslm,omitempty"`
	H11          *h11Config            `json:"h11_4,omitempty"`
	Enabled      bool                  `json:"enabled"`
	Chapter      int                   `json:"chapter"`
	StageCode    string                `json:"stage_code,omitempty"`
	HardMode     bool                  `json:"hard_mode,omitempty"`
	InitMaxCost  float64               `json:"init_max_cost,omitempty"`
	Altars       [][2]int              `json:"altars,omitempty"` // trap_125_bonore / trap_127_bldore
	DeviceSpawns []victoriaDeviceSpawn `json:"device_spawns,omitempty"`
	Outsets      [][2]int              `json:"outsets,omitempty"`   // trap_126_outset
	GunCtrls     []victoriaGunCtrlSpec `json:"gun_ctrls,omitempty"` // trap_058_gunctrl
	Larvas       [][2]int              `json:"larvas,omitempty"`    // trap_086_larva
	Alladies     [][2]int              `json:"alladies,omitempty"`  // trap_087_allady
	Pillars      []victoriaPillarSpec  `json:"pillars,omitempty"`   // trap_043_dupilr
	Blasters     [][2]int              `json:"blasters,omitempty"`  // trap_045_dublst
}

func matchVictoriaChapter(levelID, code string) int {
	lid := strings.ToLower(strings.TrimSpace(levelID))
	cd := strings.ToUpper(strings.TrimSpace(code))

	// 严格排除 SideStory / MiniStory / 活动关（防止 act* 误命中）
	if strings.HasPrefix(lid, "act") || strings.Contains(lid, "side") || strings.Contains(lid, "mini") || strings.HasPrefix(lid, "a00") {
		return 0
	}

	// 按 levelId 前缀匹配
	for _, item := range []struct {
		prefix string
		ch     int
	}{
		{"main_13", 13}, {"tough_13", 13}, {"easy_13", 13}, {"hard_13", 13},
		{"main_12", 12}, {"tough_12", 12}, {"easy_12", 12}, {"hard_12", 12},
		{"main_11", 11}, {"tough_11", 11}, {"easy_11", 11}, {"hard_11", 11},
		{"main_10", 10}, {"tough_10", 10}, {"easy_10", 10}, {"hard_10", 10},
		{"main_09", 9}, {"main_9-", 9}, {"main_9_", 9},
		{"tough_09", 9}, {"easy_09", 9}, {"hard_09", 9}, {"hard_9-", 9}, {"hard_9_", 9},
		{"tr_19", 9}, {"tr_20", 9}, {"tr_21", 10}, {"tr_22", 11}, {"tr_23", 12}, {"tr_24", 13},
	} {
		if strings.HasPrefix(lid, item.prefix) {
			return item.ch
		}
	}

	// 按关卡代号前缀匹配
	for _, item := range []struct {
		prefix string
		ch     int
	}{
		{"13-", 13}, {"H13-", 13}, {"S13-", 13},
		{"12-", 12}, {"H12-", 12}, {"S12-", 12},
		{"11-", 11}, {"H11-", 11}, {"S11-", 11},
		{"10-", 10}, {"H10-", 10}, {"S10-", 10},
		{"9-", 9}, {"H9-", 9}, {"S9-", 9},
		{"TR-19", 9}, {"TR-20", 9}, {"TR-21", 10}, {"TR-22", 11}, {"TR-23", 12}, {"TR-24", 13},
	} {
		if strings.HasPrefix(cd, item.prefix) {
			return item.ch
		}
	}
	return 0
}

func victoriaParseDir(raw any) [2]int {
	switch v := raw.(type) {
	case string:
		switch strings.ToUpper(strings.TrimSpace(v)) {
		case "UP", "0":
			return [2]int{0, 1}
		case "RIGHT", "1":
			return [2]int{1, 0}
		case "DOWN", "2":
			return [2]int{0, -1}
		case "LEFT", "3":
			return [2]int{-1, 0}
		}
	case float64:
		switch int(v) {
		case 0:
			return [2]int{0, 1}
		case 1:
			return [2]int{1, 0}
		case 2:
			return [2]int{0, -1}
		case 3:
			return [2]int{-1, 0}
		}
	}
	return [2]int{1, 0}
}

// Bad Blood is a talent on form 2, distinct from BloodFog.hp_ratio on form 1.
func blordAttackHPRatio(raw json.RawMessage) (float64, error) {
	if len(raw) == 0 {
		return 0, nil
	}
	var refs []struct {
		ID              string
		OverwrittenData struct {
			TalentBlackboard []struct {
				Key   string
				Value *float64
			}
		}
	}
	if err := json.Unmarshal(raw, &refs); err != nil {
		return 0, err
	}
	var ratio *float64
	for _, ref := range refs {
		if ref.ID != blord2ID {
			continue
		}
		for _, v := range ref.OverwrittenData.TalentBlackboard {
			if v.Key != "Attack.attack@hp_ratio" {
				continue
			}
			if ratio != nil || v.Value == nil || *v.Value < 0 || *v.Value > 1 {
				return 0, fmt.Errorf("%s: invalid or duplicate %s", ref.ID, v.Key)
			}
			ratio = v.Value
		}
	}
	if ratio == nil {
		return 0, nil
	}
	return *ratio, nil
}

func buildMainVictoriaMechSpec(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
	if st == nil || out == nil {
		return nil
	}
	ch := matchVictoriaChapter(st.LevelID, st.Code)
	lid := strings.ToLower(st.LevelID)
	var ratio float64
	if ch == 13 || lid == "main_14-18" || lid == "tough_14-18" {
		var err error
		ratio, err = blordAttackHPRatio(raw["enemyDbRefs"])
		if err != nil {
			return err
		}
		// Both 14-20 variants explicitly set zero. Don't enable Victoria
		// mechanics on a chapter 14 stage for a disabled threshold.
		if ch == 0 && ratio > 0 {
			ch = 14
		}
	}
	if ch == 0 {
		return nil
	}
	hard := difficulty == "FOUR_STAR" || strings.HasPrefix(lid, "tough_") || strings.HasPrefix(lid, "hard_") || strings.HasPrefix(strings.ToUpper(st.Code), "H")
	cfg := mainVictoriaConfig{
		BlordAttackHPRatio: ratio,
		Enabled:            true,
		Chapter:            ch,
		StageCode:          st.Code, HardMode: hard,
	}
	if ch == 9 || ch == 11 {
		for y, row := range st.Map.Tiles {
			for x, tile := range row {
				if strings.EqualFold(tile.Height, "HIGHLAND") {
					cfg.HighGroundCells = append(cfg.HighGroundCells, [2]int{x, y})
				}
			}
		}
	}
	if st.Code == "H11-4" {
		h11, err := buildH11Config(st, raw)
		if err != nil {
			return err
		}
		cfg.H11 = h11
	}
	if (ch == 12 || ch == 11 && cfg.H11 == nil) && len(raw["enemyDbRefs"]) > 0 {
		var refs []victoriaRef
		if err := json.Unmarshal(raw["enemyDbRefs"], &refs); err != nil {
			return err
		}
		for _, ref := range refs {
			if ref.ID != steamKnightID && ref.ID != wdslmID {
				continue
			}
			lib, err := LoadEnemyLibrary()
			if err != nil {
				return err
			}
			if ref.ID == steamKnightID {
				cfg.Bombs, err = buildHeroBombConfig(ref, lib)
			} else {
				cfg.Wdslm, err = buildWdslmConfig(st, ref, refs, lib)
			}
			if err != nil {
				return err
			}
		}
	}
	if ch == 12 {
		cfg.InitMaxCost = 20
	}
	if raw != nil && len(raw["predefines"]) > 0 {
		pre, err := parseChapterPredefines(raw["predefines"], st.Map.Height)
		if err != nil {
			return err
		}
		if ch == 13 {
			if err := cfg.loadDeviceSpawns(st, pre); err != nil {
				return err
			}
		}
		for _, tk := range pre.Tokens {
			cell := tk.Cell
			switch tk.Key {
			case "trap_125_bonore", "trap_127_bldore":
				cfg.Altars = append(cfg.Altars, cell)
			case "trap_126_outset":
				cfg.Outsets = append(cfg.Outsets, cell)
			case "trap_058_gunctrl":
				initSP := 0.0
				spCost := 120.0
				for _, bb := range tk.OverrideSkillBlackboard {
					switch strings.ToLower(bb.Key) {
					case "init_sp", "initsp":
						initSP = bb.Value
					case "sp_cost", "spcost":
						if bb.Value > 0 {
							spCost = bb.Value
						}
					}
				}
				cfg.GunCtrls = append(cfg.GunCtrls, victoriaGunCtrlSpec{
					Cell: cell, InitSP: initSP, SPCost: spCost,
				})
			case "trap_086_larva":
				cfg.Larvas = append(cfg.Larvas, cell)
			case "trap_087_allady":
				cfg.Alladies = append(cfg.Alladies, cell)
			case "trap_043_dupilr":
				cfg.Pillars = append(cfg.Pillars, victoriaPillarSpec{
					Cell: cell, Dir: victoriaParseDir(tk.Direction),
				})
			case "trap_045_dublst":
				cfg.Blasters = append(cfg.Blasters, cell)
			}
		}
	}
	// Chapter 11 branches share the H11 scheduler, including release on wave clear.
	if ch == 11 && cfg.H11 == nil && len(cfg.Larvas) > 0 && len(st.Branches) > 0 {
		h, err := buildH11Config(st, raw)
		if err != nil {
			return err
		}
		for i := range h.Branches {
			p := &h.Branches[i].Pollution
			if p.Low == 0 {
				p.Low = 50
			}
			if p.High == 0 {
				p.High = 25
			}
		}
		// The base variants do not have the H11 elite pollution overrides.
		if h.Warrior.Low == 0 {
			h.Warrior = ch11Pollution{50, 25}
		}
		if h.Tank.Low == 0 {
			h.Tank = ch11Pollution{50, 25}
		}
		cfg.H11 = h
	}
	blob, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if out.MechConfig == nil {
		out.MechConfig = map[string]json.RawMessage{}
	}
	out.Mechanisms = append(out.Mechanisms, mainVictoriaID)
	out.MechConfig[mainVictoriaID] = blob
	return nil
}

// =========================================================================
// 运行时状态结构
// =========================================================================

type victoriaAltarState struct {
	Cell       [2]int
	Alive      bool
	PulseTimer float64
}

// Device branches can start on a different tile than the device itself.
type victoriaDeviceSpawn struct {
	Cell [2]int
	Unit SpawnSpec
}

func (cfg *mainVictoriaConfig) loadDeviceSpawns(st *Stage, pre chapterPredefines) error {
	for _, tk := range pre.Tokens {
		var key, id string
		switch tk.Key {
		case "trap_125_bonore":
			key, id = "SummonSpilot.branch_id", victoriaCh13Spilot
		case "trap_126_outset":
			key, id = "branch_id", victoriaCh13Bmbcar1
		default:
			continue
		}
		for _, bb := range tk.OverrideSkillBlackboard {
			if !strings.EqualFold(bb.Key, key) || bb.ValueStr == "" {
				continue
			}
			actions := st.Branches[bb.ValueStr]
			if len(actions) == 0 || actions[0].EnemyKey != id {
				return fmt.Errorf("invalid %s branch %q", id, bb.ValueStr)
			}
			ri := actions[0].RouteIndex
			if ri < 0 || ri >= len(st.ExtraRoutes) {
				return fmt.Errorf("%s route %d out of range", bb.ValueStr, ri)
			}
			legs := st.LegsOf(st.ExtraRoutes[ri])
			sp := SpawnSpec{EnemyID: id}
			// Ursula inherits the stage-adjusted unit spec of the defeated commander.
			if id == victoriaCh13Spilot {
				data, err := json.Marshal(legsSpec(legs))
				if err != nil {
					return err
				}
				if err = json.Unmarshal(data, &sp.Legs); err != nil {
					return err
				}
			} else {
				lib, err := LoadEnemyLibrary()
				if err != nil {
					return err
				}
				stats, err := StatsForSpawn(lib, st, id, 0)
				if err != nil {
					return err
				}
				data, err := json.Marshal(unitSpecOf(viewOf(stats, id, 0, legs, nil, lib, false), 0, nil))
				if err != nil {
					return err
				}
				if err = json.Unmarshal(data, &sp); err != nil {
					return err
				}
			}
			cfg.DeviceSpawns = append(cfg.DeviceSpawns, victoriaDeviceSpawn{Cell: tk.Cell, Unit: sp})
		}
	}
	return nil
}

type victoriaOutsetState struct {
	Bomb              *SpawnSpec
	Marked, Destroyed bool
	Cell              [2]int
	SP                float64
}

type victoriaGunCtrlState struct {
	Cell   [2]int
	SP     float64
	SPCost float64
}

type victoriaPillarState struct {
	Cell    [2]int
	Dir     [2]int
	Toppled bool
}

type victoriaOpEffect struct {
	// Ch 13 BloodFog (-40 ASPD) & Blord2 Attack DoT (10s, 50->200/s)
	BloodFogRem      float64
	BloodFogHit      bool
	AttackDotEl      float64 // elapsed in [0, 10]
	AttackDotOn      bool
	AttackDotHPRatio float64

	// Ch 12 wdslm P2 halfHPSummon mark (15s later force-retreat)
	RetreatMarkAt float64
	MarkBoss      *enemy
	RetreatMarked bool

	// Ch 11 trap_087_allady 1000 Barrier for 10s
	BarrierHP  float64
	BarrierRem float64

	Ray *victoriaEnemyState
}

type victoriaCtxState struct {
	LarvaField        *h11Battle
	ForbiddenRedeploy map[string]bool
	Destroyed         map[[2]int]bool
	Cfg               mainVictoriaConfig
	Altars            []*victoriaAltarState
	Outsets           []*victoriaOutsetState
	GunCtrls          []*victoriaGunCtrlState
	Pillars           []*victoriaPillarState

	OpEffects map[*operator]*victoriaOpEffect

	// 统计与验证可观测字段
	GunCtrlFires      int
	PillarTopples     int
	OutsetActivations int
	EscortedCivilians int
	WdfarmDestroyed   int
	SyncingWdslm      bool
}

type victoriaEnemyState struct {
	Kind     string // base kind
	IsP2     bool   // e.g. blord_2, wdslm_2, stmkgt2
	Phase    int    // 1 or 2
	Reborn   bool
	RebornEl float64
	RebornDu float64

	// Ch 13 blord / blord_2
	BloodFogCD        float64
	BloodFogActive    bool
	BloodFogEl        float64
	BloodFogDur       float64
	BloodFountainOn   bool
	BloodFountainEl   float64
	BloodFountainTick float64
	BloodFogCenter    [2]float64
	BloodFountain2Cnt int
	HpAuraDisabledRem float64

	// Ch 12 sightSystem / spy / wdslm
	Unrevealed       bool
	CivilianEscorted bool
	Sight            ch12Sight
	Sigils           [][2]float64
	DetonateAt       float64
	FragmentBoss     *enemy
	HardSummoned     bool
	HalfHP1Triggered bool
	HalfHP2Triggered bool
	SyncAtkCD        float64
	SyncSummonAtkCD  float64
	IsWdslmFragment  bool

	// Ch 11 stmkgt
	Knight         *steamKnightRuntime
	BornWeak       bool
	BoostCD        float64
	BoostActive    bool
	BoostRem       float64
	BoostPermanent bool
	ZantetsuSP     int
	SlashTarget    *operator
	SlashSeq       int
	SlashRem       float64
	HeroBombing    bool
	Bomb           *steamKnightRuntime

	HeroBombNextThr float64 // P1: 0.50; P2: 0.70 -> 0.40 -> 0.10

	// Ch 10 manfri
	FunnelTarget   *operator
	FunnelStacks   int
	FunnelLastAtkT float64
	DodgeDisabled  float64
	DodgeSeq       int
	RebornShotAcc  float64
	RebornShotIdx  int

	// Ch 9 dugago
	StoneRem, StoneDEF, StoneRES float64

	// Ch 9 mandra
	StoneSkin         bool
	StoneSkinTimer    float64
	StoneSkinBrokenHP float64
	PetrifyCD         float64

	RayTarget                           *operator
	RaySeq                              int
	RayCell                             [2]int
	RayElapsed, RayNext                 float64
	RayRadius, RayDuration, RayInterval float64
	RayScale, RaySpeed, RayCooldown     float64
}

func (cs *victoriaCtxState) opEff(op *operator) *victoriaOpEffect {
	if cs.OpEffects == nil {
		cs.OpEffects = map[*operator]*victoriaOpEffect{}
	}
	ef, ok := cs.OpEffects[op]
	if !ok {
		ef = &victoriaOpEffect{}
		cs.OpEffects[op] = ef
	}
	return ef
}

func (cs *victoriaCtxState) absorbOpBarrier(op *operator, rawDmg float64) float64 {
	if op == nil || rawDmg <= 0 {
		return rawDmg
	}
	ef, ok := cs.OpEffects[op]
	if !ok || ef.BarrierHP <= 0 || ef.BarrierRem <= 0 {
		return rawDmg
	}
	if ef.BarrierHP >= rawDmg {
		ef.BarrierHP -= rawDmg
		return 0
	}
	rem := rawDmg - ef.BarrierHP
	ef.BarrierHP = 0
	return rem
}

func victoriaDist(a, b [2]float64) float64 {
	return math.Hypot(a[0]-b[0], a[1]-b[1])
}

func victoriaDistCell(a [2]float64, b [2]int) float64 {
	return math.Hypot(a[0]-float64(b[0]), a[1]-float64(b[1]))
}

func victoriaIn3x3(a, b [2]float64) bool {
	x, y := cellOf(a), cellOf(b)
	return x[0] >= y[0]-1 && x[0] <= y[0]+1 && x[1] >= y[1]-1 && x[1] <= y[1]+1
}

func victoriaSameOrCross(a, b [2]float64) bool {
	dx := math.Abs(math.Round(a[0]) - math.Round(b[0]))
	dy := math.Abs(math.Round(a[1]) - math.Round(b[1]))
	return dx+dy <= 1.01
}

func victoriaApplyOpDamage(cs *victoriaCtxState, op *operator, raw float64, dmgType string) float64 {
	if op == nil || !op.alive() || raw <= 0 {
		return 0
	}
	var dmg float64
	switch dmgType {
	case "TRUE":
		dmg = raw
	case "ARTS", "MAGIC":
		dmg = resolveDamage(raw, dmgType, 1.0, op.defense(), op.res(), op.dodgeVs(dmgType))
	default:
		dmg = resolveDamage(raw, "PHYSICAL", 1.0, op.defense(), op.res(), op.dodgeVs("PHYSICAL"))
	}
	if cs != nil {
		dmg = cs.absorbOpBarrier(op, dmg)
	}
	if dmg <= 0 {
		return 0
	}
	return op.take(dmg)
}

func victoriaHasActiveAltar(cs *victoriaCtxState) bool {
	for _, a := range cs.Altars {
		if a.Alive {
			return true
		}
	}
	return false
}

func victoriaPickTargetOp(ctx *simCtx, e *enemy, maxRange float64, highestATK bool, t float64) *operator {
	if ctx == nil || ctx.ops == nil {
		return nil
	}
	var best *operator
	bestScore := -1.0
	for _, op := range *ctx.ops {
		if op == nil || !CanEnemySelectOperator(e, op, selAbility, op.blockCamo, t) {
			continue
		}
		d := victoriaDist(e.position, op.cell)
		if maxRange > 0 && d > maxRange {
			continue
		}
		var score float64
		if highestATK {
			score = op.atk()
		} else {
			score = -d
		}
		if best == nil || score > bestScore || score == bestScore && higherEnemyPriority(op, best) {
			best = op
			bestScore = score
		}
	}
	return best
}

// HalfHPSummon prefers isolated operators, then the last deployment.
// Neighbours count even when they are not selectable as the mark itself.
func wdslmMarkTarget(ctx *simCtx, e *enemy, t float64) *operator {
	if ctx.ops == nil {
		return nil
	}
	var best *operator
	isolatedBest := false
	for _, op := range *ctx.ops {
		if op == nil || op.isSummon || !CanEnemySelectOperator(e, op, selAbility, op.blockCamo, t) {
			continue
		}
		isolated := true
		for _, other := range *ctx.ops {
			if other != nil && other != op && other.alive() && victoriaIn3x3(op.cell, other.cell) {
				isolated = false
				break
			}
		}
		if best == nil || isolated && !isolatedBest || isolated == isolatedBest && op.deploySeq > best.deploySeq {
			best, isolatedBest = op, isolated
		}
	}
	return best
}

func victoriaGrantGunCtrlSP(cs *victoriaCtxState, amount float64) {
	if cs == nil || amount <= 0 {
		return
	}
	for _, gc := range cs.GunCtrls {
		gc.SP += amount
	}
}

func victoriaCountWdslmFragments(ctx *simCtx, exclude *enemy) int {
	if ctx == nil || ctx.enemies == nil {
		return 0
	}
	cnt := 0
	for _, e := range *ctx.enemies {
		if e == nil || e == exclude || e.leaked || !e.alive() {
			continue
		}
		if st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID); ok && st.Kind == "wdslm" && st.IsWdslmFragment {
			cnt++
		}
	}
	return cnt
}

func victoriaTriggerPillarTopple(ctx *simCtx, cs *victoriaCtxState, p *victoriaPillarState, t float64) {
	if p == nil || p.Toppled {
		return
	}
	p.Toppled = true
	cs.PillarTopples++

	tile1 := [2]int{p.Cell[0] + p.Dir[0], p.Cell[1] + p.Dir[1]}
	tile2 := [2]int{p.Cell[0] + 2*p.Dir[0], p.Cell[1] + 2*p.Dir[1]}
	onTiles := func(pos [2]float64) bool {
		cx, cy := int(math.Round(pos[0])), int(math.Round(pos[1]))
		return (cx == tile1[0] && cy == tile1[1]) || (cx == tile2[0] && cy == tile2[1])
	}

	// 强制撤退范围内所有我方干员
	if ctx.ops != nil {
		for _, op := range *ctx.ops {
			if op != nil && op.alive() && onTiles(op.cell) {
				op.retreat()
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "dupilr_force_retreat", Who: op.spec.Name})
				}
			}
		}
	}

	// 对范围内所有敌人造成 12000 真实伤害 + 10s 晕眩；击破蔓德拉石盾；即死石像鬼 (enemy_1172_dugago)
	if ctx.enemies != nil {
		for _, e := range *ctx.enemies {
			if e == nil || !e.alive() || !onTiles(e.position) {
				continue
			}
			if strings.HasPrefix(e.spec.EnemyID, "enemy_1172_dugago") {
				e.invincible = false
				e.hp = 0
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "dupilr_instakill_dugago", Who: e.spec.Name})
				}
				continue
			}
			if st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID); ok && st.Kind == "mandra" && st.StoneSkin {
				st.StoneSkin = false
				st.StoneSkinTimer = 25.0
				st.StoneSkinBrokenHP = e.hp
				e.spec.IsFlying = false
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "mandra_stoneskin_broken", Who: e.spec.Name})
				}
			}
			e.takeTyped(12000, "TRUE", nil, true)
			e.applyStun(10.0)
		}
	}
	if ctx.verdict != nil {
		ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "dupilr_topple", Who: "trap_043_dupilr"})
	}
}

type mainVictoriaBattleHook struct{}

func (mainVictoriaBattleHook) ActivityID() string { return mainVictoriaID }

func (mainVictoriaBattleHook) OnBattleStart(ctx *simCtx, spec *Spec) {
	if ctx == nil || spec == nil || spec.MechConfig == nil {
		return
	}
	rawCfg, ok := spec.MechConfig[mainVictoriaID]
	if !ok || len(rawCfg) == 0 {
		return
	}
	var cfg mainVictoriaConfig
	if err := json.Unmarshal(rawCfg, &cfg); err != nil || !cfg.Enabled {
		return
	}
	cs := &victoriaCtxState{
		Cfg:       cfg,
		OpEffects: map[*operator]*victoriaOpEffect{},
	}
	// Coordinate-only specs have no release branch. Keep their units local.
	if cfg.H11 == nil && len(cfg.Larvas) > 0 && ctx.enemies != nil {
		h := &h11Battle{high: map[[2]int]bool{}}
		cs.LarvaField = h
		for _, c := range cfg.HighGroundCells {
			h.high[c] = true
		}
		pollution := ch11Pollution{50, 25}
		if cfg.HardMode {
			pollution = ch11Pollution{100, 50}
		}
		for _, c := range cfg.Larvas {
			pos := [2]float64{float64(c[0]), float64(c[1])}
			sp := SpawnSpec{EnemyID: larvaID, Name: "汲营枯枝", HP: 40000, ATK: 250, RES: 10, TauntLevel: -1, Unblockable: true, SkillAtkNoNormal: true, NotCountInTotal: true, Legs: []LegSpec{{Kind: "static", Points: [][2]float64{pos}}}}
			e := newEnemy(sp, ctx.nextEnemyIndex, pos, ctx)
			ctx.nextEnemyIndex++
			*ctx.enemies = append(*ctx.enemies, e)
			h.larvas = append(h.larvas, &h11Larva{branch: ch11Branch{Cell: c, Pollution: pollution}, unit: e})
		}
	}
	for _, c := range cfg.Altars {
		cs.Altars = append(cs.Altars, &victoriaAltarState{Cell: c, Alive: true, PulseTimer: 20.0})
	}
	for _, c := range cfg.Outsets {
		cs.Outsets = append(cs.Outsets, &victoriaOutsetState{Cell: c, SP: 0})
	}
	for i := range cfg.DeviceSpawns {
		d := &cfg.DeviceSpawns[i]
		if d.Unit.EnemyID == victoriaCh13Bmbcar1 {
			for _, out := range cs.Outsets {
				if out.Cell == d.Cell {
					out.Bomb = &d.Unit
				}
			}
		}
	}
	for _, g := range cfg.GunCtrls {
		spCost := g.SPCost
		if spCost <= 0 {
			spCost = 120.0
		}
		cs.GunCtrls = append(cs.GunCtrls, &victoriaGunCtrlState{
			Cell: g.Cell, SP: g.InitSP, SPCost: spCost,
		})
	}
	for _, p := range cfg.Pillars {
		dir := p.Dir
		if dir == ([2]int{0, 0}) {
			dir = [2]int{1, 0}
		}
		cs.Pillars = append(cs.Pillars, &victoriaPillarState{Cell: p.Cell, Dir: dir})
	}
	// Ch 12 费用上限系统
	if cfg.Chapter == 12 {
		initCap := cfg.InitMaxCost
		if initCap <= 0 {
			initCap = 20
		}
		if initCap > 99 {
			initCap = 99
		}
		spec.CostMax = initCap
	}
	setCtxActState(ctx, mainVictoriaID, cs)
}

func (mainVictoriaBattleHook) OnEnemyInit(e *enemy) {
	if e == nil || e.sim == nil {
		return
	}
	cs, ok := getCtxActState[victoriaCtxState](e.sim, mainVictoriaID)
	if !ok || !cs.Cfg.Enabled {
		return
	}
	id := e.spec.EnemyID
	if cs.Cfg.Chapter == 14 && id != blord2ID {
		return
	}
	switch {
	// ---- Ch 13 ----
	case strings.HasPrefix(id, "enemy_1547_blord"):
		isP2 := strings.HasSuffix(id, "_2")
		st := &victoriaEnemyState{
			Kind:       "blord",
			IsP2:       isP2,
			Phase:      1,
			BloodFogCD: 10.0, // init=10

		}
		if isP2 {
			st.Phase = 2
		}
		setEnemyActState(e, mainVictoriaID, st)
	case strings.HasPrefix(id, "enemy_1367_dseed"):
		setEnemyActState(e, mainVictoriaID, &victoriaEnemyState{
			Kind: "dseed",
		})

	// ---- Ch 12 ----
	case strings.HasPrefix(id, "enemy_1313_wdfmr"):
		e.spec.LifeCost = 0
		e.friendlyNeutral = true
		e.spec.Unblockable = false
		setEnemyActState(e, mainVictoriaID, &victoriaEnemyState{
			Kind: "wdfmr", Unrevealed: true,
		})
	case strings.HasPrefix(id, "trap_111_wdfarm") || strings.Contains(id, "wdfarm"):
		setEnemyActState(e, mainVictoriaID, &victoriaEnemyState{
			Kind: "wdfarm",
		})
	case strings.HasPrefix(id, "enemy_1314_") || strings.HasPrefix(id, "enemy_1315_") || strings.HasPrefix(id, "enemy_1316_"):
		e.spec.Unblockable = false
		e.invincible = true
		e.disguisedNeutral = true
		setEnemyActState(e, mainVictoriaID, &victoriaEnemyState{
			Kind:       "spy",
			Unrevealed: true,
		})
	case strings.HasPrefix(id, "enemy_1542_wdslm"):
		isFrag := id != wdslmID
		if id == wdslmID+"_4" {
			e.routePaused = true
			e.spec.LifeCost = 0
			e.spec.Unblockable = true
		}
		isP2 := strings.HasSuffix(id, "_2")
		st := &victoriaEnemyState{
			Kind:            "wdslm",
			IsP2:            isP2,
			Phase:           1,
			IsWdslmFragment: isFrag,
			SyncAtkCD:       10.0, // cd=20, init=10
			SyncSummonAtkCD: 0.0,  // cd=50, init=0
		}
		if cs.Cfg.Chapter == 12 && !isFrag {
			e.spec.Unblockable = false
			st.Unrevealed = true
			e.invincible = true
			e.disguisedNeutral = true
		}
		setEnemyActState(e, mainVictoriaID, st)
	case strings.HasPrefix(id, "enemy_1540_wdncr") || strings.HasPrefix(id, "enemy_1541_wdslms"):
		e.invincible = true
		e.spec.Unblockable = true
		e.spec.LifeCost = 0
		setEnemyActState(e, mainVictoriaID, &victoriaEnemyState{Kind: "cutscene"})

	// ---- Ch 11 ----
	case strings.HasPrefix(id, "enemy_1533_stmkgt") || strings.HasPrefix(id, "enemy_1534_stmkgt"):
		if cs.Cfg.H11 != nil && id == steamKnightID {
			setEnemyActState(e, mainVictoriaID, newSteamKnight(e, cs.Cfg.H11.Knight))
			return
		}
		// Legacy specs without enemyDbRefs use the base HeroBomb blackboard.
		cfg := heroBombConfig{Aim: [2]float64{8, 8}, BombScale: [2]float64{.50, .40}}
		if cs.Cfg.Bombs != nil {
			cfg = *cs.Cfg.Bombs
		}
		bomb := &steamKnightRuntime{cfg: steamKnightConfig{heroBombConfig: cfg, Threshold: [2]float64{.5, .3}}, originalUnblockable: e.spec.Unblockable, originalUntargetable: e.targetFree&tfUntargetable != 0, palsyImmune: e.palsy.immune}
		boostInit := 25.0
		if cs.Cfg.HardMode {
			boostInit = 40.0
		}
		setEnemyActState(e, mainVictoriaID, &victoriaEnemyState{
			Kind:     "stmkgt",
			IsP2:     strings.HasPrefix(id, "enemy_1534_stmkgt"),
			Phase:    1,
			BornWeak: true,
			BoostCD:  boostInit, Bomb: bomb,
			HeroBombNextThr: 0.50,
		})
	case strings.HasPrefix(id, "enemy_1276_telex"):
		e.invincible = true
		e.spec.Unblockable = true
		e.spec.LifeCost = 0
		setEnemyActState(e, mainVictoriaID, &victoriaEnemyState{Kind: "cutscene"})

	// ---- Ch 10 ----
	case strings.HasPrefix(id, "enemy_1528_manfri"):
		setEnemyActState(e, mainVictoriaID, &victoriaEnemyState{
			Kind:  "manfri",
			Phase: 1,
		})

	// ---- Ch 9 ----
	case id == "enemy_1172_dugago" || id == "enemy_1172_dugago_2":
		e.rebornLeft = 0
		e.spec.ApplyWay = "MELEE"
		setEnemyActState(e, mainVictoriaID, &victoriaEnemyState{Kind: "dugago", Phase: 1})
	case strings.HasPrefix(id, "enemy_1523_mandra"):
		st := &victoriaEnemyState{
			Kind: "mandra", Phase: 1, StoneSkin: true, PetrifyCD: 5,
			RayRadius: 1.5, RayDuration: 7.1, RayInterval: 1,
			RayScale: 1, RaySpeed: 0.3, RayCooldown: 15,
		}
		if e.spec.Level >= 1 {
			st.RayRadius = 1.6
		}
		if sk, ok := parseAct55SkillsFromRaw(e.spec.RawSources)["PetrifiedRay"]; ok {
			st.PetrifyCD = sk.InitCooldown
			bb := sk.Nums
			if bb["hit_interval"] > 0 {
				st.RayInterval = bb["hit_interval"]
			}
			if bb["range_radius"] > 0 {
				st.RayRadius = bb["range_radius"]
			}
			if bb["atk_scale"] > 0 {
				st.RayScale = bb["atk_scale"]
			}
			if v, ok := bb["attack_speed"]; ok && v > -1 {
				st.RaySpeed = 1 + v
			}
			if bb["mandra_ray[cd].duration"] > 0 {
				st.RayDuration = bb["mandra_ray[cd].duration"]
			}
			if bb["mandra_ray[cd].cooldown"] > 0 {
				st.RayCooldown = bb["mandra_ray[cd].cooldown"]
			}
		}
		setEnemyActState(e, mainVictoriaID, st)
	}
}

func (mainVictoriaBattleHook) OnOperatorDeploy(op *operator, ctx *simCtx, t float64) {
	if op == nil || ctx == nil {
		return
	}
	cs, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID)
	if !ok || !cs.Cfg.Enabled {
		return
	}
	// Ch 11 trap_087_allady: 若场上有预置支援屏障装置，干员部署在其附近（或全场支援）获得 1000 屏障持续 10s
	if len(cs.Cfg.Alladies) > 0 {
		for _, cell := range cs.Cfg.Alladies {
			if victoriaDistCell(op.cell, cell) <= 2.5 {
				ef := cs.opEff(op)
				ef.BarrierHP = 1000
				ef.BarrierRem = 10.0
				break
			}
		}
	}
}

func (mainVictoriaBattleHook) IsStageTrapKey(charID string) bool {
	return charID == "trap_045_dublst" || charID == "trap_087_allady" || charID == "trap_126_outset"
}

func (mainVictoriaBattleHook) DeployStageTrap(ctx *simCtx, charID string, cell [2]int) bool {
	if ctx == nil {
		return false
	}
	cs, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID)
	if !ok || !cs.Cfg.Enabled {
		return false
	}
	t := 0.0
	if ctx.time != nil {
		t = *ctx.time
	}
	switch charID {
	case "trap_045_dublst":
		// 爆破装置：立即对周围 r=1.5 敌人造成 2000 真实伤害，并推倒相邻破碎支柱
		if ctx.enemies != nil {
			for _, e := range *ctx.enemies {
				if e != nil && e.alive() && victoriaDistCell(e.position, cell) <= 1.5 {
					e.takeTyped(2000, "TRUE", nil, true)
				}
			}
		}
		for _, p := range cs.Pillars {
			if !p.Toppled && math.Hypot(float64(p.Cell[0]-cell[0]), float64(p.Cell[1]-cell[1])) <= 1.5 {
				victoriaTriggerPillarTopple(ctx, cs, p, t)
			}
		}
		return true
	case "trap_087_allady":
		// 城防支援：给予周围 r=2.5 干员 1000 屏障持续 10s
		if ctx.ops != nil {
			for _, op := range *ctx.ops {
				if op != nil && op.alive() && victoriaDistCell(op.cell, cell) <= 2.5 {
					ef := cs.opEff(op)
					ef.BarrierHP = 1000
					ef.BarrierRem = 10.0
				}
			}
		}
		return true
	case "trap_126_outset":
		cs.Outsets = append(cs.Outsets, &victoriaOutsetState{Cell: cell, SP: 40.0})
		return true
	}
	return false
}

func (mainVictoriaBattleHook) InteractiveDeviceCells(spec *Spec) [][2]int {
	var cfg mainVictoriaConfig
	if spec == nil || json.Unmarshal(spec.MechConfig[mainVictoriaID], &cfg) != nil || !cfg.Enabled {
		return nil
	}
	out := append(cfg.Outsets, cfg.Alladies...)
	for _, p := range cfg.Pillars {
		out = append(out, p.Cell)
	}
	return out
}

func (mainVictoriaBattleHook) OnDeviceSkillUse(ctx *simCtx, cell [2]int, t float64) bool {
	if ctx == nil {
		return false
	}
	cs, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID)
	if !ok || !cs.Cfg.Enabled {
		return false
	}
	// Ch 13 trap_126_outset: 手动消耗 10 DP，需要 40s SP
	for _, out := range cs.Outsets {
		if out.Cell == cell && !out.Destroyed {
			if out.SP < 40.0 || ctx.cost == nil || *ctx.cost < 10.0 {
				return true // 命中装置但条件不足
			}
			*ctx.cost -= 10.0
			out.SP = 0
			cs.OutsetActivations++
			if out.Bomb != nil && ctx.enemies != nil {
				bomb := ctx.spawnBossUnit(*out.Bomb, [2]float64{})
				getOrInitVictoriaCh13State(ensureVictoriaCh13Ctx(ctx), bomb).Payload = out
			}
			if ctx.verdict != nil {
				ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "outset_activated", Who: "trap_126_outset"})
			}
			return true
		}
	}
	// Ch 9 trap_043_dupilr: 手动推倒支柱
	for _, p := range cs.Pillars {
		if p.Cell == cell && !p.Toppled {
			victoriaTriggerPillarTopple(ctx, cs, p, t)
			return true
		}
	}
	// Ch 11 trap_087_allady: 手动触发 1000 屏障 10s
	for _, ac := range cs.Cfg.Alladies {
		if ac == cell {
			if ctx.ops != nil {
				for _, op := range *ctx.ops {
					if op != nil && op.alive() && victoriaDistCell(op.cell, cell) <= 2.5 {
						ef := cs.opEff(op)
						ef.BarrierHP = 1000
						ef.BarrierRem = 10.0
					}
				}
			}
			return true
		}
	}
	return false
}

func (mainVictoriaBattleHook) CustomEnemyMove(e *enemy, dt float64) bool {
	st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
	if !ok {
		return false
	}
	// 重生、血泉无敌或 HeroBomb 升空瞄准期间暂停寻路移动
	return st.channeling() || st.BloodFountain2Cnt > 0 || st.Reborn || st.BloodFountainOn || st.HeroBombing
}

func (mainVictoriaBattleHook) EnemyMoveSpeedMul(e *enemy) float64 {
	st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
	if !ok {
		return 1.0
	}
	switch st.Kind {
	case "stmkgt":
		if k := st.Knight; k != nil {
			switch {
			case st.BornWeak:
				return 1 + k.cfg.WeakSpeed
			case st.BoostPermanent:
				return 1 + k.cfg.RebornSpeed
			case st.BoostActive:
				return 1 + k.cfg.BoostSpeed
			}
			return 1
		}
		base := e.spec.MoveSpeed
		if base <= 0 {
			base = 0.7
		}
		if st.BornWeak {
			return math.Max(0.1, (base-0.5)/base)
		}
		if st.BoostActive || st.BoostPermanent {
			return (base + 0.3) / base
		}
	}
	return 1.0
}

func (mainVictoriaBattleHook) EnemyAspdDelta(e *enemy) float64 {
	st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
	if !ok {
		return 0
	}
	switch st.Kind {
	case "stmkgt":
		if k := st.Knight; k != nil {
			switch {
			case st.BornWeak:
				return k.cfg.WeakASPD
			case st.BoostPermanent:
				return k.cfg.RebornASPD
			case st.BoostActive:
				return k.cfg.BoostASPD
			}
			return 0
		}
		if st.BornWeak {
			return -50.0
		}
		if st.BoostActive || st.BoostPermanent {
			return 100.0
		}
	case "manfri":
		return float64(st.FunnelStacks) * 60.0
	}
	return 0
}

func (mainVictoriaBattleHook) OperatorAspdDelta(o *operator) float64 {
	if o == nil || o.sim == nil {
		return 0
	}
	cs, ok := getCtxActState[victoriaCtxState](o.sim, mainVictoriaID)
	if !ok || !cs.Cfg.Enabled {
		return 0
	}
	ef, ok := cs.OpEffects[o]
	if !ok {
		return 0
	}
	delta := 0.0
	if ef.BloodFogRem > 0 {
		delta -= 40.0
	}

	return delta
}

func (mainVictoriaBattleHook) EnemyStatDeltas(e *enemy) (atkDelta, defDelta, resDelta, weightDelta float64) {
	st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
	if !ok {
		return 0, 0, 0, 0
	}
	switch st.Kind {
	case "dugago":
		if st.StoneRem > 0 {
			return 0, st.StoneDEF, st.StoneRES, 0
		}
	case "dseed":
		// 血珀：确保 def=3000, res=90
		if e.spec.DEF < 3000 {
			defDelta = 3000 - e.spec.DEF
		}
		if e.spec.RES < 90 {
			resDelta = 90 - e.spec.RES
		}
	case "stmkgt":
		if st.Phase == 2 {
			if k := st.Knight; k != nil {
				return 0, k.cfg.DefDelta, k.cfg.ResDelta, 0
			}
			if e.sim != nil {
				if cs, ok := getCtxActState[victoriaCtxState](e.sim, mainVictoriaID); ok && cs.Cfg.HardMode {
					defDelta = -2000
				} else {
					defDelta = -1500
				}
			} else {
				defDelta = -1500
			}
			resDelta = -40
		}
	}
	return atkDelta, defDelta, resDelta, weightDelta
}

func (mainVictoriaBattleHook) EnemyCanTargetOperator(e *enemy, op *operator) bool {
	st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
	if !ok {
		return true
	}
	if st.Kind == "dugago" && st.Phase == 3 && op != nil && ch09FlyingUnit(op) {
		return false
	}
	if st.channeling() || st.Unrevealed || (st.Knight != nil && e.routePaused) {
		return false
	}
	if st.Kind == "mandra" && st.Phase == 1 {
		// 蔓德拉 P1 仅在被阻挡时近战攻击阻挡者
		return e.blockedBy == op
	}
	return true
}

func (mainVictoriaBattleHook) OnEnemyAttack(e *enemy, op *operator, ops []*operator, enemies []*enemy, verdict *Verdict, t float64) bool {
	if e == nil || op == nil || e.sim == nil {
		return false
	}
	cs, ok := getCtxActState[victoriaCtxState](e.sim, mainVictoriaID)
	if !ok || !cs.Cfg.Enabled {
		return false
	}
	st, hasSt := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
	if hasSt {
		if st.channeling() || (st.Kind == "stmkgt" && st.Knight == nil && (st.Reborn || st.HeroBombing)) {
			return true
		}
		switch st.Kind {
		case "stmkgt":
			if st.Knight != nil {
				return st.Knight.attack(e, st, op, t)
			}
			// 斩铁剑 (Zantetsuken): spCost=4 on attack -> 3-hit 125% ATK physical burst
			st.ZantetsuSP++
			if st.ZantetsuSP >= 4 {
				st.ZantetsuSP = 0
				st.SlashTarget, st.SlashSeq, st.SlashRem = op, op.deploySeq, 4.5
				return true
			}
		case "manfri":
			// Funnel_common: 连续攻击同一目标叠加 +60 ASPD (上限 5 层 = +300)
			if st.FunnelTarget == op {
				if st.FunnelStacks < 5 {
					st.FunnelStacks++
				}
			} else {
				st.FunnelTarget = op
				st.FunnelStacks = 1
			}
			st.FunnelLastAtkT = t

			if st.Phase == 1 {
				// P1: 50% ATK 法术攻击 + 城防副炮 +3 SP
				victoriaApplyOpDamage(cs, op, e.atk()*0.50, "ARTS")
				victoriaGrantGunCtrlSP(cs, 3.0)
			} else {
				// P2: 100% ATK 物理 + 同时 50% ATK 法术浮游炮 + 城防副炮 +6 SP
				victoriaApplyOpDamage(cs, op, e.atk()*1.00, "PHYSICAL")
				if op.alive() {
					victoriaApplyOpDamage(cs, op, e.atk()*0.50, "ARTS")
				}
				victoriaGrantGunCtrlSP(cs, 6.0)
			}
			return true
		case "mandra":
			if st.Phase == 1 {
				victoriaApplyOpDamage(cs, op, e.atk(), "MAGIC")
				return true
			}
		}
	}

	// Ch 11 trap_087_allady 屏障吸收普通敌方攻击
	if ef, ok := cs.OpEffects[op]; ok && ef.BarrierHP > 0 && ef.BarrierRem > 0 {
		dt := e.spec.DamageType
		if dt == "" {
			dt = "PHYSICAL"
		}
		victoriaApplyOpDamage(cs, op, e.atk(), dt)
		return true
	}
	return false
}

func (mainVictoriaBattleHook) OnEnemyAttackHit(e *enemy, op *operator, ops []*operator, verdict *Verdict, t float64) {
	if e == nil || op == nil || e.sim == nil {
		return
	}
	cs, ok := getCtxActState[victoriaCtxState](e.sim, mainVictoriaID)
	if !ok || !cs.Cfg.Enabled {
		return
	}
	st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
	if !ok {
		return
	}
	// Ch 13 blord_2: 近战法术攻击附加 10s 递增 DoT (50 -> 200/s)
	if st.Kind == "blord" && st.IsP2 {
		if cs.Cfg.BlordAttackHPRatio > 0 && !op.alive() {
			return
		}
		ef := cs.opEff(op)
		ef.AttackDotOn = true
		ef.AttackDotEl = 0
		ef.AttackDotHPRatio = 0
		if e.spec.EnemyID == blord2ID && cs.Cfg.BlordAttackHPRatio > 0 {
			ef.AttackDotHPRatio = cs.Cfg.BlordAttackHPRatio
			ef.checkBadBlood(op, t, verdict)
		}
	}
}

func (mainVictoriaBattleHook) OnOperatorExit(op *operator, reason string, ctx *simCtx, t float64) {
	cs, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID)
	if !ok {
		return
	}
	if ef := cs.OpEffects[op]; ef != nil && ef.RetreatMarked {
		cs.finishWdslmMark(ctx, op, ef, t)
	}
	if ef := cs.OpEffects[op]; ef != nil && ef.Ray != nil {
		ef.Ray.stopRay(cs, true)
	}
	if cs.Cfg.BlordAttackHPRatio == 0 {
		return
	}
	if ef := cs.OpEffects[op]; ef != nil && ef.AttackDotHPRatio > 0 {
		ef.AttackDotOn = false
		ef.AttackDotHPRatio = 0
	}
}

// Forced death is not another damage packet. Do not consume shields, roll
// dodge, or add the remaining HP to damage taken.
func (ef *victoriaOpEffect) checkBadBlood(op *operator, t float64, verdict *Verdict) {
	if !op.alive() || op.hp >= op.maxHP()*ef.AttackDotHPRatio {
		return
	}
	ef.AttackDotOn = false
	op.hp = 0
	op.deathTime = t
	op.clearBlockingTargets()
	op.removeSummonFromOnField()
	if op.wangState != nil {
		op.wangState.CleanupOnExit()
	}
	op.runExitCleanup(t, verdict)
	if op.sim != nil {
		dispatchActivityOperatorExit(op, "death", op.sim, t)
	}
	op.deathLogged = true
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{T: t, Kind: "death", Who: op.spec.Name})
	}
}

func (mainVictoriaBattleHook) FilterEnemyDamage(e *enemy, amount float64, src *operator) float64 {
	if e == nil || e.sim == nil || amount <= 0 {
		return amount
	}
	cs, ok := getCtxActState[victoriaCtxState](e.sim, mainVictoriaID)
	if !ok || !cs.Cfg.Enabled {
		return amount
	}

	st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
	if !ok {
		return amount
	}
	if st.Reborn || st.BloodFountainOn || st.HeroBombing {
		return 0
	}

	// 致命伤害拦截（转阶段 / 血泉）
	if amount >= e.hp {
		t := 0.0
		if e.sim.time != nil {
			t = *e.sim.time
		}
		switch st.Kind {
		case "dugago":
			if st.Phase == 1 {
				st.Phase = 2
				st.StoneRem, st.StoneDEF, st.StoneRES = 10, 800, 30
				bb, _ := parseAct56TalentBBFromRaw(e.spec.RawSources)
				if bb["stone.duration"] > 0 {
					st.StoneRem, st.StoneDEF, st.StoneRES = bb["stone.duration"], bb["stone.def"], bb["stone.magic_resistance"]
				}
				e.hp = e.spec.HP
				releaseEnemyBlock(e)
				return 0
			}
		case "blord":
			if !st.IsP2 && !st.BloodFountainOn {
				// P1 致命伤触发 20s 血泉无敌，每 5s 释放 800 法伤+5s 晕眩十字，结束后自毁
				st.BloodFountainOn = true
				st.BloodFountainEl = 0
				st.BloodFountainTick = 0
				e.hp = 1
				e.invincible = true
				releaseEnemyBlock(e)
				if e.sim.verdict != nil {
					e.sim.verdict.Events = append(e.sim.verdict.Events, Event{T: t, Kind: "blord_blood_fountain_start", Who: e.spec.Name})
				}
				return 0
			}
		case "wdslm":
			if st.Phase == 1 {
				// P1 第一次死亡 -> 本体与全部同构碎片同步进入 30s 重生 -> P2 (5s 无敌)
				enterReborn := func(u *enemy, ust *victoriaEnemyState) {
					ust.Phase = 2
					ust.Reborn = true
					ust.RebornEl = 0
					ust.RebornDu = 30.0
					u.hp = 1
					u.invincible = true
					releaseEnemyBlock(u)
				}
				enterReborn(e, st)
				if e.sim != nil && e.sim.enemies != nil {
					for _, other := range *e.sim.enemies {
						if other == nil || other == e || !other.alive() {
							continue
						}
						if ost, ok := getEnemyActState[victoriaEnemyState](other, mainVictoriaID); ok && ost.Kind == "wdslm" && !ost.Reborn {
							enterReborn(other, ost)
						}
					}
				}
				return 0
			}
			// P2 最终击倒：同步击倒共享生命值的全部同构碎片与本体
			if e.sim != nil && e.sim.enemies != nil {
				for _, other := range *e.sim.enemies {
					if other == nil || other == e || !other.alive() {
						continue
					}
					if ost, ok := getEnemyActState[victoriaEnemyState](other, mainVictoriaID); ok && ost.Kind == "wdslm" {
						other.hp = 0
						other.invincible = false
						releaseEnemyBlock(other)
						if other.deathTime < 0 {
							other.deathTime = t
							if e.sim.verdict != nil {
								e.sim.verdict.Kills++
								e.sim.verdict.Events = append(e.sim.verdict.Events, Event{T: t, Kind: "kill", Who: other.spec.Name})
							}
						}
					}
				}
			}
		case "stmkgt":
			if st.Phase == 1 {
				if st.Knight != nil {
					st.Knight.rebirth(e, st, t)
					return 0
				}
				st.SlashTarget = nil
				// P1 -> P2: 8s 重生 (100% HP) + 15s 无敌 + 永久 Boost + DEF-1500/2000, RES-40
				st.Phase = 2
				st.Reborn = true
				st.RebornEl = 0
				st.RebornDu = 8.0
				e.hp = 1
				e.invincible = true
				releaseEnemyBlock(e)
				return 0
			}
		case "manfri":
			if st.Phase == 1 {
				// P1 -> P2: 20s 重生 (每 0.8s 30% ATK 法伤 + 副炮 +6 SP) -> 5s 无敌
				st.Phase = 2
				st.Reborn = true
				st.RebornEl = 0
				st.RebornDu = 20.0
				st.RebornShotAcc = 0
				e.hp = 1
				e.invincible = true
				releaseEnemyBlock(e)
				return 0
			}
		case "mandra":
			if st.Phase == 1 {
				st.stopRay(cs, false)
				// P1 -> P2: 5s 重生 -> 3s 无敌 + 恢复石盾 + 浮空
				st.Phase = 2
				st.Reborn = true
				st.RebornEl = 0
				st.RebornDu = 5.0
				e.hp = 1
				e.invincible = true
				releaseEnemyBlock(e)
				return 0
			}
		}
	}
	return amount
}

func (mainVictoriaBattleHook) FilterEnemyDamageTyped(e *enemy, amount float64, dmgType string, src *operator) float64 {
	if e == nil || e.sim == nil || amount <= 0 {
		return amount
	}
	cs, hasCtx := getCtxActState[victoriaCtxState](e.sim, mainVictoriaID)
	st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
	if !ok {
		return amount
	}
	if st.Reborn || st.BloodFountainOn || st.HeroBombing {
		return 0
	}
	// Ch 11 stmkgt Boost 30% DR
	if st.Kind == "stmkgt" && (st.BoostActive || st.BoostPermanent) {
		resistance := 0.30
		if k := st.Knight; k != nil {
			resistance = k.cfg.BoostResistance
			if st.BoostPermanent {
				resistance = k.cfg.RebornResistance
			}
		}
		amount *= 1 - resistance
	}

	if !isPhysOrArtsDamage(dmgType) {
		return amount
	}

	switch st.Kind {
	case "blord":
		if hasCtx && cs.Cfg.Chapter == 13 && e.spec.EnemyID == blord2ID && st.HpAuraDisabledRem <= 0 {
			amount *= math.Max(0, 1-math.Max(0.9, e.spec.DmgResRatio))
		}
	case "wdslm":
		// 同步减伤：每个活跃碎片提供 20% 物理/法术减伤（加算）
		frags := victoriaCountWdslmFragments(e.sim, e)
		if frags > 0 {
			dr := math.Min(0.80, float64(frags)*0.20)
			amount *= (1.0 - dr)
		}
	case "manfri":
		// Shield: 80% 物理与法术闪避（被城防副炮命中后关闭 30s by default）
		if st.DodgeDisabled <= 0 {
			st.DodgeSeq++
			// 确定性 80% 闪避周期（每 5 次命中 1 次、闪避 4 次）
			if st.DodgeSeq%5 != 0 {
				return 0
			}
		}
	case "mandra":
		// StoneSkin: 60% (Lv1 65%) 物理/法术减伤
		if st.StoneSkin {
			dr := 0.60
			if hasCtx && cs.Cfg.HardMode {
				dr = 0.65
			}
			amount *= (1.0 - dr)
		}
	}
	return amount
}

func (mainVictoriaBattleHook) OnEnemyDamagedTyped(e *enemy, dealt float64, dmgType string, src *operator, t float64) {
	if e == nil || e.sim == nil || dealt <= 0 {
		return
	}
	cs, ok := getCtxActState[victoriaCtxState](e.sim, mainVictoriaID)
	if !ok || !cs.Cfg.Enabled {
		return
	}
	st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
	if !ok {
		return
	}

	switch st.Kind {
	case "wdslm":
		// 同步生命值：将本次扣血同步给所有其他活跃的变形者集群单位
		if !cs.SyncingWdslm && e.sim.enemies != nil {
			cs.SyncingWdslm = true
			for _, other := range *e.sim.enemies {
				if other == nil || other == e || other.leaked || !other.alive() {
					continue
				}
				if ost, ok := getEnemyActState[victoriaEnemyState](other, mainVictoriaID); ok && ost.Kind == "wdslm" && !ost.Reborn {
					other.hp = math.Max(1, other.hp-dealt)
				}
			}
			cs.SyncingWdslm = false
		}
		if !st.IsWdslmFragment {
			cs.wdslmThreshold(e, st, t)
		} else if e.sim.enemies != nil {
			for _, boss := range *e.sim.enemies {
				if boss != nil && boss.spec.EnemyID == wdslmID && !boss.leaked {
					if bs, ok := getEnemyActState[victoriaEnemyState](boss, mainVictoriaID); ok {
						cs.wdslmThreshold(boss, bs, t)
					}
				}
			}
		}

	case "stmkgt":
		// HeroBomb: P1 每损失 50% HP；P2 每损失 30% HP (70%, 40%, 10%)
		if e.alive() && !e.leaked && !st.HeroBombing && !st.Reborn && e.spec.HP > 0 && st.HeroBombNextThr > 0 && e.hp <= e.spec.HP*st.HeroBombNextThr {
			if st.Knight != nil {
				st.Knight.ascend(e, st, t)
				return
			}
			st.SlashTarget = nil
			st.Bomb.ascend(e, st, t)
		}

	case "mandra":
		// 石盾破碎后若累计损失 40% (Lv1 35%) 最大生命值则立刻恢复石盾
		if !st.StoneSkin && e.spec.HP > 0 {
			thr := 0.40
			if cs.Cfg.HardMode {
				thr = 0.35
			}
			if st.StoneSkinBrokenHP-e.hp >= e.spec.HP*thr {
				st.StoneSkin = true
				st.StoneSkinTimer = 0
				if st.Phase == 2 {
					e.spec.IsFlying = true
				}
				if e.sim.verdict != nil {
					e.sim.verdict.Events = append(e.sim.verdict.Events, Event{T: t, Kind: "mandra_stoneskin_restored", Who: e.spec.Name})
				}
			}
		}
	}
}

func (mainVictoriaBattleHook) OnEnemyDeath(e *enemy, ctx *simCtx, life *int, t float64) {
	if e == nil || ctx == nil {
		return
	}
	cs, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID)
	if !ok || !cs.Cfg.Enabled {
		return
	}
	st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
	if !ok {
		return
	}
	st.stopRay(cs, false)
	st.SlashTarget = nil
	switch st.Kind {
	case "wdfarm":
		// Ch 12 摧毁 trap_111_wdfarm: +5 max DP (capped at 99) & +5 DP
		cs.WdfarmDestroyed++
		if ctx.spec != nil {
			ctx.spec.CostMax = math.Min(99, ctx.spec.CostMax+5)
		}
		if ctx.cost != nil && ctx.spec != nil {
			*ctx.cost = math.Min(ctx.spec.CostMax, *ctx.cost+5)
		}
		if ctx.verdict != nil {
			ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "wdfarm_destroyed", Who: e.spec.Name})
		}
	}
}

func (mainVictoriaBattleHook) TickEnemies(ctx *simCtx, dt, t float64) {
	if ctx == nil || dt <= 0 {
		return
	}
	cs, ok := getCtxActState[victoriaCtxState](ctx, mainVictoriaID)
	if !ok || !cs.Cfg.Enabled {
		return
	}

	// ---- 1. 干员身上的持续效果结算 ----
	tickEffect := func(op *operator, ef *victoriaOpEffect) {
		if ef == nil || op == nil || !op.alive() {
			return
		}
		ef.BloodFogHit = false
		if ef.BloodFogRem > 0 {
			ef.BloodFogRem = math.Max(0, ef.BloodFogRem-dt)
		}

		if ef.BarrierRem > 0 {
			ef.BarrierRem -= dt
			if ef.BarrierRem <= 0 {
				ef.BarrierRem = 0
				ef.BarrierHP = 0
			}
		}
		// Ch 13 blord_2 Attack DoT: 10s 内从 50 -> 200/s 递增法术伤害
		if ef.AttackDotOn {
			ef.AttackDotEl += dt
			ratio := math.Min(1.0, ef.AttackDotEl/10.0)
			dps := 50.0 + 150.0*ratio
			victoriaApplyOpDamage(cs, op, dps*dt, "ARTS")
			if ef.AttackDotHPRatio > 0 {
				ef.checkBadBlood(op, t, ctx.verdict)
			}
			if ef.AttackDotEl >= 10.0 {
				ef.AttackDotOn = false
			}
		}
		// Ch 12 wdslm P2 15s 后强制撤退
		if ef.RetreatMarked && t+1e-9 >= ef.RetreatMarkAt {
			op.retreat()
			steamEvent(ctx, t, "wdslm_force_retreat", op.spec.Name)
		}
	}
	if (cs.Cfg.BlordAttackHPRatio > 0 || cs.Cfg.Chapter == 12) && ctx.ops != nil {
		// Simultaneous executions and exit hooks must follow deployment order.
		for _, op := range *ctx.ops {
			tickEffect(op, cs.OpEffects[op])
		}
	} else {
		for op, ef := range cs.OpEffects {
			tickEffect(op, ef)
		}
	}

	// ---- 2. 地图装置周期结算 ----
	// Ch 13 血祭坛 (bonore/bldore) 20s 脉冲
	for _, a := range cs.Altars {
		if !a.Alive {
			continue
		}
		a.PulseTimer -= dt
		if a.PulseTimer <= 0 {
			a.PulseTimer += 20.0
			if ctx.verdict != nil {
				ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "altar_pulse", Who: "trap_125_bonore"})
			}
		}
	}
	// Ch 13 trap_126_outset 40s SP 自动充能
	for _, out := range cs.Outsets {
		if !out.Destroyed && out.SP < 40.0 {
			out.SP = math.Min(40.0, out.SP+dt)
		}
	}
	// Ch 11 trap_086_larva 污染侵蚀 (近战 50/s、远程 25/s 真实伤害，突袭/磨难翻倍)
	if ctx.h11 != nil {
		ctx.h11.tickLarvas(ctx, dt, t)
	} else if h := cs.LarvaField; h != nil && ctx.ops != nil {
		h.tickLarvas(ctx, dt, t)
		for _, op := range *ctx.ops {
			if op == nil || !op.alive() {
				continue
			}
			dmg, high := h.larvaExposure(op.cell, dt)
			if h.high[mrOpCell(op)] || len(h.high) == 0 && op.spec.BlockCnt <= 0 {
				dmg = high
			}
			if dmg > 0 {
				victoriaApplyOpDamage(cs, op, dmg, "TRUE")
			}
		}
	}
	// Ch 10 & Ch 13 伦蒂尼姆城防副炮 (trap_058_gunctrl)
	for _, gc := range cs.GunCtrls {
		gc.SP += dt
		if gc.SP >= gc.SPCost {
			gc.SP -= gc.SPCost
			// 选择当前阻挡数最高的在场干员
			var target *operator
			bestBlock := -1
			if ctx.ops != nil {
				for _, op := range *ctx.ops {
					if op == nil || !op.alive() {
						continue
					}
					blk := op.spec.BlockCnt + op.allyBlockBonus
					if target == nil || blk > bestBlock || (blk == bestBlock && op.slot > target.slot) {
						target = op
						bestBlock = blk
					}
				}
			}
			if target != nil {
				cs.GunCtrlFires++
				center := target.cell
				const splashR = 1.5
				// 对范围内所有我方与敌方单位造成 3000 真实伤害
				if ctx.ops != nil {
					for _, op := range *ctx.ops {
						if op != nil && op.alive() && victoriaDist(op.cell, center) <= splashR {
							victoriaApplyOpDamage(cs, op, 3000, "TRUE")
						}
					}
				}
				if ctx.enemies != nil {
					for _, e := range *ctx.enemies {
						if e != nil && e.alive() && victoriaDist(e.position, center) <= splashR {
							if est, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID); ok && est.Kind == "manfri" {
								est.DodgeDisabled = e.spec.ManfredDisableDuration
								if est.DodgeDisabled <= 0 {
									est.DodgeDisabled = 30
								}
								e.applyStun(8.0)
								if ctx.verdict != nil {
									ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "manfri_gunctrl_break", Who: e.spec.Name})
								}
							}
							e.takeTyped(3000, "TRUE", nil, true)
						}
					}
				}
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "gunctrl_fire", Who: target.spec.Name})
				}
			}
		}
	}

	// ---- 3. 敌人个体机制推进 ----
	aura := cs.Cfg.Chapter == 12 && ch12InstigatorActive(ctx)
	if ctx.enemies == nil {
		return
	}
	for _, e := range *ctx.enemies {
		if e == nil {
			continue
		}
		st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID)
		if !ok {
			continue
		}

		if st.Unrevealed && e.alive() && !e.leaked && !e.offMap {
			st.detect(ctx, e, aura, dt, t)
		}
		// Ch 12 平民护送
		if st.Kind == "wdfmr" {
			if !st.Unrevealed && e.alive() && (e.leaked || len(e.spec.Legs) > 0 && e.reachedEnd()) && !st.CivilianEscorted {
				st.CivilianEscorted = true
				cs.EscortedCivilians++
				if ctx.spec != nil {
					bonus := 2.0
					if e.spec.EnemyID == "enemy_1313_wdfmr_2" {
						bonus = 5
					}
					ctx.spec.CostMax = math.Min(99, ctx.spec.CostMax+bonus)
				}
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "wdfmr_escorted", Who: e.spec.Name})
				}
			}
			continue
		}

		if !e.alive() {
			continue
		}

		switch st.Kind {
		case "blord":
			tickVictoriaBlord(ctx, cs, e, st, dt, t)
		case "dseed":
			// 无祭坛时每秒流失 10% 最大生命值
			if !victoriaHasActiveAltar(cs) && e.spec.HP > 0 {
				e.hp = math.Max(0, e.hp-e.spec.HP*0.10*dt)
			}
		case "wdslm":
			if !e.leaked && !e.offMap {
				tickVictoriaWdslm(ctx, cs, e, st, dt, t)
			}
		case "dugago":
			if st.StoneRem > 0 {
				st.StoneRem -= dt
				if st.StoneRem <= 1e-9 {
					st.StoneRem, st.Phase = 0, 3
					releaseEnemyBlock(e)
					e.spec.IsFlying, e.spec.Unblockable = true, true
					e.spec.ApplyWay, e.spec.DamageType, e.spec.AttackRange = "RANGED", "MAGIC", 1.6
				}
			}
		case "stmkgt":
			tickVictoriaStmkgt(ctx, cs, e, st, dt, t)
		case "manfri":
			tickVictoriaManfri(ctx, cs, e, st, dt, t)
		case "mandra":
			tickVictoriaMandra(ctx, cs, e, st, dt, t)
		}
	}
}

func startBloodFountain2(st *victoriaEnemyState, out *victoriaOutsetState) {
	if out == nil || out.Destroyed || st.BloodFountain2Cnt > 0 {
		return
	}
	out.Marked = true
	st.BloodFountain2Cnt = 2
	st.BloodFountainEl, st.BloodFountainTick = 0, 0
}

func convertFogAmber(ctx *simCtx, center [2]float64, t float64) {
	if ctx.enemies == nil {
		return
	}
	for _, a := range *ctx.enemies {
		if a == nil || !a.alive() || a.offMap || a.leaked || !isVictoriaCh13Dseed(a.spec.EnemyID) || victoriaDist(a.position, center) > 1.7+1e-9 {
			continue
		}
		releaseEnemyBlock(a)
		a.spec.LifeCost = 0
		a.hp = 0
		cs := ensureVictoriaCh13Ctx(ctx)
		cs.PendingSpawns = append(cs.PendingSpawns, victoriaCh13PendingSpawn{Due: t + 1, EnemyID: victoriaCh13Dfello, Parent: a, Pos: a.position})
	}
}

func tickVictoriaBlord(ctx *simCtx, cs *victoriaCtxState, e *enemy, st *victoriaEnemyState, dt, t float64) {
	// P1 血泉无敌阶段 (20s, 每 5s 800 法伤 + 5s 晕眩十字, 结束后自毁)
	if st.BloodFountainOn {
		if st.BloodFogActive {
			tickVictoriaFog(ctx, cs, e, st, dt, t)
		}
		st.BloodFountainEl += dt
		st.BloodFountainTick += dt
		if st.BloodFountainTick >= 5.0 {
			st.BloodFountainTick -= 5.0
			if target := victoriaPickTargetOp(ctx, e, 0, false, t); target != nil && ctx.ops != nil {
				for _, op := range *ctx.ops {
					if op != nil && op.alive() && victoriaSameOrCross(op.cell, target.cell) {
						victoriaApplyOpDamage(cs, op, 800, "ARTS")
						op.applyStun(5.0)
					}
				}
			}
		}
		if st.BloodFountainEl >= 20.0 {
			st.BloodFountainOn = false
			e.invincible = false
			e.hp = 0
		}
		return
	}

	// P2 HpAura 禁用倒计时 + 300 HP/s 回复光环 (r=1.7)
	if st.IsP2 {
		if st.HpAuraDisabledRem > 0 {
			st.HpAuraDisabledRem = math.Max(0, st.HpAuraDisabledRem-dt)
		} else if ctx.enemies != nil {
			for _, other := range *ctx.enemies {
				if other == nil || other == e || !other.alive() {
					continue
				}
				if !other.offMap && !other.leaked && victoriaDist(e.position, other.position) <= 1.7+1e-9 {
					other.hp = math.Min(other.spec.HP, other.hp+300.0*dt)
				}
			}
		}
		// P2 BloodFountain2: 10s, 2x 50% ATK 法伤 + 5s 晕眩
		if st.BloodFountain2Cnt == 0 {
			for _, out := range cs.Outsets {
				if !out.Destroyed && victoriaDistCell(e.position, out.Cell) <= 2+1e-9 {
					startBloodFountain2(st, out)
					break
				}
			}
		} else {
			st.BloodFountainEl += dt
			if st.BloodFountainEl >= 7-1e-9 {
				for _, out := range cs.Outsets {
					if out.Marked {
						out.Destroyed, out.Marked = true, false
					}
				}
			}
			st.BloodFountainTick += dt
			for st.BloodFountain2Cnt > 0 && st.BloodFountainTick >= 5-1e-9 {
				st.BloodFountainTick -= 5.0
				st.BloodFountain2Cnt--
				if target := victoriaPickTargetOp(ctx, e, 0, false, t); target != nil && ctx.ops != nil {
					for _, op := range *ctx.ops {
						if op != nil && op.alive() && victoriaSameOrCross(op.cell, target.cell) {
							victoriaApplyOpDamage(cs, op, e.atk()*0.50, "ARTS")
							op.applyStun(5.0)
						}
					}
				}
			}
		}
	}

	tickVictoriaFog(ctx, cs, e, st, dt, t)
}

func tickVictoriaFog(ctx *simCtx, cs *victoriaCtxState, e *enemy, st *victoriaEnemyState, dt, t float64) {
	// BloodFog (P1: cd=25/init=10, dur=10s; P2: cd=30/init=10, dur=15s)
	if st.BloodFogActive {
		center := e.position
		if !st.IsP2 {
			center = st.BloodFogCenter
			convertFogAmber(ctx, center, t)
		}
		dur := st.BloodFogDur
		dt = math.Min(dt, dur-st.BloodFogEl)
		st.BloodFogEl += dt
		ratio := math.Min(1.0, st.BloodFogEl/dur)
		dps := 50.0 + 150.0*ratio
		if ctx.ops != nil {
			for _, op := range *ctx.ops {
				if op != nil && op.alive() && victoriaDist(center, op.cell) <= 1.7+1e-9 {
					ef := cs.opEff(op)
					if ef.BloodFogHit {
						continue
					}
					ef.BloodFogHit = true
					ef.BloodFogRem = math.Max(0, math.Min(dt, dur-st.BloodFogEl))
					victoriaApplyOpDamage(cs, op, dps*dt, "ARTS")
				}
			}
		}
		if st.BloodFogEl >= dur-1e-9 {
			st.BloodFogActive = false
			if st.IsP2 {
				st.BloodFogCD = 30.0
			} else {
				st.BloodFogCD = 25.0
			}
		}
	} else {
		st.BloodFogCD -= dt
		if st.BloodFogCD <= 1e-9 {
			if !st.IsP2 {
				target := victoriaPickTargetOp(ctx, e, 0, false, t)
				if target == nil {
					return
				}
				st.BloodFogCenter = [2]float64{math.Round(target.cell[0]), math.Round(target.cell[1])}
				convertFogAmber(ctx, st.BloodFogCenter, t)
			}
			st.BloodFogActive = true
			st.BloodFogEl = 0
			if st.IsP2 {
				st.BloodFogDur = 15.0
			} else {
				st.BloodFogDur = 10.0
			}
		}
	}
}

func tickVictoriaWdslm(ctx *simCtx, cs *victoriaCtxState, e *enemy, st *victoriaEnemyState, dt, t float64) {
	if e.spec.EnemyID == wdslmID+"_4" {
		if t+1e-9 >= e.spec.Time+2 {
			boss := st.FragmentBoss
			if boss == nil {
				boss = e
			}
			cs.spawnWdslm(ctx, boss, wdslmID+"_3", nil, t)
			releaseEnemyBlock(e)
			e.hp = 0
			e.costAwarded = true
			e.deathTime = t
		}
		return
	}
	if st.Reborn {
		st.RebornEl += dt
		// 重生期间每秒在 r=1.75 造成 100 (Lv1 150) 法术 DoT
		dps := 100.0
		if cs.Cfg.HardMode {
			dps = 150.0
		}
		if ctx.ops != nil {
			for _, op := range *ctx.ops {
				if op != nil && op.alive() && victoriaDist(e.position, op.cell) <= 1.75 {
					victoriaApplyOpDamage(cs, op, dps*dt, "ARTS")
				}
			}
		}
		if st.RebornEl >= st.RebornDu {
			st.Reborn = false
			e.invincible = false
			e.hp = e.spec.HP
			e.invincibleUntil = math.Max(e.invincibleUntil, t+5.0)
			if ctx.verdict != nil {
				ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "wdslm_p2_enter", Who: e.spec.Name})
			}
		}
		return
	}
	if st.Unrevealed {
		return
	}

	// syncAttackP1 / P2 (cd=20/init=10): 100% ATK 物理 (wdslm_2 为 150%)
	st.SyncAtkCD -= dt
	if st.SyncAtkCD <= 0 {
		st.SyncAtkCD = 20.0
		if ctx.ops != nil {
			targets := chapterTargets(e, *ctx.ops, 0, t)
			if len(targets) > 0 {
				target := targets[0]
				scale := 1.0
				if st.IsP2 {
					scale = 1.5
				}
				victoriaApplyOpDamage(cs, target, e.atk()*scale, "PHYSICAL")
			}
		}
	}

	if st.Phase == 2 && !st.IsWdslmFragment {
		cs.tickSigils(ctx, e, st, dt, t)
	}
}

// H11-4 has no wave timeout. The knight stops holding the wave on its first defeat.
func steamWaveCleared(enemies []*enemy) bool {
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.spec.EnemyID == larvaID || e.spec.EnemyID == victoriaCh11Nhapos {
			continue
		}
		if st, ok := getEnemyActState[victoriaEnemyState](e, mainVictoriaID); ok && st.Kind == "stmkgt" && st.Phase == 2 {
			continue
		}
		return false
	}
	return true
}

func tickVictoriaStmkgt(ctx *simCtx, cs *victoriaCtxState, e *enemy, st *victoriaEnemyState, dt, t float64) {
	if st.Knight != nil {
		st.Knight.tick(ctx, e, st, t)
		return
	}
	if op := st.SlashTarget; op != nil {
		st.SlashRem -= dt
		if !e.alive() || st.Reborn || st.HeroBombing || !op.alive() || op.deploySeq != st.SlashSeq {
			st.SlashTarget = nil
		} else if st.SlashRem <= 1e-9 {
			st.SlashTarget = nil
			for i := 0; i < 3 && op.alive(); i++ {
				victoriaApplyOpDamage(cs, op, e.atk()*1.25, "PHYSICAL")
			}
			steamEvent(ctx, t, "stmkgt_zantetsuken", e.spec.Name)
		}
	}
	// P1 -> P2 重生 (8s)
	if st.Reborn {
		st.RebornEl += dt
		if st.RebornEl >= st.RebornDu {
			st.Reborn = false
			e.invincible = false
			e.hp = e.spec.HP
			e.invincibleUntil = math.Max(e.invincibleUntil, t+15.0)
			st.BornWeak = false
			st.BoostPermanent = true
			st.BoostActive = true
			// P2 入场立刻触发 HeroBomb，后续每损失 30% HP (70%, 40%, 10%)
			steamEvent(ctx, t, "stmkgt_p2_enter", e.spec.Name)
			st.Bomb.ascend(e, st, t)
		}
		return
	}

	// HeroBomb 升空瞄准 8s -> 3x3 轰炸（至多 8 击，P1 50% / P2 40% ATK 法伤）
	if st.HeroBombing {
		st.Bomb.tickBomb(ctx, e, st, t)
		return
	}

	// P1 Boost (cd=45/init=25, Lv1 40/40): 持续 15s，结束后自晕 5s
	if !st.BoostPermanent {
		if st.BoostActive {
			st.BoostRem -= dt
			if st.BoostRem <= 0 {
				st.BoostActive = false
				e.applyStun(5.0)
				if cs.Cfg.HardMode {
					st.BoostCD = 40.0
				} else {
					st.BoostCD = 45.0
				}
			}
		} else {
			st.BoostCD -= dt
			if st.BoostCD <= 0 {
				st.BornWeak = false
				st.BoostActive = true
				st.BoostRem = 15.0
				if ctx.verdict != nil {
					ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "stmkgt_boost", Who: e.spec.Name})
				}
			}
		}
	}
}

func tickVictoriaManfri(ctx *simCtx, cs *victoriaCtxState, e *enemy, st *victoriaEnemyState, dt, t float64) {
	if st.DodgeDisabled > 0 {
		st.DodgeDisabled = math.Max(0, st.DodgeDisabled-dt)
	}
	// Funnel_common: 6s 未攻击则清空叠层
	if st.FunnelStacks > 0 && t-st.FunnelLastAtkT >= 6.0 {
		st.FunnelStacks = 0
		st.FunnelTarget = nil
	}
	// Reborn (20s): 每 0.8s 向 1 名在场干员发射 30% ATK 法术伤害，并给城防副炮 +6 SP；结束时 5s 无敌
	if st.Reborn {
		st.RebornEl += dt
		st.RebornShotAcc += dt
		if st.RebornShotAcc >= 0.8 {
			st.RebornShotAcc -= 0.8
			if ctx.ops != nil && len(*ctx.ops) > 0 {
				var aliveOps []*operator
				for _, op := range *ctx.ops {
					if op != nil && op.alive() {
						aliveOps = append(aliveOps, op)
					}
				}
				if len(aliveOps) > 0 {
					target := aliveOps[st.RebornShotIdx%len(aliveOps)]
					st.RebornShotIdx++
					victoriaApplyOpDamage(cs, target, e.atk()*0.30, "ARTS")
				}
			}
			victoriaGrantGunCtrlSP(cs, 6.0)
		}
		if st.RebornEl >= st.RebornDu {
			st.Reborn = false
			e.invincible = false
			e.hp = e.spec.HP
			e.invincibleUntil = math.Max(e.invincibleUntil, t+5.0)
			if ctx.verdict != nil {
				ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "manfri_p2_enter", Who: e.spec.Name})
			}
		}
	}
}

func tickVictoriaMandra(ctx *simCtx, cs *victoriaCtxState, e *enemy, st *victoriaEnemyState, dt, t float64) {
	// P1 -> P2 重生 (5s)
	if st.Reborn {
		st.RebornEl += dt
		if st.RebornEl >= st.RebornDu {
			st.Reborn = false
			e.invincible = false
			e.hp = e.spec.HP
			e.invincibleUntil = math.Max(e.invincibleUntil, t+3.0)
			st.StoneSkin = true
			st.StoneSkinTimer = 0
			e.spec.IsFlying = true
			if ctx.verdict != nil {
				ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "mandra_p2_enter", Who: e.spec.Name})
			}
		}
		return
	}

	// 石盾破碎 25s 后自动恢复
	if !st.StoneSkin && st.StoneSkinTimer > 0 {
		st.StoneSkinTimer -= dt
		if st.StoneSkinTimer <= 0 {
			st.StoneSkin = true
			if st.Phase == 2 {
				e.spec.IsFlying = true
			}
			if ctx.verdict != nil {
				ctx.verdict.Events = append(ctx.verdict.Events, Event{T: t, Kind: "mandra_stoneskin_restored", Who: e.spec.Name})
			}
		}
	}

	// P2 石盾生效时浮空并每秒在 r=1.7 造成 30% ATK 法术脉冲
	if st.Phase == 2 && st.StoneSkin {
		e.spec.IsFlying = true
		if ctx.ops != nil {
			for _, op := range *ctx.ops {
				if op != nil && op.alive() && victoriaDist(e.position, op.cell) <= 1.7 {
					victoriaApplyOpDamage(cs, op, e.atk()*0.30*dt, "MAGIC")
				}
			}
		}
	}

	st.PetrifyCD -= dt
	if st.RayTarget == nil && st.PetrifyCD <= 1e-9 {
		target := victoriaPickTargetOp(ctx, e, st.RayRadius, true, t)
		if target == nil {
			return
		}
		st.PetrifyCD = st.RayCooldown
		st.RayTarget, st.RaySeq, st.RayCell = target, target.deploySeq, mrOpCell(target)
		st.RayElapsed, st.RayNext = 0, st.RayInterval
		cs.opEff(target).Ray = st
		steamEvent(ctx, t, "mandra_petrified_ray", target.spec.Name)
		return
	}
	if target := st.RayTarget; target != nil {
		if !target.alive() || target.deploySeq != st.RaySeq {
			st.stopRay(cs, true)
			return
		}
		st.RayElapsed += dt
		for st.RayNext <= math.Min(st.RayElapsed, st.RayDuration)+1e-9 {
			st.RayNext += st.RayInterval
			victoriaApplyOpDamage(cs, target, e.atk()*st.RayScale, "MAGIC")
			if !target.alive() {
				st.stopRay(cs, true)
				return
			}
		}
		if st.RayElapsed >= st.RayDuration-1e-9 {
			st.stopRay(cs, false)
		}
	}
}

func (st *victoriaEnemyState) channeling() bool {
	return len(st.Sigils) > 0 || st.StoneRem > 0 || st.SlashTarget != nil || st.RayTarget != nil
}

func (st *victoriaEnemyState) stopRay(cs *victoriaCtxState, destroy bool) {
	if st.RayTarget == nil {
		return
	}
	if destroy {
		if cs.Destroyed == nil {
			cs.Destroyed = map[[2]int]bool{}
		}
		cs.Destroyed[st.RayCell] = true
	}
	if ef := cs.OpEffects[st.RayTarget]; ef != nil && ef.Ray == st {
		ef.Ray = nil
	}
	st.RayTarget = nil
}

func victoriaRayInterval(op *operator, interval float64) float64 {
	if cs, ok := getCtxActState[victoriaCtxState](op.sim, mainVictoriaID); ok {
		if ef := cs.OpEffects[op]; ef != nil && ef.Ray != nil && ef.Ray.RaySeq == op.deploySeq {
			return interval / ef.Ray.RaySpeed
		}
	}
	return interval
}
