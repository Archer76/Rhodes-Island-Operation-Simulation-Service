package mech

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// Act55TrenchID 是 SideStory「时间啊，向前！」(act55side) 战壕/翻板/榴弹环境机制的稳定标识。
const Act55TrenchID = ID("act55side.trench")

// Act55BossID 是 act55side 双首领环境（火球列边界、国度与移屏插件）的稳定标识。
const Act55BossID = ID("act55side.boss")

const (
	TrapFlipboardH = "trap_342_dsjhye"
	TrapFlipboardF = "trap_347_dsjfye"
	TrapFlipboardS = "trap_355_dsjsye"
	TrapGrenade    = "trap_341_dsjtzd"
)

// IsFlipboardKey reports whether key is one of the three act55side flipboard traps (H/F/S).
func IsFlipboardKey(key string) bool {
	return key == TrapFlipboardH || key == TrapFlipboardF || key == TrapFlipboardS
}

// IsDestructibleFlipboard reports whether key can be destroyed by Beetle【拆除】or Monitor【失悬】.
// Flipboard (H) is immune; only Flipboard (F) and Flipboard (S) are destructible by them.
func IsDestructibleFlipboard(key string) bool {
	return key == TrapFlipboardF || key == TrapFlipboardS
}

var grenadeCostByLevel = [6]int{20, 18, 17, 15, 13, 10}

// Act55GrenadeCost returns the deployment cost of trap_341_dsjtzd under Wartime News Commission
// influence level (0..5) and rune char_cost_mul (e.g., 2.0 in TL-EX-3 FOUR_STAR).
func Act55GrenadeCost(influenceLevel int, costMul float64) int {
	if influenceLevel < 0 {
		influenceLevel = 0
	}
	if influenceLevel >= len(grenadeCostByLevel) {
		influenceLevel = len(grenadeCostByLevel) - 1
	}
	cost := float64(grenadeCostByLevel[influenceLevel])
	if costMul > 0 {
		cost *= costMul
	}
	return int(math.Round(cost))
}

// Act55TrenchEnvParams holds env_048_act55side_trench blackboard parameters.
type Act55TrenchEnvParams struct {
	TileStun       float64 `json:"tile_stun"`
	TileTauntLevel int     `json:"tile_taunt_level"`
	AttackSpeed    float64 `json:"attack_speed"`
}

// Act55TrenchToken describes a pre-placed token in act55side.trench.
type Act55TrenchToken struct {
	Alias        *string `json:"alias"`
	CharacterKey string  `json:"character_key"`
	Col          int     `json:"col"`
	Row          int     `json:"row"`
	Direction    string  `json:"direction"`
	Hidden       bool    `json:"hidden"`
	HiddenGroup  *string `json:"hidden_group"`
	Blackboard   any     `json:"blackboard"`
}

// Act55InfectionCell describes an active originium tile (tile_infection, e.g. TL-EX-6).
type Act55InfectionCell struct {
	Cell        [2]int  `json:"cell"`
	Damage      float64 `json:"damage"`
	AtkBonus    float64 `json:"atk"`
	AttackSpeed float64 `json:"attack_speed"`
	Duration    float64 `json:"duration"`
}

// Act55TrenchSpec is the configuration for act55side.trench.
type Act55TrenchSpec struct {
	TrenchCells     [][2]int             `json:"trench_cells"`
	EnvParams       Act55TrenchEnvParams `json:"env_params"`
	Tokens          []Act55TrenchToken   `json:"tokens"`
	TokenCntAdd     map[string]int       `json:"token_cnt_add"`
	CharCostMul     map[string]float64   `json:"char_cost_mul"`
	ForbidLocations [][2]int             `json:"forbid_locations"`
	StartCells      [][2]int             `json:"start_cells,omitempty"`
	GoalCells       [][2]int             `json:"goal_cells,omitempty"`
	InfectionCells  []Act55InfectionCell `json:"infection_cells,omitempty"`
}

// Act55BossSpec is the configuration for act55side.boss.
type Act55BossSpec struct {
	FireballColRanges    [][2]int `json:"fireball_col_ranges"`
	FireballColRangesRaw string   `json:"fireball_col_ranges_raw"`
	HasCameraPlugin      bool     `json:"has_camera_plugin"`
	Kingdom1Cells        [][2]int `json:"kingdom1_cells,omitempty"`
	Kingdom2Cells        [][2]int `json:"kingdom2_cells,omitempty"`
}

