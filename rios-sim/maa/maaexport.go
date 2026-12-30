// Package maa 把一份打法（`core.PlayPlan`）编译成 MAA copilot JSON。
//
// 它是 `ak_tactic/maa_export.py`（Python，488 行）的 Go 侧对应实现。
// Python 不是协议真值；黄金夹具用于共同可表达子集的排版回归。
// H3 时序/技能拒绝和 H5 未知模组拒绝是明确的安全边界，不为对拍绿而回退。
//
// 官方协议：<https://docs.maa.plus/zh-cn/protocol/copilot-schema.html>
//
// # 四处口径，都是查文档或实测定下来的，别凭直觉改
//
// 一、`stage_name` 用 **levelId**，不是 code。文档原文说「关卡中文名、code、
// stageId、levelId 等，只要能保证唯一均可」，而 code 恰恰不唯一（`SR-EX-8`
// 同时指着普通版与它的四星版）⇒ 选唯一的那个。
//
// 二、`module` 编号取的是模组**类型字母**：`X`→1、`Y`→2、`A`→3、`D`→4、`B`→5
// （MAA 文档「1-5 依次对应 χ、γ、α、Δ、β」）。原项目写的是 `{"X":1,"Y":2,"Z":3}`，
// 两处错：`Z` 在 905 条模组里一次都没出现（死项），而 `D` 漏了 —— 漏掉会让
// 那 6 条普通专属模组的要求被静默丢弃（实测分布：X 301 / Y 181 / A 20 / D 6 /
// B 1 / NULL 396 / Z 0）。
//
// 三、**没有生效模组时整个省略 `module` 键**。文档说「0 表示不使用模组」，
// 但博士实机确认写 `0` 会让整份作业不被识别（不是忽略这一条，是文件作废）。
// 省略 = 不作要求，在两种读法下都安全 ⇒ 取安全的那一侧。
//
// 四、`difficulty` 按关卡索引的 difficulty 填：`NORMAL`→1、`FOUR_STAR`→2、其余 0
// （0 时该键整个消失）。
//
// # 与 Python 的分道扬镳（**登记在案，不是 bug**）
//
// 干员练度取不到时（名册里没有这名干员、或名册为 nil），**Go 写 0，Python 印
// None**（`null` 与 `精None None  潜None`）。这是博士 2026-09-26 的裁定二：
// 练度取不到就写 0。⇒ 退化路径那条逐字节对拍**红是对的**，
// 判据按「Go 写 0 ∧ Python 印 None」记作登记分歧（见 `maaexport_test.go`）。
//
// # 取数面与渲染面分开
//
// 只有 `maaexport_db.go` 碰 sqlite（`ModuleTable` / `SkillUsage`）；
// 本文件的 `UsedOperators*` 与 `ToMaa` 拿到的都是**已经取好的**表与句柄。
// 这样渲染面可以纯函数式地测（喂一张手搭的表即可），也便于日后把取数面
// 搬去别处 —— 引擎二进制不该替数据层付体积（迁移图 §7.4）。
package maa

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"rios-sim/core"
)

// ErrNoDeploys 是「这份打法里一个部署都没有」——导出没有意义。
// 对应 Python 的 `MaaExportError`（那一侧只在这一处抛）。
var ErrNoDeploys = errors.New("这份打法里一个部署都没有，导出没有意义")

// 本轮只支持纯 nil-time 顺序自动部署；不能表达的计划必须失败，而非丢弃时序。
var (
	ErrExplicitDeployTime = errors.New("MAA 导出不支持显式部署时刻")
	ErrManualSkills       = errors.New("MAA 导出不支持手动技能计划")
	ErrRetreatTiming      = errors.New("MAA 导出不支持撤退时序")
	ErrAutoSkillFidelity  = errors.New("MAA 导出无法保真每次部署的 AutoSkill/技能设置")
	ErrModuleRequirement  = errors.New("MAA 导出无法解析有效模组要求")
)

// ModuleSlots 是模组类型字母 → MAA 的 `module` 编号。见包文档第二节。
var ModuleSlots = map[string]int{"X": 1, "Y": 2, "A": 3, "D": 4, "B": 5}

// DifficultyCodes 是关卡索引的 difficulty → MAA 的 difficulty。见包文档第四节。
var DifficultyCodes = map[string]int{"NORMAL": 1, "FOUR_STAR": 2, "EASY": 0}

// DifficultyCode 复刻 `difficulty_code`（`:200-202`）：strip、upper、查不到给 0。
func DifficultyCode(s string) int { return DifficultyCodes[strings.ToUpper(strings.TrimSpace(s))] }

// ---------------------------------------------------------------- 逐项判定

// ModuleInfo 是 `module` 表里用得上的三列。空串表示「没有这一项」。
type ModuleInfo struct {
	ModuleID  string
	Name      string // uniEquipName，游戏里显示的那个名字（如「记忆残页」）
	TypeName2 string // 类型字母 X/Y/A/D/B；证章为空
}

// moduleType 复刻 `module_type`：id 空或不在表里 ⇒ nil。
//
// ⚠ **别解析 id 里的数字**：`uniequip_00N_xxx` 的 N 只是全表序号 ——
// 赤刃明霄陈 `uniequip_002_chen3` 是 X、圣聆初雪 `uniequip_002_sbell2` 是 Y，
// N 同为 2 而型别不同。
func moduleType(tbl map[string]ModuleInfo, moduleID *string) *string {
	if moduleID == nil || *moduleID == "" {
		return nil
	}
	t, ok := tbl[*moduleID]
	if !ok {
		return nil
	}
	letter := strings.ToUpper(strings.TrimSpace(t.TypeName2))
	if letter == "" {
		return nil
	}
	return &letter
}

// moduleName 复刻 `module_name`：取 `uniEquipName`，取不到给 nil。
func moduleName(tbl map[string]ModuleInfo, moduleID *string) *string {
	if moduleID == nil || *moduleID == "" {
		return nil
	}
	t, ok := tbl[*moduleID]
	if !ok {
		return nil
	}
	name := strings.TrimSpace(t.Name)
	if name == "" {
		return nil
	}
	return &name
}

// ModuleType / ModuleName / ModuleSlot 是上面两个函数的导出形态，供界面直接调用。
func ModuleType(tbl map[string]ModuleInfo, moduleID *string) *string {
	return moduleType(tbl, moduleID)
}

