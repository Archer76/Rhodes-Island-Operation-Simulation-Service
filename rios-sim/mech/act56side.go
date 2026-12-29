package mech

import (
	"encoding/json"
	"fmt"
)

// Act56DreamID 是 SideStory「星星不愿入睡」(act56side) 环境机制的稳定标识。
const Act56DreamID = ID("act56side.dream")

// Act56SkillBBMul 表示作用于 act56side 敌人技能黑板的乘法修饰（如 EX-7 突袭 SummonBegin.damage_resistance *= 1.8）。
type Act56SkillBBMul struct {
	Enemies []string           `json:"enemies,omitempty"`
	Skill   string             `json:"skill"`
	Factors map[string]float64 `json:"factors"`
}

// Act56TalentBBAdd 表示作用于 act56side 敌人天赋黑板的加法修饰（如 EX-8 突袭 SummonController.interval += -4）。
type Act56TalentBBAdd struct {
	Enemies []string           `json:"enemies,omitempty"`
	Deltas  map[string]float64 `json:"deltas"`
}

// Act56DreamSpec 是 act56side.dream 的关卡配置。
type Act56DreamSpec struct {
	SPDepletionPerSec float64                    `json:"sp_depletion_per_sec"`
	DisableSPBurst    bool                       `json:"disable_sp_burst"`
	SPRecoveryPerSec  float64                    `json:"sp_recovery_per_sec"`
	DreamerPeriodicSP float64                    `json:"dreamer_periodic_sp"`
	Interval          float64                    `json:"interval"`
	DreamCells        [][2]int                   `json:"dream_cells"`
	BeaconCells       [][2]int                   `json:"beacon_cells"`
	SkillBBMuls       []Act56SkillBBMul          `json:"skill_bb_muls,omitempty"`
	TalentBBAdds      []Act56TalentBBAdd         `json:"talent_bb_adds,omitempty"`
	EnemyOverwrites   map[string]json.RawMessage `json:"enemy_overwrites,omitempty"`
}

type act56DreamMech struct {
	spec          Act56DreamSpec
	dreamTileSet  map[[2]int]bool
	periodicTimer map[int]float64
	// dreamComm 记录处于「梦境通讯」清醒状态的干员下标（本帧或持续连接）
	dreamComm map[int]bool
	// commTimer 记录每个干员作为「梦境通讯」发起者/中继的周期触发计时器
	commTimer map[int]float64
}

func init() {
	RegisterFactory(Act56DreamID, newAct56Dream)
}

func newAct56Dream(raw json.RawMessage) (Mechanism, error) {
	var spec Act56DreamSpec
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &spec); err != nil {
			return nil, fmt.Errorf("act56side.dream 配置解析失败: %w", err)
		}
	}
	if spec.Interval <= 0 {
		spec.Interval = 4.0
	}
	if spec.SPRecoveryPerSec == 0 {
		spec.SPRecoveryPerSec = 0.5
	}
	if spec.DreamerPeriodicSP == 0 {
		spec.DreamerPeriodicSP = 1.0
	}
	if spec.SPDepletionPerSec == 0 {
		spec.SPDepletionPerSec = -0.5
	}
	m := &act56DreamMech{
		spec:          spec,
		dreamTileSet:  make(map[[2]int]bool),
		periodicTimer: make(map[int]float64),
		dreamComm:     make(map[int]bool),
		commTimer:     make(map[int]float64),
	}
	for _, c := range spec.DreamCells {
		m.dreamTileSet[c] = true
	}
	// 觉醒道标 (trap_340_dctnode) rangeId="x-5": 自身及上下左右四格生成明晰梦域
	dirs := [][2]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for _, bc := range spec.BeaconCells {
		for _, d := range dirs {
			m.dreamTileSet[[2]int{bc[0] + d[0], bc[1] + d[1]}] = true
		}
	}
	return m, nil
}

func (m *act56DreamMech) ID() ID { return Act56DreamID }

func (m *act56DreamMech) Start(ctx Ctx) error {
	return nil
}

func (m *act56DreamMech) isDreamCell(cell [2]int) bool {
	return m.dreamTileSet[cell]
}

// EnvTick 在每帧推进之后、阻挡之前结算：
// 1. 判定位于「明晰梦域」（dream_cells 或 觉醒道标 x-5 范围）的干员：
//    - 头脑明晰，免疫全局 sp_depletion_per_sec
//    - 额外获得 sp_recovery_per_sec (0.5/s)
//    - 每 interval (4s) 获得 dreamer_periodic_sp (1 SP)
// 2. 梦境通讯：头脑明晰或已接入通讯的干员，攻击或治疗范围内其他干员时建立通讯，
//    使目标进入清醒状态（免疫 SP 流失）并在发起者出手/通讯周期时获得 +1 SP，且可逐层传递。
// 3. 既不在明晰梦域也未接入梦境通讯的干员，承受全局 sp_depletion_per_sec (-0.5/s)。
func (m *act56DreamMech) EnvTick(ctx Ctx, dt float64) {
	dctx, ok := ctx.(OperatorDreamCtx)
	if !ok {
		return
	}
	ops := ctx.Operators()
	aliveOps := make(map[int]OpView, len(ops))
	onDream := make(map[int]bool, len(ops))
	for _, op := range ops {
		if !op.Alive {
			delete(m.periodicTimer, op.Index)
			delete(m.dreamComm, op.Index)
			delete(m.commTimer, op.Index)
			continue
		}
		aliveOps[op.Index] = op
		if m.isDreamCell(op.Cell) {
			onDream[op.Index] = true
		}
	}

	// 建立/传播梦境通讯：从在梦域上的干员出发，沿攻击范围逐层唤醒范围内其他干员
	awake := make(map[int]bool, len(ops))
	queue := make([]int, 0, len(ops))
	for idx := range onDream {
		awake[idx] = true
		queue = append(queue, idx)
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		rng := dctx.OperatorRangeCells(cur)
		if len(rng) == 0 {
			continue
		}
		rngSet := make(map[[2]int]bool, len(rng))
		for _, c := range rng {
			rngSet[c] = true
		}
		acted := dctx.OperatorActedThisFrame(cur)
		// 若发起者本帧出手或处于通讯脉冲周期，对范围内一名尚未唤醒或已接入通讯的友方进行通讯
		for idx, target := range aliveOps {
			if idx == cur {
				continue
			}
			if !rngSet[target.Cell] {
				continue
			}
			if !awake[idx] {
				awake[idx] = true
				m.dreamComm[idx] = true
				queue = append(queue, idx)
			}
			if acted {
				dctx.OperatorAddSP(idx, 1.0)
			}
		}
	}

	for idx := range aliveOps {
		if onDream[idx] {
			if m.spec.SPRecoveryPerSec != 0 {
				dctx.OperatorAddSP(idx, m.spec.SPRecoveryPerSec*dt)
			}
			m.periodicTimer[idx] += dt
			for m.periodicTimer[idx] >= m.spec.Interval {
				m.periodicTimer[idx] -= m.spec.Interval
				dctx.OperatorAddSP(idx, m.spec.DreamerPeriodicSP)
			}
		} else if awake[idx] || m.dreamComm[idx] {
			// 已通过梦境通讯保持清醒：免疫全局 sp_depletion_per_sec
		} else if m.spec.SPDepletionPerSec != 0 {
			dctx.OperatorAddSP(idx, m.spec.SPDepletionPerSec*dt)
		}
	}
}

func (m *act56DreamMech) State() any {
	return map[string]any{
		"dream_cells_count": len(m.dreamTileSet),
		"comm_ops_count":    len(m.dreamComm),
	}
}