// Act55Ctx allows act55side mechanisms to request trench/infection/kingdom effects from simCtx.
type Act55Ctx interface {
	ApplyOperatorStun(index int, seconds float64)
	ApplyEnemyStun(index int, seconds float64)
	ApplyEnemyTrenchStun(index int, seconds float64)
	SetOperatorTrenchBuff(index int, tauntDelta float64, aspdBonus float64)
	SetOperatorInfectionBuff(index int, atkBonus float64, aspdBonus float64)
	SetOperatorKingdomASPD(index int, delta float64)
	StageRouteEndpoints() (starts [][2]int, goals [][2]int)
	StageID() string
}

type flipboardEntry struct {
	Key                 string
	CollapseTimer       float64 // >= 0 when an operator overlapped onto it (1.0s)
	CollapseTargetOpIdx int
}

type activeGrenade struct {
	Cell  [2]int
	Timer float64 // 3.0s countdown
}

type scheduledFlipDestroy struct {
	Cell   [2]int
	Timer  float64
	AllowH bool
}

type opTrenchState struct {
	EnterTimer     float64
	EnteredTrench  bool
	InfectionTimer float64 // tracks total time on infection tile (up to Duration=300)
	InfectionTick  float64 // 1.0s periodic true damage accumulator
}

type enemyTrenchState struct {
	EnterTimer   float64
	StunConsumed bool
	WasInMode0   bool
	Height       float64 // -0.4 in Mode 0 trench, 0 otherwise
}

type act55TrenchMech struct {
	spec            Act55TrenchSpec
	trenchSet       map[[2]int]bool
	startSet        map[[2]int]bool
	goalSet         map[[2]int]bool
	connectedTrench map[[2]int]bool
	flipboards      map[[2]int]*flipboardEntry
	grenades        []activeGrenade
	pendingDestroy  []scheduledFlipDestroy
	opState         map[int]*opTrenchState
	enemyState      map[int]*enemyTrenchState
	infections      map[[2]int]Act55InfectionCell
}

type kingdomInstance struct {
	SourceID string
	Center   [2]int
	Cells    [][2]int
}

type act55BossMech struct {
	spec          Act55BossSpec
	kingdom1Order [][2]int
	kingdom2Order [][2]int
	kingdoms      []kingdomInstance
	kingdomCells  map[[2]int]string // cell -> sourceID
}

func init() {
	RegisterFactory(Act55TrenchID, newAct55Trench)
	RegisterFactory(Act55BossID, newAct55Boss)
}

func newAct55Trench(raw json.RawMessage) (Mechanism, error) {
	var spec Act55TrenchSpec
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &spec); err != nil {
			return nil, fmt.Errorf("act55side.trench 配置解析失败: %w", err)
		}
	}
	if spec.EnvParams.TileStun == 0 {
		spec.EnvParams.TileStun = 5.0
	}
	if spec.EnvParams.TileTauntLevel == 0 {
		spec.EnvParams.TileTauntLevel = -1
	}
	if spec.EnvParams.AttackSpeed == 0 {
		spec.EnvParams.AttackSpeed = 100.0
	}
	m := &act55TrenchMech{
		spec:            spec,
		trenchSet:       make(map[[2]int]bool, len(spec.TrenchCells)),
		startSet:        make(map[[2]int]bool),
		goalSet:         make(map[[2]int]bool),
		connectedTrench: make(map[[2]int]bool),
		flipboards:      make(map[[2]int]*flipboardEntry),
		opState:         make(map[int]*opTrenchState),
		enemyState:      make(map[int]*enemyTrenchState),
		infections:      make(map[[2]int]Act55InfectionCell),
	}
	for _, c := range spec.TrenchCells {
		m.trenchSet[c] = true
	}
	for _, c := range spec.StartCells {
		m.startSet[c] = true
	}
	for _, c := range spec.GoalCells {
		m.goalSet[c] = true
	}
	for _, inf := range spec.InfectionCells {
		m.infections[inf.Cell] = inf
	}
	for _, tk := range spec.Tokens {
		c := [2]int{tk.Col, tk.Row}
		if IsFlipboardKey(tk.CharacterKey) && m.trenchSet[c] {
			m.flipboards[c] = &flipboardEntry{
				Key:                 tk.CharacterKey,
				CollapseTimer:       -1,
				CollapseTargetOpIdx: -1,
			}
		}
	}
	m.recomputeConnectivity()
	return m, nil
}

