// rios-sim：R.I.O.S. 的第二份战斗模拟器（Go）。
//
// ## 它为什么存在
//
// HS-EX-4 一次解算是 214 秒——几千场完整战斗在纯 Python 里跑。`ak_tactic/battle/sim.py`
// 已经做过就地展开的优化（1.09–1.18×），**再榨只有 20%，要的是一个量级**。
//
// ## 它与原版的关系（项目记录 2026-09-18 的裁定）
//
// 「保留原版项目结构不动，另写一份新的模拟器」。所以：
//
//   - `ak_tactic/battle/*` **一行不改**，它继续是三关基线与 793 项自检的权威实现；
//   - 这一份是**另起**的，自带构建、自成一体；
//   - **判决必须逐位对齐**才有资格接班——对拍台见 `docs/tui-plan.md` 第十二节。
//
// ## 它是怎么被调用的
//
// 标准输入输出上的 **JSON 行协议**（一次进程、批量作业），不是 Python 扩展模块：
// 免掉 FFI 构建链，也能直接复用 `ak_tactic/parallel.py` 那套多进程并行。
//
// 请求（stdin 一行一个 JSON）：
//
//	{"id":1,"cmd":"ping"}
//	{"id":2,"cmd":"sim","spec":{…}}     // spec 见 wire.go，全部由 Python 侧解析好送来
//
// 应答（stdout 一行一个 JSON，与请求同序）：
//
//	{"id":1,"ok":true,"pong":{"version":"…","units":0}}
//	{"id":2,"ok":true,"verdict":{…}}
//
// **Go 侧不做任何数据源访问**：不读数据库、不联网、不做练度折算。它只把一场战斗
// 跑完——输入是「已经完全算好的数字」，输出是判决与时间线。这条边界是故意的：练度
// 折算那套东西有一整条已经验证过的 Python 链，搬过来只会多一处会漂的实现。
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"rios-sim/mechanisms"
	"runtime"
	"sort"
	"time"

	"rios-sim/mech"
	"rios-sim/progress"
)

// : 协议版本。Python 侧连上来先 `ping` 一次核对它——二进制与调用方版本不一致时，
// : 症状会是「判决微妙地对不上」，那是最难查的一类错，所以要在这里挡住。
const protocolVersion = 1

type request struct {
	ID   int             `json:"id"`
	Cmd  string          `json:"cmd"`
	Spec json.RawMessage `json:"spec,omitempty"`
	//: `load` 用：关卡查询串。既收 levelId（`main_00-01`）也收关卡号（`0-1`），
	//: 换算走 `_level_index.json`，与 `stage.py:966-980` 同口径。
	Level string `json:"level,omitempty"`
	//: `roster` 用：名册文件路径（见 `roster.go`）。
	Path string `json:"path,omitempty"`
}

