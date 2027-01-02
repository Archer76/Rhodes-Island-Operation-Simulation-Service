package data

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// --- Chapter Formatting ---

// datachapter.go：章节层（TUI 第一屏）的**排版四函数**。
//
// 参照实现：`ak_tactic/db/stages.py:277-357`（`_cn_num`／`_chapter_head`／`zone_title`／
// `chapter_label`）与 `:692-708`（`_part_title`）。逐条口径见
// `out/zz_tui_data_spec.md` §4.3（那份规格把它与 `out/zz_golden.txt` 的 17 条 `LBL` 金标对齐过）。
//
// ⚠ **照抄实现，别照抄 docstring**：规格记了一处实测反例 —— `_part_title` 的 docstring 说
// 「关卡名也拿不到时才退回 `zone_title`，那一步会露出 `camp_zone_7` 这种内部 id」，
// 而实测（`out/zz_probe3.txt`）拿到的是**空串**：`zone_title` 的第三级回退
// （`zone.get("zone_id")`）在 Python 里是**死代码**（`load_zones` 的 value 没有这个键）。
// 本实现**照实测**：第三级回退返回空串，并把「为什么」写在这里。

// cnDigits 是 `_CN_DIGITS`（`stages.py:277` 附近，0–9 十个字符）。
const cnDigits = "零一二三四五六七八九"

// cnNum 复刻 `_cn_num`（`stages.py:277-287`）：中文数字，**只处理到 99**。
//
// ★ **与 Python 的一处显式分道扬镳（必须登记）**：Python 对 `n >= 100` 会
// `IndexError: string index out of range`（`_CN_DIGITS[10]` 越界，规格 §4.3 有实测）。
// Go 侧**不照抄这个崩**：返回 `ok=false`，由调用方退回 `strconv.Itoa(n)` 并把这件事
// 写进读数。理由：本仓口径是「不许静默」，但「静默」指的是**不报**，不是**跟着崩**——
// 一个上游数据里冒出三位数章号就把整个界面带走，代价远大于收益。
//
// 今天的数据触发不到：`name_title` 实测取值只有 `'00'`…`'17'`（18 个 ASCII 两位）。
func cnNum(n int) (string, bool) {
	if n <= 0 {
		return fmt.Sprint(n), true
	}
	if n < 10 {
		return string([]rune(cnDigits)[n]), true
	}
	if n >= 100 {
		return "", false
	}
	tens, ones := n/10, n%10
	var head string
	if tens == 1 {
		head = "十"
	} else {
		head = string([]rune(cnDigits)[tens]) + "十"
	}
	if ones == 0 {
		return head, true
	}
	return head + string([]rune(cnDigits)[ones]), true
}

// cnNumOrDigits 是 `cnNum` 的宽容版：越界时退回阿拉伯数字（对应上面那条登记）。
func cnNumOrDigits(n int) string {
	if s, ok := cnNum(n); ok {
		return s
	}
	return fmt.Sprint(n)
}

// isAllDigits 复刻 Python 的 `str.isdigit()`（**只认纯十进制数字**，
// 不接受 `+7`／`-7`／空格 —— 与 `strconv.Atoi` 的宽松度不同）。
func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// chapterHead 复刻 `_chapter_head`（`stages.py:290-307`）：**只出章号**，非主线返回空串。
//
// 四个分支的**顺序不可换**（规格 §4.3 明写「分支 1 优先于分支 2」）：
//  1. `name_first` 以「第」开头且以「章」结尾 → 原样返回（第 1–14 章本来写着「第一章」…）；
//  2. 否则 `name_title` 是**纯数字且 != "00"** → `第<中文数字>章`（第 15–17 章是
//     `MAINLINE_ACTIVITY`，`name_first` 是英文，章号只在 `name_title`）；
//  3. 否则 `name_title == "00"` → `name_first` 或 `序章`；
//  4. 都不中 → `""`。
func chapterHead(z ZoneRecord) string {
	f, t := z.NameFirst, z.NameTitle
	if strings.HasPrefix(f, "第") && strings.HasSuffix(f, "章") {
		return f
	}
	if isAllDigits(t) && t != "00" {
		return "第" + cnNumOrDigits(atoiLoose(t)) + "章"
	}
	if t == "00" {
		if f != "" {
			return f
		}
		return "序章"
	}
	return ""
}