func (m *act55TrenchMech) ID() ID { return Act55TrenchID }

func (m *act55TrenchMech) Start(ctx Ctx) error {
	if actx, ok := ctx.(Act55Ctx); ok {
		starts, goals := actx.StageRouteEndpoints()
		for _, c := range starts {
			m.startSet[c] = true
		}
		for _, c := range goals {
			m.goalSet[c] = true
		}
		sid := strings.ToLower(actx.StageID())
		if len(m.infections) == 0 && (sid == "act55side_ex06" || sid == "tl-ex-6") {
			c := [2]int{7, 2}
			m.infections[c] = Act55InfectionCell{
				Cell:        c,
				Damage:      180,
				AtkBonus:    0.5,
				AttackSpeed: 50,
				Duration:    300,
			}
		}
	}
	m.recomputeConnectivity()
	return nil
}

func (m *act55TrenchMech) recomputeConnectivity() {
	clear(m.connectedTrench)
	if len(m.trenchSet) == 0 || len(m.startSet) == 0 || len(m.goalSet) == 0 {
		return
	}
	dirs := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	visited := make(map[[2]int]bool, len(m.trenchSet))

	isAdjToSet := func(c [2]int, set map[[2]int]bool) bool {
		if set[c] {
			return true
		}
		for _, d := range dirs {
			if set[[2]int{c[0] + d[0], c[1] + d[1]}] {
				return true
			}
		}
		return false
	}

	for c := range m.trenchSet {
		if visited[c] || m.flipboards[c] != nil {
			continue
		}
		comp := [][2]int{c}
		visited[c] = true
		touchesStart := isAdjToSet(c, m.startSet)
		touchesGoal := isAdjToSet(c, m.goalSet)
		for head := 0; head < len(comp); head++ {
			cur := comp[head]
			for _, d := range dirs {
				nb := [2]int{cur[0] + d[0], cur[1] + d[1]}
				if !m.trenchSet[nb] || visited[nb] || m.flipboards[nb] != nil {
					continue
				}
				visited[nb] = true
				comp = append(comp, nb)
				if !touchesStart && isAdjToSet(nb, m.startSet) {
					touchesStart = true
				}
				if !touchesGoal && isAdjToSet(nb, m.goalSet) {
					touchesGoal = true
				}
			}
		}
		if touchesStart && touchesGoal {
			for _, cell := range comp {
				m.connectedTrench[cell] = true
			}
		}
	}
}

func (m *act55TrenchMech) IsTrenchCell(cell [2]int) bool {
	return m.trenchSet[cell]
}

func (m *act55TrenchMech) IsTrenchMode0(cell [2]int) bool {
	return m.trenchSet[cell] && m.flipboards[cell] == nil
}

func (m *act55TrenchMech) IsConnectedTrench(cell [2]int) bool {
	return m.connectedTrench[cell]
}

func (m *act55TrenchMech) HasFlipboard(cell [2]int) (string, bool) {
	fb := m.flipboards[cell]
	if fb == nil {
		return "", false
	}
	return fb.Key, true
}

func (m *act55TrenchMech) PlaceFlipboard(cell [2]int, key string) bool {
	if !m.trenchSet[cell] || !IsFlipboardKey(key) {
		return false
	}
	if m.flipboards[cell] != nil {
		return false
	}
	m.flipboards[cell] = &flipboardEntry{
		Key:                 key,
		CollapseTimer:       -1,
		CollapseTargetOpIdx: -1,
	}
	m.recomputeConnectivity()
	return true
}

func (m *act55TrenchMech) DestroyFlipboard(cell [2]int, allowH bool) bool {
	fb := m.flipboards[cell]
	if fb == nil {
		return false
	}
	if !allowH && !IsDestructibleFlipboard(fb.Key) {
		return false
	}
	delete(m.flipboards, cell)
	m.recomputeConnectivity()
	return true
}

func (m *act55TrenchMech) ScheduleDestroyFlipboard(cell [2]int, delay float64, allowH bool) {
	if m.flipboards[cell] == nil {
		return
	}
	m.pendingDestroy = append(m.pendingDestroy, scheduledFlipDestroy{
		Cell:   cell,
		Timer:  delay,
		AllowH: allowH,
	})
}

func (m *act55TrenchMech) DeployGrenade(cell [2]int) {
	m.grenades = append(m.grenades, activeGrenade{
		Cell:  cell,
		Timer: 3.0,
	})
}

