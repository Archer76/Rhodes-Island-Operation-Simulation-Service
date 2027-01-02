package main

import "sort"

// specgo.go：**Go 自己造规格**的第一份可执行骨架（丙阶段四·第十八批）。
//
// ## 它现在是什么
//
// `build_spec`（`simgo/spec.py:1161-1291`）返回 **19 个顶层键**。前两批把其中
// **12 个**做到了「不依赖 sim／干员／机制」就能算出来，这一批把它们**装配**起来，
// 并让这份骨架**自己报出还差哪 7 个键**。
//
// 为什么要在只有一半的时候先装配：键名、类型、单位是 Python 与 Go 之间的契约，
// 分开造完再拼最容易出的错是**名字对不上而两边都不报**。先拼一次、让判据把
// 「键集 == 源文件里的键集」当成断言，后面每落一个键就少一个缺项，红绿自己会说话。
//
// ## 「19」不是我数出来的
//
// `MissingKeys` 由下面 `specKeysProduced` 与 `specKeysAll` 两张表的差算出来，
// 而 `specKeysAll` 的判据是**从 `spec.py` 的 `build_spec` 返回字面量里用 ast
// 抽出来的**（见 `tools/check_specgo_go.py`）。所以上游哪天加了一个键，
// 判据会先红——而不是等到某次对拍发现少送了一个字段。
//
// ## 一处**没有**跟着搬的判据
//
// `goal_cells` 与 `highland_cells` 在原版里是**有条件的**：前者只有积雪机制在场
// 才送、后者只有某个干员带 `highland_splash_scale` 才送（见 `spec.py:1273-1281`）。
// 那两条门要机制层与干员层，本轮都没有——所以这里**无条件**产出，
// 并在 `gatedKeys` 里具名登记「这两个键的门还没接」。空的 `goal_cells` 与
// 「这一关没有防守点格」在原版里长得一样，所以这个差异必须写在明面上。

// specKeysProduced 是这份骨架**已经能算出**的键（顺序照 `build_spec` 的书写顺序）。
var specKeysProduced = []string{
	"stage", "fps", "max_time", "life", "cost_init", "cost_max", "cost_time",
	"enemy_windup", "ranged_enemies", "speed_scale", "highland_cells",
	"goal_cells",
}

// specKeysAll 是 `build_spec` 返回的**全部**顶层键。
// ⚠ 手抄自 `spec.py:1255-1291`，并由判据拿 ast 从源文件里核对。
var specKeysAll = []string{
	"stage", "fps", "max_time", "life", "cost_init", "cost_max", "cost_time",
	"enemy_windup", "ranged_enemies", "speed_scale", "highland_cells",
	"goal_cells", "operators", "deploys", "spawns", "skill_uses",
	"unsupported", "mechanisms", "mech_config",
}

// specKeysGoOnly 是 **Go 自己有、Python 没有**的顶层键。
//
// ★ 为什么要**单开一张表**而不是往 `specKeysAll` 里加一行：`specKeysAll` 是
// 「`build_spec` 的契约」，判据拿 ast 从 `ak_tactic` 的源文件里核对它——
// 往它里面塞 Go 自己的键，等于把「与 Python 的契约」偷偷改成「Go 的单方面声明」，
// 那条核对的判据就再也发现不了真正的协议漂移。
//
// 现有两族，各一条：
//
//	· `retreats` —— 撤退请求（项目记录 2026-09-25：「你现在把撤退机制做了吧」）。
//	  Python 侧**也拒撤退**（`spec.py:146-151` 把它报成 `撤退 ×N` 的理由），
//	  所以这是 Go **先走一步**，不是「把 Python 有的补上」。
//	· `deploy_limit` —— 这一关的**同时部署上限**（`options.characterLimit`）。
//	  项目记录 2026-09-29：「编队中的 12 人依旧都可以上场，只要**同时在场**的部署位
//	  占用不超过关卡上限即可」⇒ 上限是运行期判据，真值在模拟器（`sim.go` 部署那一支
//	  的具名拒），Python 侧没有这个键也没有这条判据。
var specKeysGoOnly = []string{
	"retreats",
	"deploy_limit",
	"mechanism_placeholders",
	"sowable_cells",
	"entity_deploys",
	"skill_stops",
	"hole_cells",
}

// gatedKeys 是**已经产出、但原版那道门还没接**的键。
var gatedKeys = []string{"highland_cells", "goal_cells"}