// ModuleName 见 moduleName。
func ModuleName(tbl map[string]ModuleInfo, moduleID *string) *string {
	return moduleName(tbl, moduleID)
}

// ModuleSlot 复刻 `module_slot`：模组 id → MAA 的 module 编号。
//
// **返回 nil 时调用方必须把 `module` 键整个省略**，不能写 0（见包文档第三节）。
func ModuleSlot(tbl map[string]ModuleInfo, moduleID *string) *int {
	t := moduleType(tbl, moduleID)
	if t == nil {
		return nil
	}
	n, ok := ModuleSlots[*t]
	if !ok {
		return nil
	}
	return &n
}

// validateModule distinguishes a known non-effective badge from missing data.
// Empty type is accepted only on an existing table row; unknown IDs/types fail.
func validateModule(tbl map[string]ModuleInfo, id *string) error {
	if id == nil || *id == "" {
		return nil
	}
	info, ok := tbl[*id]
	if !ok {
		return fmt.Errorf("%w：module=%q 不在模组表中", ErrModuleRequirement, *id)
	}
	typ := strings.ToUpper(strings.TrimSpace(info.TypeName2))
	if typ == "" {
		return nil
	}
	if _, ok := ModuleSlots[typ]; !ok {
		return fmt.Errorf("%w：module=%q type=%q 无 MAA 映射", ErrModuleRequirement, *id, info.TypeName2)
	}
	return nil
}

// ---------------------------------------------------------------- 用了哪些干员

// pickStr 复刻 `_pick`：打法自带的优先，退回名册。两者都没有 ⇒ nil。
func pickStr(a, b *string) *string {
	if a != nil {
		return a
	}
	return b
}

// pickInt 同 pickStr，整数版。
func pickInt(a, b *int) *int {
	if a != nil {
		return a
	}
	return b
}

// pickFloat 同 pickStr，浮点版。
func pickFloat(a, b *float64) *float64 {
	if a != nil {
		return a
	}
	return b
}

// UsedOperator 是「这份打法用到的某一名干员」及其练度要求。
//
// 字段与 Python `used_operators` 的字典**逐一对应**。其中 `ModuleName` /
// `ModuleType` / `ModuleLevel` 是给人看的（结果屏与 `doc.details` 都走 `ModText`），
// 进机器字段的只有 `ModuleSlot` —— 见 `ToMaa`：它逐键组装，多出来的键不会漏进 JSON。
type UsedOperator struct {
	Name       string
	Position   [2]int
	Direction  string
	Skill      int
	Mastery    int
	SkillLevel int
	// ⚠ Elite / Level / Potential 在本实现里**不会是 nil**：名册那侧的类型是
	// 非指针整数，取不到就是 0（裁定二）。这里保留指针是为了与 Python 的
	// `None` 语义对齐、也为了 `requirements` 的 null 分支有地方落。
	Elite      *int
	Level      *int
	Potential  *int
	Trust      *float64
	Module     *string
	ModuleName *string
	ModuleType *string
	ModuleSlot *int
	// ⚠ ModuleLevel 在名册缺这个键时 Python 给 None、Go 给 0（0 与 None 在
	// `ModText` 里同样渲染成 `-`，所以只有直接 dump 这个结构体才看得出差别）。
	ModuleLevel *int
	Time        *float64
}

// UsedOperators 按部署顺序列出这份打法用到的干员及其练度要求。
//
// `roster` 可以为 nil（Python 的 `roster=None` 那条退化路）。
// 调用方须先取好有效模组所需表，或确认没有有效模组 ID。
// 已部署干员的有效 ID 不在表内/类型未映射时具名失败，不退化为无模组。
// ToMaa 先统一解析有效值，再按部署需求惰性加载。
func UsedOperators(plan core.PlayPlan, roster *core.RosterRead,
	tbl map[string]ModuleInfo) ([]UsedOperator, error) {
	ops, err := resolveUsedTraining(plan, roster)
	if err != nil {
		return nil, err
	}
	return hydrateModules(ops, tbl)
}

func resolveUsedTraining(plan core.PlayPlan, roster *core.RosterRead) ([]UsedOperator, error) {
	ops := resolveUsedOperators(plan, roster)
	var catalog *core.SkillCatalog
	for i := range ops {
		dep := plan.Deploys[i]
		var entry *core.RosterEntry
		if roster != nil {
			for j := range roster.Entries {
				if roster.Entries[j].Name == dep.Operator {
					entry = &roster.Entries[j]
					break
				}
			}
		}
		if catalog == nil {
			var err error
			catalog, err = core.LoadSkillCatalog()
			if err != nil {
				return nil, err
			}
		}
		cid := ""
		if entry != nil {
			cid = entry.CharID
		}
		if cid == "" {
			// Saved self-contained plans identify a character by its in-game name.
			for id, raw := range catalog.Characters {
				var c struct {
					Name string `json:"name"`
				}
				if json.Unmarshal(raw, &c) == nil && c.Name == dep.Operator {
					if cid != "" {
						return nil, fmt.Errorf("%s名称对应多个形态，导出需要名册charId", dep.Operator)
					}
					cid = id
				}
			}
		}
		slot, level, mastery, err := catalog.Resolve(dep, entry, cid)
		if err != nil {
			return nil, fmt.Errorf("%s技能练度：%w", dep.Operator, err)
		}
		ops[i].Skill, ops[i].SkillLevel, ops[i].Mastery = slot, level, mastery
	}
	return ops, nil
}

func resolveUsedOperators(plan core.PlayPlan, roster *core.RosterRead) []UsedOperator {
	byName := map[string]core.RosterEntry{}
	if roster != nil {
		for _, e := range roster.Entries {
			byName[e.Name] = e
		}
	}
	out := make([]UsedOperator, 0, len(plan.Deploys))
	for _, dep := range plan.Deploys {
		entry := byName[dep.Operator] // 名册里没有 ⇒ 零值
		mod := pickStr(dep.Module, entry.Module)
		trust := dep.Trust
		if trust == nil {
			trust = entry.Trust
		}
		out = append(out, UsedOperator{
			Name:      dep.Operator,
			Position:  dep.Position,
			Direction: dep.Direction,
			Skill:     dep.Skill,
			// 此处先保留请求值；resolveUsedTraining统一按名册真值解析并校验冲突。
			Mastery: dep.Mastery,
			// 裁定二：取不到写 0（Python 写 None）。见包文档。
			Elite:       pickInt(dep.Elite, &entry.Elite),
			Level:       pickInt(dep.Level, &entry.Level),
			Potential:   pickInt(dep.Potential, &entry.Potential),
			Trust:       trust,
			Module:      mod,
			ModuleLevel: pickInt(dep.ModuleLevel, &entry.ModuleLevel),
			Time:        dep.Time,
		})
	}
	return out
}