func (m *act55TrenchMech) OnOperatorDeploy(opIdx int, charID string, cell [2]int) {
	fb := m.flipboards[cell]
	if fb == nil {
		return
	}
	if fb.CollapseTimer < 0 {
		fb.CollapseTimer = 1.0
		fb.CollapseTargetOpIdx = opIdx
	}
}

func (m *act55TrenchMech) TokenCount(key string, base int) int {
	if delta, ok := m.spec.TokenCntAdd[key]; ok {
		res := base + delta
		if res < 0 {
			return 0
		}
		return res
	}
	return base
}

func (m *act55TrenchMech) GrenadeCost(influenceLevel int) int {
	return Act55GrenadeCost(influenceLevel, m.spec.CharCostMul[TrapGrenade])
}

func (m *act55TrenchMech) EnvTick(ctx Ctx, dt float64) {
	actx, hasActx := ctx.(Act55Ctx)
	ops := ctx.Operators()
	enemies := ctx.Enemies()

	// 1. Update flipboard collapse timers (overlapping operator deployment -> 1.0s)
	var collapsedCells [][2]int
	for cell, fb := range m.flipboards {
		if fb.CollapseTimer >= 0 {
			fb.CollapseTimer -= dt
			if fb.CollapseTimer <= 0 {
				collapsedCells = append(collapsedCells, cell)
				if hasActx && fb.CollapseTargetOpIdx >= 0 {
					// 凯尔希·思衡托【破梏重生】战术锚点豁免（当前名册预留字段检查）
					immune := false
					for _, op := range ops {
						if op.Index == fb.CollapseTargetOpIdx && op.CharID == "char_1050_kalts2" {
							immune = true
							break
						}
					}
					if !immune {
						actx.ApplyOperatorStun(fb.CollapseTargetOpIdx, 3.0)
					}
				}
			}
		}
	}
	for _, cell := range collapsedCells {
		delete(m.flipboards, cell)
	}
	if len(collapsedCells) > 0 {
		m.recomputeConnectivity()
	}

	// 2. Scheduled flipboard destruction (e.g., Monitor 0.1s delay)
	if len(m.pendingDestroy) > 0 {
		kept := m.pendingDestroy[:0]
		changed := false
		for _, pd := range m.pendingDestroy {
			pd.Timer -= dt
			if pd.Timer <= 0 {
				if m.DestroyFlipboard(pd.Cell, pd.AllowH) {
					changed = true
				}
			} else {
				kept = append(kept, pd)
			}
		}
		m.pendingDestroy = kept
		if changed {
			m.recomputeConnectivity()
		}
	}

	// 3. Active self-destruct grenades (3.0s countdown, x-4 3x3 destroy flipboards + 5s stun)
	if len(m.grenades) > 0 {
		kept := m.grenades[:0]
		for _, g := range m.grenades {
			g.Timer -= dt
			if g.Timer <= 0 {
				destroyed := false
				for dx := -1; dx <= 1; dx++ {
					for dy := -1; dy <= 1; dy++ {
						c := [2]int{g.Cell[0] + dx, g.Cell[1] + dy}
						if m.flipboards[c] != nil {
							delete(m.flipboards, c)
							destroyed = true
						}
					}
				}
				if destroyed {
					m.recomputeConnectivity()
				}
				if hasActx {
					for _, op := range ops {
						if !op.Alive {
							continue
						}
						if absInt(op.Cell[0]-g.Cell[0]) <= 1 && absInt(op.Cell[1]-g.Cell[1]) <= 1 {
							actx.ApplyOperatorStun(op.Index, 5.0)
						}
					}
					for _, en := range enemies {
						if !en.Alive || en.Leaked || en.OffMap {
							continue
						}
						if absInt(en.Cell[0]-g.Cell[0]) <= 1 && absInt(en.Cell[1]-g.Cell[1]) <= 1 {
							actx.ApplyEnemyStun(en.Index, 5.0)
						}
					}
				}
				ctx.Log("自爆榴弹引爆于 (%d,%d)", g.Cell[0], g.Cell[1])
			} else {
				kept = append(kept, g)
			}
		}
		m.grenades = kept
	}

	// 4. Operators in Mode 0 trench (0.2s -> permanent taunt -1 & +100 ASPD while on connected trench line)
	//    and tile_infection (TL-EX-6: 180 true dmg/s, +50% ATK, +50 ASPD for up to 300s)
	for _, op := range ops {
		if !op.Alive {
			delete(m.opState, op.Index)
			continue
		}
		st := m.opState[op.Index]
		if st == nil {
			st = &opTrenchState{}
			m.opState[op.Index] = st
		}
		if m.IsTrenchMode0(op.Cell) {
			if !st.EnteredTrench {
				st.EnterTimer += dt
				if st.EnterTimer+1e-9 >= 0.2 {
					st.EnteredTrench = true
				}
			}
		}
		if hasActx {
			taunt := 0.0
			aspd := 0.0
			if st.EnteredTrench {
				taunt = float64(m.spec.EnvParams.TileTauntLevel)
				if m.connectedTrench[op.Cell] {
					aspd = m.spec.EnvParams.AttackSpeed
				}
			}
			actx.SetOperatorTrenchBuff(op.Index, taunt, aspd)

			if inf, ok := m.infections[op.Cell]; ok && (inf.Duration <= 0 || st.InfectionTimer < inf.Duration) {
				st.InfectionTimer += dt
				st.InfectionTick += dt
				actx.SetOperatorInfectionBuff(op.Index, inf.AtkBonus, inf.AttackSpeed)
				ticks := int(math.Floor(st.InfectionTick + 1e-9))
				if ticks > 0 {
					st.InfectionTick -= float64(ticks)
					if inf.Damage > 0 {
						ctx.DamageOperator(op.Index, inf.Damage*float64(ticks), true)
					}
				}
			} else {
				actx.SetOperatorInfectionBuff(op.Index, 0, 0)
			}
		}
	}

	// 5. Enemies in Mode 0 trench (0.2s -> tile_stun 5.0s, re-arms after entering dark pit or non-trench)
	for _, en := range enemies {
		if !en.Alive || en.Leaked || en.OffMap {
			delete(m.enemyState, en.Index)
			continue
		}
		est := m.enemyState[en.Index]
		if est == nil {
			est = &enemyTrenchState{}
			m.enemyState[en.Index] = est
		}
		if m.IsTrenchMode0(en.Cell) {
			est.Height = -0.4
			est.WasInMode0 = true
			if !est.StunConsumed {
				est.EnterTimer += dt
				if est.EnterTimer+1e-9 >= 0.2 {
					est.StunConsumed = true
					if hasActx {
						actx.ApplyEnemyTrenchStun(en.Index, m.spec.EnvParams.TileStun)
					}
				}
			}
		} else {
			est.Height = 0
			est.EnterTimer = 0
			est.StunConsumed = false
			est.WasInMode0 = false
		}
	}
}