type response struct {
	Status       string           `json:"status,omitempty"`
	Placeholders []mechanisms.Gap `json:"placeholders,omitempty"`
	ID           int              `json:"id"`
	OK           bool             `json:"ok"`
	Pong         *pong            `json:"pong,omitempty"`
	Verdict      json.RawMessage  `json:"verdict,omitempty"`
	//: `load` 的应答：Go 自己解析出来的关卡（见 `stage.go`）。
	Stage json.RawMessage `json:"stage,omitempty"`
	//: `enemies` 的应答：一关引用的敌人各自那一档（见 `enemy.go`）。
	Enemies json.RawMessage `json:"enemies,omitempty"`
	//: `opstats` 的应答：干员面板折算结果（见 `operator.go`）。
	OpStats json.RawMessage `json:"opstats,omitempty"`
	//: `range` 的应答：攻击范围（相对格 ＋ 绝对格，见 `range.go`）。
	Ranges json.RawMessage `json:"ranges,omitempty"`
	//: `skill` 的应答：技能状态机参数（见 `skill.go`）。
	Skills json.RawMessage `json:"skills,omitempty"`
	//: `classify` 的应答：黑板键的归类（见 `classify.go`）。
	Classes json.RawMessage `json:"classes,omitempty"`
	//: `maxhp` 的应答：生命上限加成那一行（见 `profile.go`）。
	MaxHP json.RawMessage `json:"maxhp,omitempty"`
	//: `interval` 的应答：开技能的攻击间隔那一行（见 `profile.go`）。
	Interval json.RawMessage `json:"interval,omitempty"`
	//: `panel` 的应答：同一帧的五处读数（见 `panelfold.go`）。
	Panel json.RawMessage `json:"panel,omitempty"`
	//: `roster` 的应答：练度名册（见 `roster.go`）。
	Roster json.RawMessage `json:"roster,omitempty"`
	//: `plan` 的应答：打法（见 `plan.go`）。
	Plan json.RawMessage `json:"plan,omitempty"`
	//: `path` 的应答：地面寻路（见 `stagepath.go`）。
	Paths json.RawMessage `json:"paths,omitempty"`
	//: `legs` 的应答：路线的分段计划（见 `stagelegs.go`）。
	Legs json.RawMessage `json:"legs,omitempty"`
	//: `routeplans` 的应答：按路线号索引的路线计划表（见 `etaroutes.go`）。
	RoutePlans json.RawMessage `json:"route_plans,omitempty"`
	//: `spawns` 的应答：出怪规格（见 `spawns.go`）。
	Spawns json.RawMessage `json:"spawns,omitempty"`
	//: `arrivals` 的应答：到达表（见 `arrivals.go`）。
	Arrivals json.RawMessage `json:"arrivals,omitempty"`
	//: `spots` 的应答：可部署格（见 `spots.go`）。
	Spots json.RawMessage `json:"spots,omitempty"`
	//: `candidates` 的应答：几何剪枝后的候选落位（见 `candidates.go`）。
	Candidates json.RawMessage `json:"candidates,omitempty"`
	//: `solve` 的应答：beam 搜索的结果（见 `solver.go`）。
	Solve json.RawMessage `json:"solve,omitempty"`
	//: `match_squad` 的应答：关卡感知干员匹配与开局策略（见 `squad_matcher.go`）。
	MatchSquad json.RawMessage `json:"match_squad,omitempty"`
	//: `loadout` 的应答：名册与计划合起来之后的练度（见 `loadout.go`）。
	Loadout json.RawMessage `json:"loadout,omitempty"`
	//: `stageenv` 的应答：构建规格要用的关卡静态 8 项（见 `stageenv.go`）。
	StageEnv json.RawMessage `json:"stage_env,omitempty"`
	//: `cells` 的应答：规格里的两张格表（见 `cells.go`）。
	Cells json.RawMessage `json:"cells,omitempty"`
	//: `specgo` 的应答：Go 现在能造出的那部分规格（见 `specgo.go`）。
	SpecGo json.RawMessage `json:"spec_go,omitempty"`
	//: `costbonus` 的应答：初始部署费用天赋的数额（见 `costbonus.go`）。
	CostBonus json.RawMessage `json:"cost_bonus,omitempty"`
	//: `costof` 的应答：各自练度下的部署费用（见 `deploycost.go`）。
	CostOf json.RawMessage `json:"cost_of,omitempty"`
	//: `talentbonus` 的应答：从真实天赋表算的初始部署费用数额（见 `costbonus.go`）。
	TalentBonus json.RawMessage `json:"talent_bonus,omitempty"`
	//: `specdeploys` 的应答：规格里的 `deploys` 那一串（见 `specdeploys.go`）。
	SpecDeploys json.RawMessage `json:"spec_deploys,omitempty"`
	//: ⚠ 这个键**两种形状，按命令区分**：
	//:   · `unsupported` 命令 → 一个**对象**（`GateOut`：reasons／unported／covered…）；
	//:   · `sim` 的**查询形式** → 一个**数组**（理由列表，与规格里的 `unsupported` 同形）。
	//: 为什么不给 `sim` 另起一个键：Python 侧要读的就是 `unsupported` 这个名字——
	//: 它现在读的是**规格里的同名字段**，而查询形式下规格在 Go 手里，
	//: 只能由响应带回来（见 `simquery.go` 文件头第 2 条）。
	//: ★ 这里**只能共用这一个字段**：一个 struct 里两个同 tag 的字段会被
	//: `encoding/json` **双双丢弃**（静默，两边都读不到），比冲突还难查。
	Unsupported json.RawMessage `json:"unsupported,omitempty"`
	//: `mechspec` 的应答：`mechanisms` 与 `mech_config` 两个顶层键（见 `mechspec.go`）。
	MechSpec json.RawMessage `json:"mech_spec,omitempty"`
	//: `operators` 的应答：规格里的 `operators` 那一串（见 `operators.go`）。
	//: ★ 与 `spawns` 那种「一个键装一个小对象」不同：这一段是**六个平铺的顶层键**，
	//: 判据逐键读——`operators` 是值，另五个是账（未产出清单／行使计数／分母／
	//: 入参回执／两张读取面字段表）。
	Operators json.RawMessage `json:"operators,omitempty"`
	//: Go **不产出**的那 10 个键（具名，不许静默省略）。
	Unported []string `json:"unported,omitempty"`
	//: 每个条件键**被行使了几次**——零信息量的绿要防（没送出过的键，它的
	//: 「逐位相等」是「两边都没有」这种空洞的相等）。
	Covered map[string]int `json:"covered,omitempty"`
	//: 这一次造了几份干员规格（＝ `len(operators)`，同源不重数）。
	//: 用**指针**：`omitempty` 会让 0 消失，而「一条都没造出来」正是最该被看见的
	//: 那种读数——判据拿不到 `scanned` 时无法与分母对账，会静默变成「比到 0 条」。
	Scanned *int `json:"scanned,omitempty"`
	//: 入参回执（`{plan, roster}`）：这份读数是**从哪两条路径**读出来的。
	Params json.RawMessage `json:"params,omitempty"`
	//: `_operator_spec` 读 `op` 的 29 个属性名——判据拿 `ast` 现抽一份与它**双向**比。
	ViewFields []string `json:"view_fields,omitempty"`
	//: 同一个函数读 `d` 的 3 个属性名（`position` / `direction` / `talents`）。
	DeployFields []string `json:"deploy_fields,omitempty"`
	//: `buildspec` 的应答：**一次造齐的 19 个顶层键**（见 `buildspec.go`）。
	//: 形状与上面几个不同：这里 `spec` 是那 19 个键**本身**，另四槽是账
	//: （未搬清单／行使计数／真缺哪几个键／哪个门没接）。
	BuildSpec json.RawMessage `json:"build_spec,omitempty"`
	//: `sim` 走**查询形式**（Go 自造规格）时的**规格身份**（造了几键、缺不缺、
	//: 挂了哪些机制）。理由那一栏共用上面的 `Unsupported`（见那里的说明）。
	SelfSpec json.RawMessage `json:"self_spec,omitempty"`
	Error    string          `json:"error,omitempty"`
}