func hydrateModules(ops []UsedOperator, tbl map[string]ModuleInfo) ([]UsedOperator, error) {
	for i := range ops {
		op := &ops[i]
		if err := validateModule(tbl, op.Module); err != nil {
			return nil, fmt.Errorf("deploy[%d] %s：%w", i, op.Name, err)
		}
		op.ModuleName = moduleName(tbl, op.Module)
		op.ModuleType = moduleType(tbl, op.Module)
		op.ModuleSlot = ModuleSlot(tbl, op.Module)
	}
	return ops, nil
}

// ModText 是一模组一格：`无` / `记忆残页 X 3` —— **模组名 类型字母 等级**。
//
// 两种「没有生效模组」都写 `无`：`module` 为空，或者名册记的是 `uniequip_001_*`
// 那枚**证章**（`typeName2` 为空）。证章不是模组，MAA 那侧同样是整键省略。
// 等级记不到（OperBox 名册没有模组等级）写 `-`，不编一个数。
func ModText(op UsedOperator) string {
	if op.Module == nil || *op.Module == "" || op.ModuleType == nil || *op.ModuleType == "" {
		return "无"
	}
	name := *op.Module
	if op.ModuleName != nil && *op.ModuleName != "" {
		name = *op.ModuleName
	}
	lv := "-"
	if op.ModuleLevel != nil && *op.ModuleLevel != 0 {
		lv = strconv.Itoa(*op.ModuleLevel)
	}
	return fmt.Sprintf("%s %s %s", name, *op.ModuleType, lv)
}

// levelText 复刻 report 那一列：None ⇒ `-`。
//
// ⚠ 在本实现里它几乎总不走 `-` 那一支 —— 练度取不到是 0 而不是空（裁定二）。
// 留着这一支是为了与 Python 的排版逐字对齐，且 `time` 那列仍会用到同样的写法。
func levelText(p *int) string {
	if p == nil {
		return "-"
	}
	return strconv.Itoa(*p)
}

// OperatorsReport 是「这份作业用了哪些干员」的人读表，返回**逐行**（不含表头之外的说明）。
//
// 导出写进 `doc.details`、界面显示在结果屏，用的是同一份文字 ——
// 两处各写一遍必然会漂。
func OperatorsReport(ops []UsedOperator) []string {
	if len(ops) == 0 {
		return []string{"（这份打法里没有部署任何干员）"}
	}
	lines := []string{
		"| # | 干员 | 落位 | 朝向 | 技能 | 精英 | 等级 | 潜能 | 模组 | 部署 |",
		"|---|---|---|---|---|---|---|---|---|---|",
	}
	for i, op := range ops {
		skill := "—"
		if op.Skill != 0 {
			skill = strconv.Itoa(op.Skill)
		}
		if op.Mastery != 0 {
			skill += "（专" + strconv.Itoa(op.Mastery) + "）"
		}
		t := "-"
		if op.Time != nil {
			t = fmt.Sprintf("%.0fs", *op.Time)
		}
		lines = append(lines, fmt.Sprintf(
			"| %d | %s | (%d, %d) | %s | %s | %s | %s | %s | %s | %s |",
			i+1, op.Name, op.Position[0], op.Position[1], op.Direction, skill,
			levelText(op.Elite), levelText(op.Level), levelText(op.Potential), ModText(op), t))
	}
	return lines
}

// OperatorsLines 是人读的编队清单，**终端用**（纯文本，非 Markdown）。
//
// 与 `OperatorsReport` 同源（都吃 `UsedOperators` 的产物），只是排版不同：
// 一个进 `doc.details` 给人看，一个给界面显示。
func OperatorsLines(ops []UsedOperator) []string {
	if len(ops) == 0 {
		return []string{"（这份打法里没有部署任何干员）"}
	}
	out := make([]string, 0, len(ops))
	for i, op := range ops {
		skill := "技—"
		if op.Skill != 0 {
			skill = "技" + strconv.Itoa(op.Skill)
		}
		if op.Mastery != 0 {
			skill += "专" + strconv.Itoa(op.Mastery)
		}
		t := ""
		if op.Time != nil {
			t = fmt.Sprintf("   %5.1fs", *op.Time)
		}
		out = append(out, fmt.Sprintf("%d. %s：(%d,%d) %s  %s  精%s %s  潜%s  模组 %s%s",
			i+1, op.Name, op.Position[0], op.Position[1], op.Direction, skill,
			levelText(op.Elite), levelText(op.Level), levelText(op.Potential),
			ModText(op), t))
	}
	return out
}

// OperatorsBrief 是一句话版：`赤刃明霄陈(精2 90 潜2 技3专3)｜圣聆初雪(…)`。
func OperatorsBrief(ops []UsedOperator) string {
	parts := make([]string, 0, len(ops))
	for _, op := range ops {
		seg := fmt.Sprintf("%s(精%s %s", op.Name, levelText(op.Elite), levelText(op.Level))
		if op.Potential != nil && *op.Potential != 0 {
			seg += " 潜" + strconv.Itoa(*op.Potential)
		}
		if op.Skill != 0 {
			seg += " 技" + strconv.Itoa(op.Skill)
			if op.Mastery != 0 {
				seg += "专" + strconv.Itoa(op.Mastery)
			}
		}
		seg += ")"
		parts = append(parts, seg)
	}
	if len(parts) == 0 {
		return "（无干员）"
	}
	return strings.Join(parts, "｜")
}

// ---------------------------------------------------------------- 组装

// MaaRequirements 是 MAA 的 `requirements`。**键序就是这里的字段序**：
// elite → level → skill_level → module → potential。
//
// ⚠ Elite / Level **没有** omitempty：Python 写的是 `null`，不是省略。
// ⚠ Module 有 omitempty：nil ⇒ 整键省略（**绝不写 0**，见包文档第三节）。
type MaaRequirements struct {
	Elite      *int `json:"elite"`
	Level      *int `json:"level"`
	SkillLevel int  `json:"skill_level"`
	Module     *int `json:"module,omitempty"`
	Potential  *int `json:"potential,omitempty"`
}