func (m *act55TrenchMech) State() any {
	mode1 := 0
	for range m.flipboards {
		mode1++
	}
	return map[string]any{
		"trench_count":    len(m.trenchSet),
		"dark_pit_count":  mode1,
		"connected_count": len(m.connectedTrench),
		"grenades_active": len(m.grenades),
	}
}

// ---- act55side.boss ----

func newAct55Boss(raw json.RawMessage) (Mechanism, error) {
	var spec Act55BossSpec
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &spec); err != nil {
			return nil, fmt.Errorf("act55side.boss 配置解析失败: %w", err)
		}
	}
	m := &act55BossMech{
		spec:          spec,
		kingdom1Order: append([][2]int(nil), spec.Kingdom1Cells...),
		kingdom2Order: append([][2]int(nil), spec.Kingdom2Cells...),
		kingdomCells:  make(map[[2]int]string),
	}
	return m, nil
}

func (m *act55BossMech) ID() ID { return Act55BossID }

func (m *act55BossMech) Start(ctx Ctx) error {
	if actx, ok := ctx.(Act55Ctx); ok {
		sid := strings.ToLower(actx.StageID())
		if len(m.kingdom1Order) == 0 && (sid == "act55side_10" || sid == "tl-10") {
			// TL-10 P1 dsjkingdom1 (top-down [col, row])
			m.kingdom1Order = [][2]int{{7, 1}, {7, 3}, {7, 5}}
		}
		if len(m.kingdom2Order) == 0 {
			switch sid {
			case "act55side_10", "tl-10":
				m.kingdom2Order = [][2]int{{41, 6}, {43, 6}, {37, 2}, {47, 2}, {39, 4}, {45, 4}}
			case "act55side_ex08", "tl-ex-8":
				m.kingdom2Order = [][2]int{{2, 6}, {2, 4}, {6, 6}, {6, 4}, {5, 1}, {7, 1}}
			case "act55side_s04", "tl-s-4", "act55side_sub-1-4":
				m.kingdom2Order = [][2]int{{8, 5}, {8, 3}, {8, 1}, {3, 5}, {3, 3}, {3, 1}}
			}
		}
	}
	return nil
}