// atoiLoose 把「已确认全是数字」的串转 int（`isAllDigits` 已挡住非法输入）。
func atoiLoose(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

// zoneTitle 复刻 `zone_title`（`stages.py:310-331`）：**通用**章节名。
//
// 规则：`head` 非空时，若 `head` 以「第」开头 **且** `name_second` 非空 **且**
// `name_first` **不**以「第」开头 ⇒ `head ＋ 全角空格 ＋ second`，否则只给 `head`；
// `head` 为空 ⇒ `second or first or ""`。
//
// ★ 第三级（Python 原文是 `zone.get("zone_id")`）**是死代码**：`load_zones` 返回的 value
// 没有 `zone_id` 键（规格 §4.3 [实现+实测]）⇒ 实测 352 个 zone 里 **31 个返回空串**
// （含全部 `camp_zone_*`）。本实现照实测：返回空串。
func zoneTitle(z ZoneRecord) string {
	head := chapterHead(z)
	if head != "" {
		if strings.HasPrefix(head, "第") && z.NameSecond != "" &&
			!strings.HasPrefix(z.NameFirst, "第") {
			return head + "　" + z.NameSecond
		}
		return head
	}
	if z.NameSecond != "" {
		return z.NameSecond
	}
	return z.NameFirst //: 再往下 Python 还有一级，但那级是死代码 ⇒ 到此为止
}

// chapterLabel 复刻 `chapter_label`（`stages.py:334-357`）：**菜单第一层**的写法
// `第七章　苦难摇篮`。只认 `MAINLINE`／`MAINLINE_ACTIVITY`，其余返回空串（调用方退回 zoneTitle）。
//
// ⚠ **未核一处**：规格 §4.3 只写了「否则 `head` 或 `head ＋ 全角空格 ＋ second`」，
// **没给出那半句的判别条件**。本实现按同族的 `zoneTitle` 取同一条规则
// （`second` 非空就拼、否则只给 `head`），**并用 `out/zz_golden.txt` 的 18 条 `LBL` 金标核**。
func chapterLabel(z ZoneRecord) string {
	if z.Type != "MAINLINE" && z.Type != "MAINLINE_ACTIVITY" {
		return ""
	}
	head := chapterHead(z)
	if head == "" {
		return ""
	}
	if z.NameSecond != "" {
		return head + "　" + z.NameSecond
	}
	return head
}

// partTitle 复刻 `_part_title`（`stages.py:692-708`）：**第二层（分部）**显示名。
//
//  1. `type == "CAMPAIGN"` **且** `stageNames` 非空 → `、` 连起来的关卡名
//     （参照实现的注释交代：15 个分部的关卡名两两不重复，所以天然不撞名）；
//  2. 否则 `chapter_label or name_second.strip() or zone_title`。
//
// ★ 实测有 **2 个多分部 zone 的 part title 是空串**（`act1vecb_zone2`／`act1vecb_zone3`）
// ⇒ 第二层菜单会出现空白行。**这是照抄的结果，不是本实现的缺陷**。
func partTitle(z ZoneRecord, stageNames []string) string {
	if z.Type == "CAMPAIGN" && len(stageNames) > 0 {
		return strings.Join(stageNames, "、")
	}
	if s := chapterLabel(z); s != "" {
		return s
	}
	if s := strings.TrimSpace(z.NameSecond); s != "" {
		return s
	}
	return zoneTitle(z)
}

// --- Chapter Aggregation ---

// datachapter2.go：章节层的**归并**（TUI 第一屏的数据本体）。
//
// 参照实现 `ak_tactic/db/stages.py:580-689`（`list_chapters`），逐段口径见
// `out/zz_tui_data_spec.md` §4.2。
//
// ## 一句话算法
//
// 把「有关卡的 zone」按 `activity_id` 并成 **chapter**（剿灭作战那 15 个 zone **整类并成一条**），
// 每个 chapter 里的 zone 按上线顺序排成 `parts`，整表再按四元键排序。
//
// ## ★ 一处**因裁定而与 Python 不同**的地方（必须登记）
//
// §4.2 记的是：`totals[zone_id]` **不过滤任何后缀** ⇒ 「这一层报的关数」含 `#f#` **与 `#s`**。
// 但项目记录 2026-09-26 裁定**六星档（沙盘推演）不做**（`rios-sim/datadb.go` 的装载口已滤掉）。
// ★ 2026-09-27 那笔**已反转**：六星是**险地作战**（等效突袭），加回取数面，
// 装载口不再过滤 —— 所以本文件的 `levels` 现在与参照实现同口径（含 `#s`）。
// ⇒ **本实现的 `levels` 会比 Python 少**，少的正是落在这些 zone 里的 `#s` 关。
//
// **这不是缺陷，是裁定的必然结果**，但它是「Go 与 Python 分道扬镳」的一处，
// 按最高优先级口径 1② 要具名：红的会是「章节目录与 Python 逐字段对拍」那条，
// **红是对的**（我们**故意**不数那 45 关）。凡引用章节目录的关卡数，都要带这句限定。
//
// ⚠ **一处未核**：参照实现会先过一道 `clean_activity_name`（`stages.py:259-274`，
// 只改名字、不动归并）—— 本实现**没有**移植它，用的是 `activity_name` 原值。
// 它只影响 `title` 的措辞，不影响分组与计数；**在真实数据上是否逐字一致未核**，
// 要拿 `out/zz_golden.txt` 的 116 条 `CH` 行逐条比才知道。

// : 剿灭作战整类并成一条时的 key／标题（`stages.py` 的 `CAMPAIGN_TITLE`）。
const campaignTitle = "剿灭作战"

// : 菜单第一层的排列顺序（`stages.py:145` 附近）。与筛选用那份 `chapterTypes` 是**两份**，
// : 注释里写明了「口径那一份不承担顺序，所以单列一份」。
var chapterOrder = []string{"MAINLINE", "MAINLINE_ACTIVITY", "CAMPAIGN", "BRANCHLINE", "ACTIVITY"}

// ChapterPart 是 chapter 底下的一个分部（一个 zone）。
type ChapterPart struct {
	ZoneID string
	Title  string
	Levels int
}

// Chapter 是菜单第一层的一条。
type Chapter struct {
	Key      string
	Title    string
	Subtitle string
	Levels   int
	Parts    []ChapterPart
	//: 整表排序用的三个键（都取 `parts[0]` 的 zone），导出只为测试与对拍。
	SortType     string
	SortTitleNum int
	SortZoneIdx  int
}

// ListChapters 复刻 `list_chapters` 的归并与排序（`stages.py:580-689`）。
//
// `stages` 应是 `LoadStageTable` 的产物（**六星档已加回**，见文件头那条登记）。
func ListChapters(stages []StageRecord, zones []ZoneRecord) []Chapter {
	//: ---- 步 1：zone 侧再筛一遍白名单 ----
	//: 参照实现在读侧也筛（`:603-609`）：库里可能是旧口径时代留下的，
	//: 而建库的 `carry_over` 会整表搬、不清库。⇒ 不在白名单里的直接不进菜单。
	//: ★ 2026-09-27 起这一层用 `keepsZone`（与写侧 `stages.keeps_zone` 同一个谓词）：
	//: `ACTIVITY` 还要看代号带不带 `sre`／`side`（项目决策：小玩法与联动不进库），
	//: 光按 type 判会让旧库把 `mini`／`bossrush` 那一批又摆出来。
	zoneByID := map[string]ZoneRecord{}
	for _, z := range zones {
		if keepsZone(z) {
			zoneByID[z.ZoneID] = z
		}
	}

	//: ---- 步 2：一趟同时算三样 ----
	totals := map[string]int{}     //: 不过滤后缀 ⇒ 「这一层报的关数」（**含六星，与参照同口径**）
	counts := map[string]int{}     //: 跳过 `#f#`（`#s` 不跳）⇒ 「真实关卡数」
	names := map[string][]string{} //: 非空且未出现过的中文名（`#f#` 与普通版同名，去重）
	seen := map[string]map[string]bool{}
	for _, r := range stages {
		zid := r.ZoneID
		if _, ok := zoneByID[zid]; !ok {
			continue //: 不属于白名单 zone 的行不进菜单
		}
		totals[zid]++
		if strings.HasSuffix(r.LevelID, fourStarSuffix) {
			continue
		}
		counts[zid]++
		if r.Name == "" {
			continue
		}
		if seen[zid] == nil {
			seen[zid] = map[string]bool{}
		}
		if !seen[zid][r.Name] {
			seen[zid][r.Name] = true
			names[zid] = append(names[zid], r.Name)
		}
	}

	//: ---- 步 3：分组（key 是 activity_id；剿灭整类并一条）----
	groups := map[string][]string{}
	order := []string{}
	for _, z := range zones {
		//: 同一把尺子（`keepsZone`），不是又一份口径 —— 照 `stages.py` 的
		//: `list_zones` 里那句「上面已经筛过、这里再判一次」的写法。
		if !keepsZone(z) {
			continue
		}
		if counts[z.ZoneID] == 0 {
			continue //: 没有关卡的 zone 不进菜单（`:630-631`）
		}
		key := strings.TrimSpace(z.ActivityID)
		if z.Type == "CAMPAIGN" {
			key = campaignTitle
		} else if key == "" {
			key = z.ZoneID
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], z.ZoneID)
	}

	out := make([]Chapter, 0, len(groups))
	for _, key := range order {
		zids := groups[key]
		sort.SliceStable(zids, func(i, j int) bool {
			return zoneKeyLess(zoneByID[zids[i]], zoneByID[zids[j]])
		})
		parts := make([]ChapterPart, 0, len(zids))
		total := 0
		for _, zid := range zids {
			z := zoneByID[zid]
			lv := totals[zid]
			parts = append(parts, ChapterPart{
				ZoneID: zid,
				Title:  partTitle(z, names[zid]),
				Levels: lv,
			})
			total += lv
		}
		first := zoneByID[zids[0]]
		isCampaign := first.Type == "CAMPAIGN"
		multi := len(zids) > 1

		ch := Chapter{Key: key, Parts: parts, Levels: total}
		switch {
		case isCampaign:
			ch.Title = campaignTitle
			ch.Subtitle = pluralParts(len(zids))
		case multi:
			//: 多 zone 组：`act_name or zone_title(first) or key`
			ch.Title = firstNonEmpty(first.ActivityName, zoneTitle(first), key)
			ch.Subtitle = pluralParts(len(zids))
		default:
			//: 单 zone 组：`chapter_label(first) or act_name or zone_title(first) or key`
			//: ★ `chapter_label` **排在 `act_name` 前面**（`:669`）——
			//: 实测 `main_14` 的 `activity_id='act1mainss'`，菜单标题仍是「第十四章　慈悲灯塔」。
			//:
			//: ★ 2026-09-27 改动：**`act_name` 提到 `zone_title` 前面**（与参照实现
			//: 同一天同一处）。原先分区名在前，是因为当时有活动名的单 zone 活动
			//: 基本都是小玩法；而故事集那 15 族**全是单 zone**，它们的 `name_second`
			//: 是**分部名**（「走入城市」「课程安排」「沸区」…）⇒ 三个不同的故事集
			//: 会显示成同一个「走入城市」，玩家认不出是哪一章。活动名是数据里
			//: 最具体的一层，优先它；拿不到才退分部名。
			ch.Title = firstNonEmpty(chapterLabel(first), first.ActivityName,
				zoneTitle(first), key)
			ch.Subtitle = ""
		}
		ch.SortType = first.Type
		ch.SortTitleNum = titleNum(first.NameTitle)
		ch.SortZoneIdx = zoneIdxOr99(first)
		out = append(out, ch)
	}

	//: ---- 步 6：整表四元键排序（`sort_key`，`:678-688`）----
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		ai, bi := chapterRank(a.SortType), chapterRank(b.SortType)
		if ai != bi {
			return ai < bi
		}
		if a.SortTitleNum != b.SortTitleNum {
			return a.SortTitleNum < b.SortTitleNum
		}
		if a.SortZoneIdx != b.SortZoneIdx {
			return a.SortZoneIdx < b.SortZoneIdx
		}
		return a.Key < b.Key
	})
	return out
}