// MaaOper 是 `opers` 的一项。
type MaaOper struct {
	Name         string          `json:"name"`
	Skill        int             `json:"skill"`
	SkillUsage   int             `json:"skill_usage"`
	Requirements MaaRequirements `json:"requirements"`

	//: 助战那一格：**只写名字**（博士 2026-09-26：MAA 无法识别助战干员的练度）。
	//:
	//: 用私有标记而不是另立一个类型，是为了让 `[]MaaOper` 的其余消费点 ——
	//: 判据里那些 `job.Opers[i].SkillUsage` —— 不必全改成类型断言；
	//: 序列化交给下面的 `MarshalJSON` 收敛成 `{"name": …}`。
	supportOnly bool
}

// SupportOper 造一个「助战」条目。
//
// 助战是**好友的**干员，不属于本机名册：它的练度玩家填不了、MAA 也不认，
// 所以这一格只有名字。
func SupportOper(name string) MaaOper { return MaaOper{Name: name, supportOnly: true} }

// marshalNoEscape 是**不带 HTML 转义**的序列化。
//
// ⚠ 自定义 `MarshalJSON` 千万不能用 `json.Marshal` 实现：那会把内层重新按**默认**
// 口径转义（`<` `>` `&` 变成 `\u003c` 之类），而外层编码器的 `SetEscapeHTML(false)`
// **管不到已经序列化好的字节**。这不是理论风险 —— 第一版就是这么写的，
// `TestEscapeHTMLOff` 当场判红（干员名里的 `&` 被转义）。默认口径的转义规则见
// `MarshalJob` 的注释：Python 的 `ensure_ascii=False` 不转义它们。
func marshalNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil { // Encode 自带末尾换行，下面去掉
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// MarshalJSON 让助战条目只输出 `name` 一个键。
//
// ⚠ 用**别名类型**转发默认行为，否则会无限递归（`plain` 不带方法集）。
func (o MaaOper) MarshalJSON() ([]byte, error) {
	if o.supportOnly {
		return marshalNoEscape(struct {
			Name string `json:"name"`
		}{o.Name})
	}
	type plain MaaOper
	return marshalNoEscape(plain(o))
}

// MaaAction 是一条动作：兼容基础 Deploy/Retreat/SpeedUp/SkillDaemon 以及
// 状态锚点条件（kills/costs/cost_changes/cooling/pre_delay/rear_delay）、
// SkillUsage 切换与 BulletTime 辅助动作。
type MaaAction struct {
	Type        string `json:"type"`
	Name        string `json:"name,omitempty"`
	Location    []int  `json:"location,omitempty"`
	Direction   string `json:"direction,omitempty"`
	Kills       int    `json:"kills,omitempty"`
	Costs       int    `json:"costs,omitempty"`
	CostChanges int    `json:"cost_changes,omitempty"`
	Cooling     int    `json:"cooling,omitempty"`
	PreDelay    int    `json:"pre_delay,omitempty"`
	RearDelay   int    `json:"rear_delay,omitempty"`
	SkillUsage  *int   `json:"skill_usage,omitempty"`
	SkillTimes  int    `json:"skill_times,omitempty"`
	Doc         string `json:"doc,omitempty"`
}

// MaaDoc 是 `doc`。
type MaaDoc struct {
	Title   string `json:"title"`
	Details string `json:"details"`
}

// MaaJob 是一份 MAA copilot 作业。
//
// ⚠ 字段序就是 JSON 的键序（Go 按声明序输出）。**上位协议的键序在 §9.4 里
// 是逐字节对齐的硬点**，所以这里不许重排、不许用 map 组装。
type MaaJob struct {
	StageName       string      `json:"stage_name"`
	Opers           []MaaOper   `json:"opers"`
	Groups          []any       `json:"groups"` // 必须是空数组而不是 null
	Actions         []MaaAction `json:"actions"`
	MinimumRequired string      `json:"minimum_required"`
	Doc             MaaDoc      `json:"doc"`
	Difficulty      int         `json:"difficulty,omitempty"` // 0 ⇒ 整个键消失
}

// MaaOptions 是导出时可调的那几项。零值即 Python 的缺省。
type MaaOptions struct {
	StageName       string // 空 ⇒ 用 plan.Stage（levelId，见包文档第一节）
	Difficulty      string // 关卡索引里的 difficulty 原文
	Title           string // 空 ⇒ 用 plan.Title ⇒ 再退成「N 人」
	Details         string // 追加在编队表后面的人读说明
	MinimumRequired string // 空 ⇒ v6.0.0（Python 的形参缺省）

	//: 助战干员的名字。非空 ⇒ `opers` 末尾多一格（**只写名字**、不带练度），
	//: 编队总数因此是 12 ＋ 1 = 13（博士 2026-09-26 裁定）。
	//:
	//: # 据官方文档核实（2026-09-26 联网读过，未核已结清）
	//:
	//: ① **「只写名字」合法**：发布版协议（`docs.maa.plus/zh-cn/protocol/copilot-schema.html`）
	//:    里 `opers[]` 只有 `name` 无"可选"字样；`requirements` 写着"练度要求，
	//:    自动编队时校验。**可选，默认为空**"，各字段缺省 `-1` ＝不作要求。
	//:    dev 分支那份还把它标成"保留接口，暂未实现"。
	//:
	//: ② ★ **助战不是作业文件里的字段** —— 它由 MAA 的 **Copilot 任务参数**控制
	//:    （`docs/zh-cn/protocol/integration.md` 的 `Copilot` 一节）：
	//:      · `support_unit_usage`（0–3，**默认 0**）：0 不用助战／1 **有且仅有一名**
	//:        缺失干员时找助战补齐／2 同 1 且无缺失时用**指定**助战／3 同 1 且无缺失时
	//:        用**随机**助战；`support_unit_name` 指定名字（仅 2 有效）。
	//:      · 两者**仅在 `formation: true`（自动编队）时有效**。
	//:    ⇒ 所以「13 人编队会自动挑助战」**成立但带前提**：玩家的 MAA 必须把
	//:    `support_unit_usage` 开到 ≥1（默认 0 是不用助战），且那一位正好是
	//:    "他名册里缺的那一个"。我们只负责把它按名字写进 `opers` —— 这一点与
	//:    博士的口径一致，作业文件里**没有**别的写法可写（源码侧
	//:    `BattleFormationTask` 只在 `missing_operators.size() == 1` 时去助战列表找，
	//:    见 MaaAssistantArknights PR #11075）。
	//:
	//: ③ 另一条顺手记下的（**没做**）：发布版 `opers[]` 还有 `role` 字段
	//:    （"干员职业。可选，用于区分同名干员，填英文职业名"）。我们的名册里有
	//:    `profession`，遇到同名干员（阿米娅三种形态）时填上会更稳；但它会改动
	//:    逐字节黄金 ⇒ 登记为**可选增强**，不默认加。
	SupportName string

	// ActionTraces 由引擎回放最终方案时产出，记录每条真实生效动作当帧的
	// 击杀、费用与冷却计数；提供时导出器优先生成抗漂移的状态锚点条件。
	ActionTraces []core.ActionTrace
}

// DefaultMinimumRequired 是 Python 形参的缺省值。
const DefaultMinimumRequired = "v6.0.0"

// BulletTimeMinimumRequired 是包含 BulletTime 等高精度动作时的最低 MAA 版本要求。
const BulletTimeMinimumRequired = "v6.18.0-beta.3"

func isPureAutoDeployPlan(plan core.PlayPlan) bool {
	if len(plan.Skills) > 0 || len(plan.Retreats) > 0 || len(plan.DeviceSkills) > 0 || len(plan.EntityDeploys) > 0 || len(plan.SkillStops) > 0 {
		return false
	}
	for _, dep := range plan.Deploys {
		if dep.Time != nil {
			return false
		}
	}
	return true
}

// hasModule 报告这份打法里有没有人带**非空**模组 id。
// 它是惰性加载的判据：一个都没有就**不许碰** `module` 表。
func hasModule(ops []UsedOperator) bool {
	for _, op := range ops {
		if op.Module != nil && *op.Module != "" {
			return true
		}
	}
	return false
}

// ToMaa 组装 MAA copilot JSON。
//
// `stage_name` 缺省用 `plan.Stage`（levelId），**这是刻意的** —— 见包文档第一节。
//
// 编队和说明沿用计划顺序。提供轨迹时，动作按生效帧排列，避免 MAA
// 顺序执行时被 CardBoom 封锁的卡牌挡住后续可部署干员。
//
// # 惰性与具名失败
//
// 先解析部署优先、nil 才继承名册的有效值；只看已部署干员，不扫描整册。
// `tbl` 为 nil 且有效值有非空模组 ID ⇒ 调 `ModuleTable(db)` 现取；
// 库不在就**具名失败**（`data.ErrDBMissing`），不许静默退化成「无模组」。
// 反过来，没人带模组时**完全不碰库** —— 这条退化路在 Python 那边也是成功的
// （`module_type(None)` 提前返回）。`db` 为 nil 时同上：有人带模组才报缺库。
func ToMaa(plan core.PlayPlan, roster *core.RosterRead, tbl map[string]ModuleInfo,
	db *sql.DB, opt MaaOptions) (MaaJob, error) {
	if len(plan.Deploys) == 0 {
		return MaaJob{}, ErrNoDeploys
	}
	ops, err := resolveUsedTraining(plan, roster)
	if err != nil {
		return MaaJob{}, err
	}
	if tbl == nil && hasModule(ops) {
		t, err := ModuleTable(db)
		if err != nil {
			for i, op := range ops {
				if op.Module != nil && *op.Module != "" {
					return MaaJob{}, fmt.Errorf("deploy[%d] %s module=%q：%w", i, op.Name, *op.Module, err)
				}
			}
			return MaaJob{}, err
		}
		tbl = t
	}
	ops, err = hydrateModules(ops, tbl)
	if err != nil {
		return MaaJob{}, err
	}

	pureAuto := isPureAutoDeployPlan(plan) && len(opt.ActionTraces) == 0

	// 记录哪些干员在计划中存在手动开技，以便在 AutoSkill=false 时显式设 skill_usage=0。
	manualSkillOps := map[string]bool{}
	for _, sk := range plan.Skills {
		manualSkillOps[sk.Operator] = true
	}

	opers := make([]MaaOper, 0, len(ops)+1)
	byName := make(map[string]MaaOper)
	deployUsages := make([]int, len(ops))
	supportInDeploys := false
	for i, op := range ops {
		usage := 0
		if plan.Deploys[i].AutoSkill {
			usage = SkillUsage(db, charIDOf(roster, op.Name), op.Skill)
		}
		deployUsages[i] = usage
		if prev, ok := byName[op.Name]; ok {
			if pureAuto {
				if prev.Skill != op.Skill || prev.SkillUsage != usage || prev.Requirements.SkillLevel != op.SkillLevel {
					return MaaJob{}, fmt.Errorf("%w：deploy[%d] %s", ErrAutoSkillFidelity, i, op.Name)
				}
			} else {
				// 同一干员撤退后再部署：技能槽与技能等级必须一致，但 AutoSkill 可通过 SkillUsage 动态切换。
				if prev.Skill != op.Skill || prev.Requirements.SkillLevel != op.SkillLevel {
					return MaaJob{}, fmt.Errorf("%w：deploy[%d] %s", ErrAutoSkillFidelity, i, op.Name)
				}
				continue
			}
		}
		req := MaaRequirements{
			Elite: op.Elite, Level: op.Level,
			// 官方口径：1–7 是技能等级，8/9/10 即专一/专二/专三
			SkillLevel: op.SkillLevel,
		}
		if op.ModuleSlot != nil {
			req.Module = op.ModuleSlot
		}
		if op.Potential != nil {
			req.Potential = op.Potential
		}
		oper := MaaOper{
			Name: op.Name, Skill: op.Skill,
			SkillUsage: usage, Requirements: req,
		}
		// 再部署校验需要完整技能配置，即使助战在 opers 中只输出名字。
		byName[op.Name] = oper
		if !pureAuto && opt.SupportName != "" && op.Name == opt.SupportName {
			supportInDeploys = true
			oper = SupportOper(op.Name)
		}
		opers = append(opers, oper)
	}
	//: 助战那一格加在**末尾**（第 13 位）。若助战已在战术部署中去重写入，则不重复追加。
	if opt.SupportName != "" && !supportInDeploys {
		opers = append(opers, SupportOper(opt.SupportName))
	}

	var actions []MaaAction
	usedBulletTime := false
	if pureAuto {
		order := pureAutoDeployOrder(plan, opt.ActionTraces)
		actions = make([]MaaAction, 0, len(order)+2)
		for _, idx := range order {
			op := ops[idx]
			skill := "—"
			if op.Skill != 0 {
				skill = strconv.Itoa(op.Skill)
			}
			actions = append(actions, MaaAction{
				Type: "Deploy", Name: op.Name,
				Location:  []int{op.Position[0], op.Position[1]},
				Direction: op.Direction,
				Doc: fmt.Sprintf("%s  技能%s（专%d）  精%s %s  潜%s",
					op.Name, skill, op.Mastery, levelText(op.Elite), levelText(op.Level),
					levelText(op.Potential)),
			})
		}
		actions = append(actions, MaaAction{Type: "SpeedUp"}, MaaAction{Type: "SkillDaemon"})
	} else {
		actions, usedBulletTime = compileTacticalActions(plan, ops, deployUsages, opt.ActionTraces, manualSkillOps)
	}

	// 「写明使用了哪些干员」——人读的那一份进 doc.details，机器读的那一份是 opers。
	head := append([]string{"【编队】" + OperatorsBrief(ops), ""}, OperatorsReport(ops)...)
	merged := strings.Join(head, "\n")
	if body := strings.TrimSpace(opt.Details); body != "" {
		merged += "\n\n" + body
	}

	title := opt.Title
	if title == "" {
		title = plan.Title
	}
	if title == "" {
		title = fmt.Sprintf("%d 人", len(plan.Deploys))
	}
	stageName := opt.StageName
	if stageName == "" {
		stageName = plan.Stage
	}
	minimum := opt.MinimumRequired
	if minimum == "" {
		minimum = DefaultMinimumRequired
		if usedBulletTime {
			minimum = BulletTimeMinimumRequired
		}
	}

	job := MaaJob{
		StageName:       stageName,
		Opers:           opers,
		Groups:          []any{},
		Actions:         actions,
		MinimumRequired: minimum,
		Doc:             MaaDoc{Title: title, Details: merged},
	}
	if code := DifficultyCode(opt.Difficulty); code != 0 {
		job.Difficulty = code
	}
	return job, nil
}

// pureAutoDeployOrder 在提供 ActionTraces 时，按真实落地 Frame 升序重排纯自动部署序列，
// 消除实机 MAA 遇 CardBoom 锁卡时按旧队列顺序干等导致的撞锁超时；
// 无轨迹或轨迹同序时保持原计划顺序，未落地的部署按原相对顺序置后。
func pureAutoDeployOrder(plan core.PlayPlan, traces []core.ActionTrace) []int {
	n := len(plan.Deploys)
	order := make([]int, 0, n)
	if len(traces) == 0 {
		for i := 0; i < n; i++ {
			order = append(order, i)
		}
		return order
	}
	sorted := append([]core.ActionTrace(nil), traces...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Frame != sorted[j].Frame {
			return sorted[i].Frame < sorted[j].Frame
		}
		return sorted[i].Time < sorted[j].Time
	})
	used := make([]bool, n)
	match := func(tr core.ActionTrace) int {
		matches := func(i int) bool {
			d := plan.Deploys[i]
			return !used[i] && d.Operator == tr.Operator && (tr.Position == nil || d.Position == *tr.Position)
		}
		if i := tr.OrderIndex; i >= 0 && i < n && matches(i) {
			used[i] = true
			return i
		}
		for i := 0; i < n; i++ {
			if matches(i) {
				used[i] = true
				return i
			}
		}
		return -1
	}
	for _, tr := range sorted {
		if tr.Kind != "deploy" {
			continue
		}
		if di := match(tr); di >= 0 {
			order = append(order, di)
		}
	}
	for i := 0; i < n; i++ {
		if !used[i] {
			order = append(order, i)
		}
	}
	return order
}