func (m *act55BossMech) EnvTick(ctx Ctx, dt float64) {
	actx, ok := ctx.(Act55Ctx)
	if !ok {
		return
	}
	for _, op := range ctx.Operators() {
		if !op.Alive {
			continue
		}
		if m.IsInKingdom(op.Cell) {
			actx.SetOperatorKingdomASPD(op.Index, -70.0)
		} else {
			actx.SetOperatorKingdomASPD(op.Index, 0)
		}
	}
}

func (m *act55BossMech) FireballColRanges() [][2]int {
	return m.spec.FireballColRanges
}

func (m *act55BossMech) HasCameraPlugin() bool {
	return m.spec.HasCameraPlugin
}

func (m *act55BossMech) IsInKingdom(cell [2]int) bool {
	_, ok := m.kingdomCells[cell]
	return ok
}

func (m *act55BossMech) KingdomCount() int {
	return len(m.kingdomCells)
}

func (m *act55BossMech) rebuildKingdomCellMap() {
	clear(m.kingdomCells)
	for _, k := range m.kingdoms {
		for _, c := range k.Cells {
			m.kingdomCells[c] = k.SourceID
		}
	}
}

// SpawnKingdoms generates up to count 3x3 kingdoms on un-kingdomed target cells.
// group 1 uses dsjkingdom1 targets; group 2 uses dsjkingdom2 targets.
func (m *act55BossMech) SpawnKingdoms(sourceID string, group int, count int) [][2]int {
	if count <= 0 {
		return nil
	}
	order := m.kingdom2Order
	if group == 1 {
		order = m.kingdom1Order
	}
	if len(order) == 0 {
		return nil
	}
	var spawned [][2]int
	for _, center := range order {
		if len(spawned) >= count {
			break
		}
		if m.IsInKingdom(center) {
			continue
		}
		cells := make([][2]int, 0, 9)
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				cells = append(cells, [2]int{center[0] + dx, center[1] + dy})
			}
		}
		m.kingdoms = append(m.kingdoms, kingdomInstance{
			SourceID: sourceID,
			Center:   center,
			Cells:    cells,
		})
		spawned = append(spawned, center)
	}
	if len(spawned) > 0 {
		m.rebuildKingdomCellMap()
	}
	return spawned
}

// ClearKingdomsAround removes any kingdom overlapping within radius (1.5 -> 3x3) of cell.
func (m *act55BossMech) ClearKingdomsAround(cell [2]int, radius float64) int {
	if len(m.kingdoms) == 0 {
		return 0
	}
	kept := m.kingdoms[:0]
	removed := 0
	for _, k := range m.kingdoms {
		dx := float64(k.Center[0] - cell[0])
		dy := float64(k.Center[1] - cell[1])
		hit := math.Hypot(dx, dy) <= radius
		if !hit {
			for _, kc := range k.Cells {
				if math.Hypot(float64(kc[0]-cell[0]), float64(kc[1]-cell[1])) <= radius {
					hit = true
					break
				}
			}
		}
		if hit {
			removed++
		} else {
			kept = append(kept, k)
		}
	}
	m.kingdoms = kept
	if removed > 0 {
		m.rebuildKingdomCellMap()
	}
	return removed
}

// ClearAllKingdoms clears all kingdoms owned by sourceID (or all if sourceID == "").
func (m *act55BossMech) ClearAllKingdoms(sourceID string) int {
	if len(m.kingdoms) == 0 {
		return 0
	}
	if sourceID == "" {
		n := len(m.kingdoms)
		m.kingdoms = nil
		clear(m.kingdomCells)
		return n
	}
	kept := m.kingdoms[:0]
	removed := 0
	for _, k := range m.kingdoms {
		if k.SourceID == sourceID {
			removed++
		} else {
			kept = append(kept, k)
		}
	}
	m.kingdoms = kept
	if removed > 0 {
		m.rebuildKingdomCellMap()
	}
	return removed
}

func (m *act55BossMech) State() any {
	return map[string]any{
		"kingdom_zones":         len(m.kingdoms),
		"kingdom_cells":         len(m.kingdomCells),
		"fireball_col_ranges":   m.spec.FireballColRangesRaw,
		"has_camera_plugin":     m.spec.HasCameraPlugin,
	}
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