// pluralParts 是「N 个部分」（剿灭与多 zone 组才有副标题）。
func pluralParts(n int) string { return strconv.Itoa(n) + " 个部分" }

// firstNonEmpty 取第一个非空（参照实现那串 `or` 链的 Go 写法；空串算「没有」）。
func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// zoneIdxOr99 复刻 `_zkey` 的第一项：`zone_index` 为 NULL 时算 99。
// ⚠ NULL **不能读成 0** —— 0 是合法值（实测 170 个 zone 就是 0），读成 0 会把它们排到最前。
func zoneIdxOr99(z ZoneRecord) int {
	if z.ZoneIndex == nil {
		return 99
	}
	return *z.ZoneIndex
}

// titleNum 复刻 sort_key 的第二项：`int(name_title)`，取不到算 99。
func titleNum(s string) int {
	if !isAllDigits(s) {
		return 99
	}
	return atoiLoose(s)
}

// campaignTailNum 复刻 `_zkey` 的第二项：**只对 CAMPAIGN** 取 `zone_id` 尾号，其余恒 99。
//
// 参照实现给的理由（`:642-645`）：剿灭那 15 个 zone 的 `zone_index` **全是 0**，
// 只按它会退化成字符串序（`camp_zone_1, camp_zone_10, …, camp_zone_2`），尾号才是真实上线顺序。
func campaignTailNum(z ZoneRecord) int {
	if z.Type != "CAMPAIGN" {
		return 99
	}
	id := z.ZoneID
	i := strings.LastIndex(id, "_")
	if i < 0 {
		return 99
	}
	tail := id[i+1:]
	if !isAllDigits(tail) {
		return 99
	}
	return atoiLoose(tail)
}

// zoneKeyLess 是 parts 内的排序：`_zkey = (zone_index|99, 尾号, zone_id)`。
func zoneKeyLess(a, b ZoneRecord) bool {
	ai, bi := zoneIdxOr99(a), zoneIdxOr99(b)
	if ai != bi {
		return ai < bi
	}
	an, bn := campaignTailNum(a), campaignTailNum(b)
	if an != bn {
		return an < bn
	}
	return a.ZoneID < b.ZoneID
}

// chapterRank 复刻 `CHAPTER_ORDER.index(type) 或 9`：不在表里的排到最后。
func chapterRank(t string) int {
	for i, x := range chapterOrder {
		if x == t {
			return i
		}
	}
	return 9
}