// compileTacticalActions 将含显式时刻、撤退、再部署、手动技能、装置技能与召唤物部署的
// 完整战术计划编译为 MAA Copilot 动作序列；有 ActionTraces 时优先使用状态锚点条件。
func compileTacticalActions(
	plan core.PlayPlan,
	ops []UsedOperator,
	deployUsages []int,
	traces []core.ActionTrace,
	manualSkillOps map[string]bool,
) ([]MaaAction, bool) {
	usedBulletTime := false
	curUsage := make(map[string]int, len(ops))
	for i, op := range ops {
		if _, seen := curUsage[op.Name]; !seen {
			curUsage[op.Name] = deployUsages[i]
		}
	}

	formatDeployDoc := func(op UsedOperator) string {
		skill := "—"
		if op.Skill != 0 {
			skill = strconv.Itoa(op.Skill)
		}
		tStr := ""
		if op.Time != nil {
			tStr = fmt.Sprintf("  @%.1fs", *op.Time)
		}
		return fmt.Sprintf("%s  技能%s（专%d）  精%s %s  潜%s%s",
			op.Name, skill, op.Mastery, levelText(op.Elite), levelText(op.Level),
			levelText(op.Potential), tStr)
	}

	actions := make([]MaaAction, 0, len(plan.Deploys)+len(plan.Retreats)+len(plan.Skills)+len(plan.DeviceSkills)+len(plan.EntityDeploys)+len(plan.SkillStops)+4)

	if len(traces) > 0 {
		// 按真实生效轨迹编译：每一条 trace 对应一个真实落地/生效的局内动作。
		sortedTraces := append([]core.ActionTrace(nil), traces...)
		sort.SliceStable(sortedTraces, func(i, j int) bool {
			if sortedTraces[i].Frame != sortedTraces[j].Frame {
				return sortedTraces[i].Frame < sortedTraces[j].Frame
			}
			return sortedTraces[i].Time < sortedTraces[j].Time
		})

		deployUsed := make([]bool, len(plan.Deploys))
		matchDeploy := func(tr core.ActionTrace) int {
			// OrderIndex 缺省时也是 0，必须同时核对位置，避免误用首次部署。
			matches := func(i int) bool {
				d := plan.Deploys[i]
				return !deployUsed[i] && d.Operator == tr.Operator && (tr.Position == nil || d.Position == *tr.Position)
			}
			if i := tr.OrderIndex; i >= 0 && i < len(plan.Deploys) && matches(i) {
				deployUsed[i] = true
				return i
			}
			for i := range plan.Deploys {
				if matches(i) {
					deployUsed[i] = true
					return i
				}
			}
			return -1
		}

		deployAction := func(i int) MaaAction {
			op := ops[i]
			if u := deployUsages[i]; u != curUsage[op.Name] {
				actions = append(actions, MaaAction{Type: "SkillUsage", Name: op.Name, SkillUsage: &u})
				curUsage[op.Name] = u
			}
			return MaaAction{
				Type: "Deploy", Name: op.Name,
				Location:  []int{op.Position[0], op.Position[1]},
				Direction: op.Direction, Doc: formatDeployDoc(op),
			}
		}

		prevKills := 0
		prevTime := 0.0
		hasPrev := false
		for _, tr := range sortedTraces {
			dt := 0.0
			if hasPrev {
				dt = tr.Time - prevTime
			}
			var act MaaAction
			isTimedOrTactical := true
			switch tr.Kind {
			case "deploy":
				di := matchDeploy(tr)
				if di < 0 {
					continue
				}
				isTimedOrTactical = plan.Deploys[di].Time != nil
				act = deployAction(di)
			case "retreat":
				act = MaaAction{
					Type: "Retreat",
					Name: tr.Operator,
					Doc:  fmt.Sprintf("撤退 %s @%.1fs", tr.Operator, tr.Time),
				}
			case "skill":
				act = MaaAction{
					Type: "Skill",
					Name: tr.Operator,
					Doc:  fmt.Sprintf("手动开技 %s @%.1fs", tr.Operator, tr.Time),
				}
			case "skill_stop":
				act = MaaAction{
					Type: "Skill",
					Name: tr.Operator,
					Doc:  fmt.Sprintf("关闭技能 %s @%.1fs", tr.Operator, tr.Time),
				}
			case "device_skill":
				if tr.Position == nil {
					continue
				}
				act = MaaAction{
					Type:     "Skill",
					Location: []int{tr.Position[0], tr.Position[1]},
					Doc:      fmt.Sprintf("装置技能 (%d,%d) @%.1fs", tr.Position[0], tr.Position[1], tr.Time),
				}
			case "entity_deploy":
				if tr.Position == nil {
					continue
				}
				dir := tr.Direction
				if dir == "" {
					dir = "Right"
				}
				act = MaaAction{
					Type:      "Deploy",
					Name:      tr.Operator,
					Location:  []int{tr.Position[0], tr.Position[1]},
					Direction: dir,
					Doc:       fmt.Sprintf("部署召唤物/装置 %s @%.1fs", tr.Operator, tr.Time),
				}
			default:
				continue
			}

			// 极窄关键时间窗（<=1.2s）的撤退或手动开技前插入子弹时间辅助。
			if hasPrev && dt > 0.05 && dt <= 1.2 && (tr.Kind == "retreat" || tr.Kind == "skill" || tr.Kind == "device_skill") {
				bt := MaaAction{Type: "BulletTime", Name: act.Name, Location: act.Location}
				if tr.Kills > prevKills {
					bt.Kills = tr.Kills
				}
				actions = append(actions, bt)
				usedBulletTime = true
			}

			// 状态锚点编译：
			// - 普通顺序自动部署（Time == nil）：沿用 MAA 原生顺序等费逻辑，不附加易漂移的费用增量锁；
			// - 定时部署/撤退/手动技能/装置/召唤物：优先使用抗倍速漂移的 kills 锚点，
			//   同击杀数区间辅以安全阈值内的 costs（<=95，防 99 费上限死锁）或毫秒级 pre_delay。
			if isTimedOrTactical {
				anchored := false
				if tr.Kills > 0 {
					act.Kills = tr.Kills
					if tr.Kills > prevKills {
						anchored = true
					}
				}
				if !anchored {
					if tr.Cost > 0 && tr.Cost <= 95 && tr.CostDelta > 0 {
						act.Costs = tr.Cost
						anchored = true
					} else if tr.CoolingCount > 0 {
						act.Cooling = tr.CoolingCount
						anchored = true
					}
				}
				if hasPrev && dt >= 0.3 && tr.Kills == prevKills {
					ms := int(math.Round(dt * 1000))
					if ms > 30000 {
						ms = 30000
					}
					if ms > 0 {
						act.PreDelay = ms
					}
				}
			}

			actions = append(actions, act)
			prevKills = tr.Kills
			prevTime = tr.Time
			hasPrev = true
		}

		// 战斗结束时仍在等费或被封锁的自动部署按原顺序置后，不干扰已生效动作的锚点。
		for i, dep := range plan.Deploys {
			if dep.Time == nil && !deployUsed[i] {
				act := deployAction(i)
				actions = append(actions, act)
			}
		}

		_ = manualSkillOps
		actions = append(actions, MaaAction{Type: "SpeedUp"}, MaaAction{Type: "SkillDaemon"})
		return actions, usedBulletTime
	}

	// 静态回退路径（未提供 ActionTraces 时）：按显式时刻归并所有动作，以 pre_delay 表达时序。
	type timedItem struct {
		hasTime bool
		t       float64
		seq     int
		act     MaaAction
		opName  string
		usage   *int
	}
	var items []timedItem
	seq := 0
	for i, op := range ops {
		u := deployUsages[i]
		it := timedItem{
			hasTime: plan.Deploys[i].Time != nil,
			seq:     seq,
			opName:  op.Name,
			usage:   &u,
			act: MaaAction{
				Type:      "Deploy",
				Name:      op.Name,
				Location:  []int{op.Position[0], op.Position[1]},
				Direction: op.Direction,
				Doc:       formatDeployDoc(op),
			},
		}
		if plan.Deploys[i].Time != nil {
			it.t = *plan.Deploys[i].Time
		}
		items = append(items, it)
		seq++
	}
	for _, rt := range plan.Retreats {
		items = append(items, timedItem{
			hasTime: true,
			t:       rt.Time,
			seq:     seq,
			act: MaaAction{
				Type: "Retreat",
				Name: rt.Operator,
				Doc:  fmt.Sprintf("撤退 %s @%.1fs", rt.Operator, rt.Time),
			},
		})
		seq++
	}
	for _, sk := range plan.Skills {
		items = append(items, timedItem{
			hasTime: true,
			t:       sk.Time,
			seq:     seq,
			act: MaaAction{
				Type: "Skill",
				Name: sk.Operator,
				Doc:  fmt.Sprintf("手动开技 %s @%.1fs", sk.Operator, sk.Time),
			},
		})
		seq++
	}
	for _, ds := range plan.DeviceSkills {
		items = append(items, timedItem{
			hasTime: true,
			t:       ds.Time,
			seq:     seq,
			act: MaaAction{
				Type:     "Skill",
				Location: []int{ds.Cell[0], ds.Cell[1]},
				Doc:      fmt.Sprintf("装置技能 (%d,%d) @%.1fs", ds.Cell[0], ds.Cell[1], ds.Time),
			},
		})
		seq++
	}
	for _, ed := range plan.EntityDeploys {
		dir := ed.Direction
		if dir == "" {
			dir = "Right"
		}
		items = append(items, timedItem{
			hasTime: true,
			t:       ed.Time,
			seq:     seq,
			act: MaaAction{
				Type:      "Deploy",
				Name:      ed.Owner,
				Location:  []int{ed.Position[0], ed.Position[1]},
				Direction: dir,
				Doc:       fmt.Sprintf("部署召唤物 %s @%.1fs", ed.Owner, ed.Time),
			},
		})
		seq++
	}
	for _, stp := range plan.SkillStops {
		items = append(items, timedItem{
			hasTime: true,
			t:       stp.Time,
			seq:     seq,
			act: MaaAction{
				Type: "Skill",
				Name: stp.Operator,
				Doc:  fmt.Sprintf("关闭技能 %s @%.1fs", stp.Operator, stp.Time),
			},
		})
		seq++
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].hasTime != items[j].hasTime {
			return !items[i].hasTime
		}
		if items[i].hasTime && items[i].t != items[j].t {
			return items[i].t < items[j].t
		}
		return items[i].seq < items[j].seq
	})

	prevT := 0.0
	hasPrevT := false
	for _, it := range items {
		if it.usage != nil && *it.usage != curUsage[it.opName] {
			u := *it.usage
			actions = append(actions, MaaAction{
				Type:       "SkillUsage",
				Name:       it.opName,
				SkillUsage: &u,
			})
			curUsage[it.opName] = u
		}
		if it.hasTime {
			dt := it.t
			if hasPrevT {
				dt = it.t - prevT
			}
			if dt > 0.05 && dt <= 1.2 && (it.act.Type == "Retreat" || it.act.Type == "Skill") {
				actions = append(actions, MaaAction{Type: "BulletTime", Name: it.act.Name, Location: it.act.Location})
				usedBulletTime = true
			}
			if dt > 0 {
				ms := int(math.Round(dt * 1000))
				if ms > 30000 {
					ms = 30000
				}
				if ms > 0 {
					it.act.PreDelay = ms
				}
			}
			prevT = it.t
			hasPrevT = true
		}
		actions = append(actions, it.act)
	}
	actions = append(actions, MaaAction{Type: "SpeedUp"}, MaaAction{Type: "SkillDaemon"})
	return actions, usedBulletTime
}