// SpecPart 是 Go 现在能造出的那部分规格。
type SpecPart struct {
	Stage         string  `json:"stage"`
	FPS           int     `json:"fps"`
	MaxTime       float64 `json:"max_time"`
	Life          int     `json:"life"`
	CostInit      float64 `json:"cost_init"`
	CostMax       float64 `json:"cost_max"`
	CostTime      float64 `json:"cost_time"`
	EnemyWindup   float64 `json:"enemy_windup"`
	RangedEnemies bool    `json:"ranged_enemies"`
	SpeedScale    float64 `json:"speed_scale"`

	HighlandCells [][2]int `json:"highland_cells"`
	GoalCells     [][2]int `json:"goal_cells"`

	//: ⚠ `omitempty` 在这里**是语义的一部分**，不是省字节：`deploys` 是
	//: **有输入才有的键**——没传计划就没有它，于是它在 `missing_keys` 里。
	//: 去掉了 `omitempty`，没传计划时它会以 `null` 出现，键集账会把它算成
	//: 「已产出」——那是把「我没造」说成「我造了」。
	Deploys []SpecDeploy `json:"deploys,omitempty"`

	//: 同上：有输入才有的键，`omitempty` 承担语义。
	SkillUses []SpecSkillUse `json:"skill_uses,omitempty"`

	//: 19 个键里 Go **还造不出**的（判据会拿它跟 `spec.py` 的返回字面量对账）。
	MissingKeys []string `json:"missing_keys"`
	//: 产出但原版的门未接的键，见 `gatedKeys`。
	GatedKeys []string `json:"gated_keys"`
	//: 本次用的难度档（`environment_difficulty`）。
	Difficulty string `json:"difficulty"`
}

// BuildSpecPart 造这一份骨架。
//
// `maxTime` 传 0 时取 **900**：原版那句是
// `float(getattr(inp, "max_time", 0.0) or 900.0)`，而 900 就是验证那一路
// （`verifier.py:93` 与 `verify.py:410`）实际调 `sim.run` 用的值。
// ⚠ 不能写死 600：`BattleSimulator.run` 的 600 只是默认值，写死会让
// 「打到 814 秒才赢」的作业在 Go 侧被截断，判决从胜利变成超时。
func BuildSpecPart(level, difficulty string, maxTime float64,
	planPath, rosterPath string) (SpecPart, error) {
	st, err := LoadStage(level)
	if err != nil {
		return SpecPart{}, err
	}
	//: ⚠ 难度的兜底**不是我编的**，是原版 `spec.py:1209-1212` 那一句：
	//: `inp.environment_difficulty or stage.difficulty or "NORMAL"`。
	//: 写成恒 NORMAL 会让**四星档关卡**（关卡索引里 `difficulty` 非 NORMAL 的
	//: 那些，如 `hsex08f`）丢掉 `global_lifepoint` 的生命点改写——
	//: 实测：`life` 得 3，生产规格是 1。
	//: 是「拿生产规格当期望值」那条判据把它抓出来的：我自己拼的期望值也假设了
	//: NORMAL，于是两边一起错、上一轮判据**还绿着**。
	if difficulty == "" {
		difficulty = st.Difficulty
	}
	if difficulty == "" {
		difficulty = "NORMAL"
	}
	env := StageEnv(st.Options, st.Runes, difficulty)
	if maxTime == 0 {
		maxTime = 900.0
	}
	//: 传了计划才造 `deploys` 与 `skill_uses`——有输入才有的键。
	var deploys []SpecDeploy
	var skillUses []SpecSkillUse
	if planPath != "" {
		pl, perr := ReadPlan(planPath)
		if perr != nil {
			return SpecPart{}, perr
		}
		var roster RosterRead
		if rosterPath != "" {
			var err error
			roster, err = ReadRoster(rosterPath)
			if err != nil {
				return SpecPart{}, err
			}
		}
		rows, err := BuildDeployRows(pl, roster, st)
		if err != nil {
			return SpecPart{}, err
		}
		bonus, err := squadInitialCostBonus(rows)
		if err != nil {
			return SpecPart{}, err
		}
		env.CostInit += bonus
		deploys = deploysFromRows(rows)
		skillUses = BuildSkillUses(pl)
	}
	missing := []string{}
	produced := map[string]bool{}
	for _, k := range specKeysProduced {
		produced[k] = true
	}
	if deploys != nil {
		produced["deploys"] = true
	}
	if skillUses != nil {
		produced["skill_uses"] = true
	}
	for _, k := range specKeysAll {
		if !produced[k] {
			missing = append(missing, k)
		}
	}
	gated := append([]string{}, gatedKeys...)
	sort.Strings(gated)
	return SpecPart{
		Stage:         st.Code,
		FPS:           env.FPS,
		MaxTime:       maxTime,
		Life:          env.Life,
		CostInit:      env.CostInit,
		CostMax:       env.CostMax,
		CostTime:      env.CostTime,
		EnemyWindup:   env.EnemyWindup,
		RangedEnemies: env.RangedEnemies,
		SpeedScale:    env.SpeedScale,
		HighlandCells: st.Map.HighlandCells(),
		GoalCells:     st.Map.GoalCells(),
		Deploys:       deploys,
		SkillUses:     skillUses,
		MissingKeys:   missing,
		GatedKeys:     gated,
		Difficulty:    difficulty,
	}, nil
}