// unsupportedReasons 把一份理由装成**响应里那一栏**（`sim` 查询形式用）。
//
// ★ 三态，不许压成一个值：
//
//	nil（造都造不出来）→ 返回 nil ⇒ 字段**不出现**（「闸门没跑」）
//	空表（跑过、没有理由）→ 返回 `[]`（「查过了，放行」）
//	非空 → 理由数组
//
// ⚠ 不能直接 `json.Marshal(nil slice)`：那给的是 `null`，与 `[]` 又不是一回事。
func unsupportedReasons(list []string) json.RawMessage {
	if list == nil {
		return nil
	}
	raw, err := json.Marshal(append([]string{}, list...))
	if err != nil {
		return nil
	}
	return raw
}

func marshalOrNil(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return raw
}

type pong struct {
	Version  int    `json:"version"`
	Go       string `json:"go"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Started  string `json:"started"`
	SpecDone bool   `json:"spec_done"` //: `sim` 是否已经实现（最小版本落地后为 true）
	//: 本二进制里**编译进来**的关卡特有机制名（`mech.Available()`）。
	//: Python 侧据此判断「这一关的机制能不能交给 Go 跑」，不各自维护名单。
	Mechanisms []string `json:"mechanisms"`
}

func main() {
	// 机制层的痕迹通道（见 `initMechTrace`）：`RIOS_TRACE=1` 时接上，
	// 否则 `mech.Trace` 保持 no-op。
	initMechTrace()
	// 无缓冲地一行一行应答：调用方是「发一批、收一批」的同步用法，
	// 攒着不写会让人以为进程挂住了。
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 0, 1<<20), 1<<26) // spec 可能很大（整张地图 + 波次）
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()

	started := time.Now().Format(time.RFC3339)
	enc := json.NewEncoder(out)

	for in.Scan() {
		line := in.Bytes()
		if len(line) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			_ = enc.Encode(response{OK: false,
				Error: fmt.Sprintf("请求不是合法 JSON：%v", err)})
			_ = out.Flush()
			continue
		}
		resp := handle(&req, started)
		if err := enc.Encode(resp); err != nil {
			fmt.Fprintf(os.Stderr, "写应答失败：%v\n", err)
			os.Exit(2)
		}
		_ = out.Flush()
		if err := in.Err(); err != nil && err != io.EOF {
			fmt.Fprintf(os.Stderr, "读请求失败：%v\n", err)
			os.Exit(2)
		}
	}
}

func handle(req *request, started string) response {
	return handleWithProgress(req, started, json.NewEncoder(os.Stderr))
}

// The encoder writes one complete JSON line synchronously. Solve callbacks run
// on its consumer goroutine, so progress cannot interleave within this request.
func handleWithProgress(req *request, started string, progressEncoder *json.Encoder) response {
	switch req.Cmd {
	case "ping":
		ids := mech.Available()
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		names := make([]string, 0, len(ids))
		for _, id := range ids {
			names = append(names, string(id))
		}
		return response{ID: req.ID, OK: true, Pong: &pong{
			Version: protocolVersion, Go: runtime.Version(),
			OS: runtime.GOOS, Arch: runtime.GOARCH, Started: started,
			SpecDone: true, Mechanisms: names,
		}}
	case "sim":
		// 两种入参形式（见 `simquery.go`）：**造好的规格**（旧路径，一个字没改）
		// 与**查询形式**（增量：Go 自己调 buildspec 造规格再跑）。
		// 判别**不许猜**：两种都像／都不像都具名失败。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "sim 少了 spec。两种形式都要它：旧形式＝一份造好的规格（含 stage），" +
					"查询形式＝{plan 或 roster, allow_devices, allow_skills}（关卡走 level 或 path）"}
		}
		form, sm, err := ClassifySimSpec(req.Spec)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		var spec Spec
		//: ⚠ 走查询形式时这两样**必须带到失败路径上**：Python 侧靠 `unsupported`
		//: 决定退回原版，靠它自己的清单对账。见 `simquery.go` 文件头第 2 条。
		var selfUnsupported []string
		var selfEcho *SelfSpecEcho
		if form == simFormQuery {
			s, echo, unsup, err := BuildSimSpecFromQuery(req.Level, req.Path, req.Spec, sm)
			if err != nil {
				//: 失败也要把**已知的理由**带回去（造不出来时 unsup 可能是 nil）。
				return response{ID: req.ID, OK: false, Error: err.Error(),
					Unsupported: unsupportedReasons(unsup)}
			}
			spec, selfUnsupported, selfEcho = *s, unsup, &echo
		} else {
			if err := json.Unmarshal(req.Spec, &spec); err != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("spec 解析失败（按造好的规格解）：%v", err)}
			}
		}
		verdict, err := runSim(&spec)
		if err != nil {
			// **宁可什么都不回，也不回一个残缺的判决**：对拍台把「这一局不支持」
			// 当成失败，把「缺了机制的结果」当成通过，后者才是真危险。
			resp := response{ID: req.ID, OK: false, Error: err.Error()}
			var incomplete *mechanisms.IncompleteError
			if errors.As(err, &incomplete) {
				resp.Status = "incomplete"
				resp.Placeholders = incomplete.Placeholders
			}
			if form == simFormQuery {
				resp.Unsupported = unsupportedReasons(selfUnsupported)
				resp.SelfSpec = marshalOrNil(selfEcho)
			}
			return resp
		}
		raw, err := json.Marshal(verdict)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("判决序列化失败：%v", err)}
		}
		resp := response{ID: req.ID, Status: "complete", OK: true, Verdict: raw}
		if form == simFormQuery {
			resp.Unsupported = unsupportedReasons(selfUnsupported)
			resp.SelfSpec = marshalOrNil(selfEcho)
		}
		return resp
	case "load":
		// 丙阶段一：**Go 自己读关卡数据**，不经 Python 的规格。
		// 这是把取数链搬进 Go 的第一块，见 `stage.go` 的文件头。
		if req.Level == "" {
			return response{ID: req.ID, OK: false,
				Error: "load 少了 level（给 levelId，如 main_00-01，或关卡号，如 0-1）"}
		}
		st, err := LoadStage(req.Level)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(st)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("关卡序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Stage: raw}
	case "enemies":
		// 丙阶段二：**Go 自己读敌人库**，逐档合并后取这一关引用的那几档。
		if req.Level == "" {
			return response{ID: req.ID, OK: false,
				Error: "enemies 少了 level（给关卡，如 main_00-01）"}
		}
		lid, refs, err := EnemiesForStage(req.Level)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(map[string]any{"level_id": lid, "refs": refs})
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("敌人序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Enemies: raw}
	case "opstats":
		// 丙阶段三：**Go 自己折算干员面板**。`spec` 收一个配置或一批配置。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "opstats 少了 spec（一个配置或一批配置的数组）"}
		}
		var list []OperatorCalcConfig
		if err := json.Unmarshal(req.Spec, &list); err != nil {
			var one OperatorCalcConfig
			if err2 := json.Unmarshal(req.Spec, &one); err2 != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("spec 既不是配置数组也不是单个配置：%v", err2)}
			}
			list = []OperatorCalcConfig{one}
		}
		results := make([]*OperatorStats, 0, len(list))
		for _, c := range list {
			st, err := OperatorStatsFor(c, "round")
			if err != nil {
				return response{ID: req.ID, OK: false, Error: err.Error()}
			}
			results = append(results, st)
		}
		raw, err := json.Marshal(results)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("面板序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, OpStats: raw}
	case "range":
		// 丙阶段三·第十一批：**Go 自己读范围表**并做旋转/平移。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "range 少了 spec（一批 {code,direction,x,y}）"}
		}
		var qs []RangeQuery
		if err := json.Unmarshal(req.Spec, &qs); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是范围查询数组：%v", err)}
		}
		res, err := RangeFor(qs)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(res)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("范围序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Ranges: raw}
	case "skill":
		// 丙阶段四：**Go 自己读技能元数据**（状态机那一半）。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "skill 少了 spec（一批 {skill_id,level}）"}
		}
		var qs []struct {
			SkillID string `json:"skill_id"`
			Level   int    `json:"level"`
		}
		if err := json.Unmarshal(req.Spec, &qs); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是技能查询数组：%v", err)}
		}
		out := make([]*SkillMeta, 0, len(qs))
		for _, q := range qs {
			m, err := SkillMetaFor(q.SkillID, q.Level)
			if err != nil {
				return response{ID: req.ID, OK: false, Error: err.Error()}
			}
			out = append(out, m)
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("技能序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Skills: raw}
	case "maxhp":
		// 丙阶段四·第九批：生命上限加成那一行（纯函数，见 `profile.go`）。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "maxhp 少了 spec（一批 {base,cur,pct}）"}
		}
		var qs []struct {
			Base float64 `json:"base"`
			Cur  float64 `json:"cur"`
			Pct  float64 `json:"pct"`
		}
		if err := json.Unmarshal(req.Spec, &qs); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是参数数组：%v", err)}
		}
		vals := make([]float64, 0, len(qs))
		for _, q := range qs {
			vals = append(vals, MaxHPAfterBonus(q.Base, q.Cur, q.Pct))
		}
		raw, err := json.Marshal(vals)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, MaxHP: raw}
	case "interval":
		// 丙阶段四·第十批：开技能的攻击间隔那一行（纯函数，见 `profile.go`）。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "interval 少了 spec（一批 {baseIv,baseSpd,ivBuff,spdBuff}）"}
		}
		var qs []struct {
			BaseIv  float64 `json:"base_iv"`
			BaseSpd float64 `json:"base_spd"`
			IvBuff  float64 `json:"iv_buff"`
			SpdBuff float64 `json:"spd_buff"`
		}
		if err := json.Unmarshal(req.Spec, &qs); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是参数数组：%v", err)}
		}
		vals := make([]float64, 0, len(qs))
		for _, q := range qs {
			vals = append(vals,
				AttackInterval(q.BaseIv, q.BaseSpd, q.IvBuff, q.SpdBuff))
		}
		raw, err := json.Marshal(vals)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Interval: raw}
	case "panel":
		// 丙阶段四·第十一批：同一帧的五处读数（纯函数，见 `panelfold.go`）。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "panel 少了 spec（一批 PanelState）"}
		}
		var qs []PanelState
		if err := json.Unmarshal(req.Spec, &qs); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是状态数组：%v", err)}
		}
		out := make([]PanelReadings, 0, len(qs))
		for _, q := range qs {
			out = append(out, FoldPanel(q))
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Panel: raw}
	case "roster":
		// 丙阶段四·第十二批：Go 直读练度名册（见 `roster.go`）。
		if req.Path == "" {
			return response{ID: req.ID, OK: false,
				Error: "roster 少了 path（名册文件路径）"}
		}
		rr, err := ReadRoster(req.Path)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(rr)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Roster: raw}
	case "plan":
		// 丙阶段四·第十三批：Go 直读打法（见 `plan.go`）。
		if req.Path == "" {
			return response{ID: req.ID, OK: false,
				Error: "plan 少了 path（打法文件路径）"}
		}
		pp, err := ReadPlan(req.Path)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(pp)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Plan: raw}
	case "loadout":
		// 丙阶段四·第十四批：名册与计划合起来的练度解析（见 `loadout.go`）。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "loadout 少了 spec（{plan, roster}）"}
		}
		var q struct {
			Plan   string `json:"plan"`
			Roster string `json:"roster"`
		}
		if err := json.Unmarshal(req.Spec, &q); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是 {plan, roster}：%v", err)}
		}
		if q.Plan == "" {
			return response{ID: req.ID, OK: false, Error: "loadout 少了 plan 路径"}
		}
		pp, err := ReadPlan(q.Plan)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		var rs RosterRead
		if q.Roster != "" {
			if rs, err = ReadRoster(q.Roster); err != nil {
				return response{ID: req.ID, OK: false, Error: err.Error()}
			}
		}
		out := make([]LoadoutEntry, 0, len(pp.Deploys))
		for _, d := range pp.Deploys {
			e, err := ResolveLoadout(d, rs)
			if err != nil {
				return response{ID: req.ID, OK: false, Error: err.Error()}
			}
			out = append(out, e)
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Loadout: raw}
	case "stageenv":
		// 丙阶段四·第十六批：构建规格要用的关卡静态 8 项（见 `stageenv.go`）。
		// 这是「Go 自己构造规格」的第一块——`build_spec` 19 个顶层键里
		// 不依赖 sim／干员／机制的那 8 个。
		if req.Level == "" && req.Path == "" {
			return response{ID: req.ID, OK: false,
				Error: "stageenv 少了 level（给 levelId 或关卡号）或 path（关卡 JSON）"}
		}
		difficulty := "NORMAL"
		if len(req.Spec) > 0 {
			var q struct {
				Difficulty string `json:"difficulty"`
			}
			if err := json.Unmarshal(req.Spec, &q); err != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("spec 不是 {difficulty}：%v", err)}
			}
			if q.Difficulty != "" {
				difficulty = q.Difficulty
			}
		}
		envOut, err := LoadStageEnv(req.Level, difficulty)
		if req.Path != "" {
			//: 合成关卡（判据用）走这条路：它不在关卡索引里。
			envOut, err = LoadStageEnvFile(req.Path, difficulty)
		}
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(envOut)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, StageEnv: raw}
	case "cells":
		// 丙阶段四·第十七批：规格里的两张格表——防守点格与高台格（见 `cells.go`）。
		if req.Level == "" {
			return response{ID: req.ID, OK: false,
				Error: "cells 少了 level（给 levelId 或关卡号）"}
		}
		ct, err := CellsOf(req.Level)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(ct)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Cells: raw}
	case "specgo":
		// 丙阶段四·第十八批：Go 自己造规格的骨架（见 `specgo.go`）。
		if req.Level == "" {
			return response{ID: req.ID, OK: false,
				Error: "specgo 少了 level（给 levelId 或关卡号）"}
		}
		var sq struct {
			Difficulty string  `json:"difficulty"`
			MaxTime    float64 `json:"max_time"`
			Plan       string  `json:"plan"`
			Roster     string  `json:"roster"`
		}
		if len(req.Spec) > 0 {
			if err := json.Unmarshal(req.Spec, &sq); err != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("spec 不是 {difficulty,max_time,plan,roster}：%v", err)}
			}
		}
		sp, err := BuildSpecPart(req.Level, sq.Difficulty, sq.MaxTime,
			sq.Plan, sq.Roster)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(sp)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, SpecGo: raw}
	case "costbonus":
		// 丙阶段四·第二十批：初始部署费用天赋（见 `costbonus.go`）。
		// spec = 一批「一次求解」的入参，每项是全队的天赋黑板列表。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "costbonus 少了 spec（一批 {boards:[{键:值}]}）"}
		}
		var qs []struct {
			Boards []map[string]float64 `json:"boards"`
		}
		if err := json.Unmarshal(req.Spec, &qs); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是参数数组：%v", err)}
		}
		vals := make([]float64, 0, len(qs))
		for _, q := range qs {
			vals = append(vals, SquadCostBonus(q.Boards))
		}
		raw, err := json.Marshal(vals)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, CostBonus: raw}
	case "costof":
		// 丙阶段四·第二十一批：部署费用（见 `deploycost.go`）。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "costof 少了 spec（一批 OperatorCalcConfig）"}
		}
		var cfgs []OperatorCalcConfig
		if err := json.Unmarshal(req.Spec, &cfgs); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是参数数组：%v", err)}
		}
		vals := make([]int, 0, len(cfgs))
		for _, c := range cfgs {
			n, err := CostOf(c)
			if err != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("%s：%v", c.CharID, err)}
			}
			vals = append(vals, n)
		}
		raw, err := json.Marshal(vals)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, CostOf: raw}
	case "talentbonus":
		// 丙阶段四·第二十二批：从**真实天赋表**算初始部署费用数额（见 `costbonus.go`）。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "talentbonus 少了 spec（一批 {char_id,elite,level,potential}）"}
		}
		var qs []struct {
			CharID    string `json:"char_id"`
			Elite     int    `json:"elite"`
			Level     int    `json:"level"`
			Potential int    `json:"potential"`
		}
		if err := json.Unmarshal(req.Spec, &qs); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是参数数组：%v", err)}
		}
		vals := make([]float64, 0, len(qs))
		for _, q := range qs {
			n, err := TalentCostBonus(q.CharID, q.Elite, q.Level, q.Potential)
			if err != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("%s：%v", q.CharID, err)}
			}
			vals = append(vals, n)
		}
		raw, err := json.Marshal(vals)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, TalentBonus: raw}
	case "specdeploys":
		// 丙阶段四·第二十三批：规格里的 `deploys` 那一串（见 `specdeploys.go`）。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "specdeploys 少了 spec（{plan, roster}）"}
		}
		var dq struct {
			Plan   string `json:"plan"`
			Roster string `json:"roster"`
		}
		if err := json.Unmarshal(req.Spec, &dq); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是 {plan, roster}：%v", err)}
		}
		if dq.Plan == "" {
			return response{ID: req.ID, OK: false, Error: "specdeploys 少了 plan 路径"}
		}
		ds, err := BuildDeploysFor(dq.Plan, dq.Roster)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(ds)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, SpecDeploys: raw}
	case "path":
		// 丙阶段四·第二十六批：地面寻路（见 `stagepath.go`）。
		if req.Level == "" {
			return response{ID: req.ID, OK: false,
				Error: "path 少了 level（给 levelId 或关卡号）"}
		}
		var pq []PathQuery
		if err := json.Unmarshal(req.Spec, &pq); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是寻路数组：%v", err)}
		}
		paths, err := GroundPaths(req.Level, pq)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(paths)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Paths: raw}
	case "legs":
		// 丙阶段四·第二十七批：路线分段计划（见 `stagelegs.go`）。
		// `spec` 是**路线号数组**（`routes` 数组下标），应答与它一一对应。
		if req.Level == "" {
			return response{ID: req.ID, OK: false,
				Error: "legs 少了 level（给 levelId 或关卡号）"}
		}
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "legs 少了 spec（一批路线号）"}
		}
		var idx []int
		if err := json.Unmarshal(req.Spec, &idx); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是路线号数组：%v", err)}
		}
		legs, err := RouteLegsOf(req.Level, idx)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(legs)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Legs: raw}
	case "routeplans":
		// 丙阶段四·第二十九批：路线计划表（`eta.route_plans`，见 `etaroutes.go`）。
		// 关卡走 req.Level 或 req.Path（合成关卡），与 `stageenv` 同一口径。
		var rq RoutePlansQuery
		if len(req.Spec) > 0 {
			if err := json.Unmarshal(req.Spec, &rq); err != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("routeplans 的 spec 解不开：%v", err)}
			}
		}
		out, err := RoutePlansOf(req.Level, req.Path, rq.Difficulty)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, RoutePlans: raw}
	case "arrivals":
		// 到达表（`eta.enemy_arrivals` ＋ `ArrivalIndex`，见 `arrivals.go`）。
		// 关卡走 req.Level 或 req.Path（合成关卡），与 `routeplans`／`spawns` 同口径。
		var aq ArrivalsQuery
		if len(req.Spec) > 0 {
			if err := json.Unmarshal(req.Spec, &aq); err != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("arrivals 的 spec 解不开：%v", err)}
			}
		}
		aout, err := ArrivalsOf(req.Level, req.Path, aq.Difficulty, aq.SpeedScale,
			aq.Cells)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(aout)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Arrivals: raw}
	case "spots":
		// 可部署格（`stage.py:141/147` 的 `melee_spots` / `ranged_spots`，见 `spots.go`）。
		// 关卡走 req.Level 或 req.Path（合成关卡），与 `arrivals` 同口径。
		var sq SpotsQuery
		if len(req.Spec) > 0 {
			if err := json.Unmarshal(req.Spec, &sq); err != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("spots 的 spec 解不开：%v", err)}
			}
		}
		sout, err := SpotsOf(req.Level, req.Path, sq.Difficulty)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(sout)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Spots: raw}
	case "candidates":
		// 几何剪枝后的候选落位（`search.candidates_for`，见 `candidates.go`）。
		// 关卡走 req.Level 或 req.Path（合成关卡）；名册走 spec.roster（**一个路径**）——
		// 桥那边只送 5 个字段，而这一层要 potential 与 module 才算得对攻击力。
		var cq CandidatesQuery
		if len(req.Spec) > 0 {
			if err := json.Unmarshal(req.Spec, &cq); err != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("candidates 的 spec 解不开：%v", err)}
			}
		}
		cout, err := CandidatesFor(req.Level, req.Path, cq.Difficulty, cq)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(cout)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Candidates: raw}
	case "match_squad":
		var q SquadMatchQuery
		if len(req.Spec) > 0 {
			if err := json.Unmarshal(req.Spec, &q); err != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("match_squad 的 spec 解不开：%v", err)}
			}
		}
		if q.Roster == "" && req.Path != "" {
			q.Roster = req.Path
		}
		mout, err := MatchSquadByLevel(req.Level, "", q)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(mout)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, MatchSquad: raw}
	case "solve":
		// Beam 搜索（`search.Searcher.search`，见 `solver.go`）。一层一层加人，
		// 每层整批跑模拟、按 rank 排序、截 beam。**同进程**跑 `runSim` ——
		// Python 那边是每个 worker 起一个引擎进程，这里省掉进程与 IPC 两笔开销。
		var q SolveQuery
		if len(req.Spec) > 0 {
			if err := json.Unmarshal(req.Spec, &q); err != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("solve 的 spec 解不开：%v", err)}
			}
		}
		sout, err := SolveWithProgress(req.Level, req.Path, q, func(s progress.Snapshot) {
			s.RequestID = req.ID
			if progressEncoder != nil {
				_ = progressEncoder.Encode(struct {
					Type     string            `json:"type"`
					Progress progress.Snapshot `json:"progress"`
				}{Type: "solve_progress", Progress: s})
			}
		})
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(sout)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Solve: raw}
	case "spawns":
		// 丙阶段四·第三十批：出怪规格（`simgo/spec.py::_spawn_spec`，见 `spawns.go`）。
		// 关卡走 req.Level 或 req.Path（合成关卡）。**不吃计划**——出怪表是关卡数据。
		var sq SpawnsQuery
		if len(req.Spec) > 0 {
			if err := json.Unmarshal(req.Spec, &sq); err != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("spawns 的 spec 解不开：%v", err)}
			}
		}
		out, err := SpawnsOf(req.Level, req.Path, sq.Difficulty, sq.P3RArmed)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Spawns: raw}
	case "unsupported":
		// 丙阶段四·第二十八批：规格闸门（`simgo/spec.py::unsupported_reasons`）。
		// 关卡走 req.Level 或 req.Path（合成关卡），与 `stageenv` 同一口径。
		var gq GateQuery
		if len(req.Spec) > 0 {
			if err := json.Unmarshal(req.Spec, &gq); err != nil {
				return response{ID: req.ID, OK: false,
					Error: fmt.Sprintf("spec 不是 {plan,roster,difficulty,allow_devices,allow_skills}：%v", err)}
			}
		}
		gout, err := UnsupportedGate(req.Level, req.Path, gq)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(gout)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Unsupported: raw}
	case "mechspec":
		// 丙阶段四·第三十一批：`mechanisms` 与 `mech_config` 两个顶层键
		// （见 `mechspec.go`）。口径是**关卡 ＋ 难度，不吃计划**。
		mq, err := ParseMechQuery(req.Spec)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		mout, err := MechSpecBuild(req.Level, req.Path, mq)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(mout)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, MechSpec: raw}
	case "operators":
		// 丙阶段四·第三十二批：规格里的 `operators` 那一串（见 `operators.go`）。
		// 口径与 `specdeploys` 同形：`spec` 是 `{plan, roster}`，
		// 顺序与它**同一份**（两个键在原版是同一个循环里的两次 append）。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "operators 少了 spec（{plan, roster}）"}
		}
		var oq struct {
			Plan   string `json:"plan"`
			Roster string `json:"roster"`
			//: `heal_mode`（缺省 `range`）——只影响 `regen_aura.strict` 那一位。
			HealMode string `json:"heal_mode,omitempty"`
		}
		if err := json.Unmarshal(req.Spec, &oq); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是 {plan, roster}：%v", err)}
		}
		if oq.Plan == "" {
			return response{ID: req.ID, OK: false, Error: "operators 少了 plan 路径"}
		}
		bundle, err := BuildOperatorsFor(oq.Plan, oq.Roster, oq.HealMode)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		oraw, err := json.Marshal(bundle.Operators)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		praw, err := json.Marshal(bundle.Params)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true,
			Operators: oraw, Placeholders: bundle.Placeholders, Unported: bundle.Unported, Covered: bundle.Covered,
			Scanned: &bundle.Scanned, Params: praw,
			ViewFields: bundle.ViewFields, DeployFields: bundle.DeployFields}
	case "buildspec":
		// 丙阶段四·第三十五批：**单一入口** —— 一次造齐 `build_spec` 的 19 个顶层键
		// （见 `buildspec.go`）。它只接线、不重算：每个键调各自那批已过对拍的函数。
		bq, err := ParseSpecRequest(req.Spec)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		bout, err := BuildSpecFull(req.Level, req.Path, bq)
		if err != nil {
			return response{ID: req.ID, OK: false, Error: err.Error()}
		}
		raw, err := json.Marshal(bout)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, BuildSpec: raw}
	case "classify":
		// 丙阶段四·第五批：黑板键的归类（**只查表 ＋ 拆变体**，
		// `_classify` 的降级序列本轮未接，见 `classify.go` 文件头）。
		if len(req.Spec) == 0 {
			return response{ID: req.ID, OK: false,
				Error: "classify 少了 spec（一批键名）"}
		}
		var keys []string
		if err := json.Unmarshal(req.Spec, &keys); err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("spec 不是键名数组：%v", err)}
		}
		outs := make([]KeyClass, 0, len(keys))
		for _, k := range keys {
			outs = append(outs, ClassifyKey(k))
		}
		raw, err := json.Marshal(outs)
		if err != nil {
			return response{ID: req.ID, OK: false,
				Error: fmt.Sprintf("归类序列化失败：%v", err)}
		}
		return response{ID: req.ID, OK: true, Classes: raw}
	default:
		return response{ID: req.ID, OK: false,
			Error: fmt.Sprintf(
				"不认识的命令：%q（支持 ping / sim / load / enemies / opstats / range / skill / classify / path / legs）",
				req.Cmd)}
	}
}