// charIDOf 从名册里取某位干员的 char_id。**只从名册取**（与 Python 同口径：
// 打法那侧没有 char_id，只有中文名）。
func charIDOf(roster *core.RosterRead, name string) string {
	if roster == nil {
		return ""
	}
	for _, e := range roster.Entries {
		if e.Name == name {
			return e.CharID
		}
	}
	return ""
}

// ---------------------------------------------------------------- 落盘

// unsafeName 复刻 Python 的 `_SAFE = re.compile(r'[\\/:*?"<>|\x00-\x1f]')`。
var unsafeName = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]`)

// MarshalJob 把作业序列化成**与 Python 逐字节相同**的形态。
//
// Python 那侧是 `json.dumps(data, ensure_ascii=False, indent=2) + "\n"`：
// 不转义非 ASCII、缩进两格、末尾一个换行。Go 的 `json.MarshalIndent` 做不到 ——
// 它默认转义 HTML（`<` `>` `&`）⇒ 必须走 Encoder 并关掉 SetEscapeHTML。
func MarshalJob(job MaaJob) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(job); err != nil { // Encode 自带末尾换行
		return nil, fmt.Errorf("序列化作业失败：%w", err)
	}
	return buf.Bytes(), nil
}

// JobDir 是 `<guides>/<关卡名>/`。关卡名取全称（`SR-EX-8`），**不缩写、不转小写**。
func JobDir(guidesDir, stageCode string) string {
	return filepath.Join(guidesDir, stageCode)
}

// NextIndex 是已有序号的最大值 + 1。**按加入顺序编号**，不覆盖已有作业。
func NextIndex(dir, stageCode string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 1
	}
	pat := regexp.MustCompile(`(?i)^` + regexp.QuoteMeta(stageCode) + `-(\d+)\.json$`)
	max := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := pat.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		if n > max {
			max = n
		}
	}
	return max + 1
}

// WriteJob 写出 `<guides>/<关卡名>/<关卡名>-<序号>.json`，返回路径。
//
// 序号是**追加**的：同一天导出两次会得到 `-1.json` 与 `-2.json`，
// 不会把上一份冲掉。作业文件里写着玩家自己的编队，所以 `Guides/` 在 `.gitignore` 里。
func WriteJob(job MaaJob, guidesDir, stageCode string) (string, error) {
	name := unsafeName.ReplaceAllString(strings.TrimSpace(stageCode), "_")
	if name == "" {
		name = "stage"
	}
	dir := JobDir(guidesDir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("建目录 %s 失败：%w", dir, err)
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%d.json", name, NextIndex(dir, name)))
	blob, err := MarshalJob(job)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, blob, 0o644); err != nil {
		return "", fmt.Errorf("写 %s 失败：%w", path, err)
	}
	return path, nil
}

// SortedNames 给界面用：名册里的名字按码点序（Python 的 `sorted()`）。
func SortedNames(roster *core.RosterRead) []string {
	if roster == nil {
		return nil
	}
	out := append([]string(nil), roster.Names...)
	sort.Strings(out)
	return out
}
