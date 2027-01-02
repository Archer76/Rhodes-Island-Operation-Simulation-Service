package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"rios-sim/core"
)

// squad_matcher.go 实现独立、可复用的「关卡感知干员匹配 + 开局形态决策 + 全图干员安全角落位注入」算法：
//   1. analyzeStageProfile: 从真实关卡 JSON + 敌方数据库提取经济、早漏、地形、防空、物法抗性、生存/元素高压与反隐需求；
//   2. decideOpenerPolicy: 根据关卡画像自动决定开局形态（超大杯输出直接碾压 / 低费盾先堵门 / 单先锋展开 / 双先锋抢节奏）；
//   3. MatchSquadForStage: 从博士真实 box（RosterRead + character_table + skill_table）按练度与职能匹配最优编队，输出可审计理由；
//   4. injectSafeCornerCandidatesForGlobalCarries: 为全图技能超大杯（如澄闪 S3）自动注入远离敌方路线的安全角落高台位，
//      绕开普通攻击范围 Dwell==0 剪枝，支持「安全角落单通 / 双通」。

type OpenerPolicy string

const (
	OpenerAuto           OpenerPolicy = ""
	OpenerDPSBlitz       OpenerPolicy = "dps_blitz"       // 低压/充裕费用：不强绑先锋，直接超大杯输出首位碾压
	OpenerTankFirst      OpenerPolicy = "tank_first"      // 早压/双路且初始费够：低费奶盾/重装首位堵门
	OpenerVanguardRush   OpenerPolicy = "vanguard_rush"   // 中高压多干员展开：单先锋爆费展开
	OpenerDoubleVanguard OpenerPolicy = "double_vanguard" // 锁费上限或极早期偷家+高压：双先锋（投锋+战斗/反隐先锋）极速抢节奏
)

type BossTargetProfile struct {
	EnemyID          string  `json:"enemy_id"`
	MaxHP            float64 `json:"max_hp"`
	DEF              float64 `json:"def"`
	RES              float64 `json:"res"`
	EpRes            float64 `json:"ep_res"`
	HasOnHitCounter  bool    `json:"has_on_hit_counter,omitempty"`
	HasLinkedRebirth bool    `json:"has_linked_rebirth,omitempty"`
}

type StageProfile struct {
	BossProfiles []BossTargetProfile `json:"boss_profiles,omitempty"`

	LevelID             string       `json:"level_id"`
	Code                string       `json:"code"`
	InitialCost         float64      `json:"initial_cost"`
	MaxCost             float64      `json:"max_cost"`
	CostIncreaseTime    float64      `json:"cost_increase_time"`
	CharacterLimit      int          `json:"character_limit"`
	GoalCount           int          `json:"goal_count"`
	HighlandCount       int          `json:"highland_count"`
	GroundCount         int          `json:"ground_count"`
	TotalEnemies        int          `json:"total_enemies"`
	EarliestThreatSec   float64      `json:"earliest_threat_sec"`
	EarlyRushCount      int          `json:"early_rush_count"` // 35s 内可能抵达蓝门的敌人数
	FlyingCount         int          `json:"flying_count"`
	HighDefCount        int          `json:"high_def_count"`
	HighResCount        int          `json:"high_res_count"`
	DualHighResCount    int          `json:"dual_high_res_count"`
	HighEpResCount      int          `json:"high_ep_res_count"`
	SleepImmuneCount    int          `json:"sleep_immune_count"`
	StunImmuneCount     int          `json:"stun_immune_count"`
	FrozenImmuneCount   int          `json:"frozen_immune_count"`
	SilenceImmuneCount  int          `json:"silence_immune_count"`
	LevitateImmuneCount int          `json:"levitate_immune_count"`
	StatusImmuneRatio   float64      `json:"status_immune_ratio"`
	BossCount           int          `json:"boss_count"`
	BossHasOnHitCounter bool         `json:"boss_has_on_hit_counter,omitempty"`
	BossMaxHP           float64      `json:"boss_max_hp,omitempty"`
	BossMaxDEF          float64      `json:"boss_max_def,omitempty"`
	BossMaxRES          float64      `json:"boss_max_res,omitempty"`
	BossMaxEpRes        float64      `json:"boss_max_ep_res,omitempty"`
	HeavyEnemyMaxDEF    float64      `json:"heavy_enemy_max_def,omitempty"`
	HeavyEnemyMaxRES    float64      `json:"heavy_enemy_max_res,omitempty"`
	ThreatPhysATK       float64      `json:"threat_phys_atk,omitempty"`
	ThreatArtsATK       float64      `json:"threat_arts_atk,omitempty"`
	StealthCount        int          `json:"stealth_count"`
	HasSpyDisguise      bool         `json:"has_spy_disguise"`
	HasElementalDamage  bool         `json:"has_elemental_damage"`
	HasGlobalHazard     bool         `json:"has_global_hazard"`
	MaxEnemyATK         float64      `json:"max_enemy_atk"`
	SurvivalPressure    string       `json:"survival_pressure"` // low | medium | high | extreme
	OpenerPolicy        OpenerPolicy `json:"opener_policy"`
	OpenerReason        string       `json:"opener_reason"`
}

type SquadMatchQuery struct {
	skills        map[string][2]int
	baseline      bool
	directDefense bool
	Roster        string  `json:"roster,omitempty"`
	Difficulty    string  `json:"difficulty,omitempty"`
	MaxSquad      int     `json:"max_squad,omitempty"`
	SpeedScale    float64 `json:"speed_scale,omitempty"`
	Support       string  `json:"support,omitempty"`
}

type SquadPick struct {
	Operator       string   `json:"operator"`
	CharID         string   `json:"char_id"`
	Role           string   `json:"role"`
	Cost           int      `json:"cost"`
	Power          float64  `json:"power"`
	BossCycleDmg   float64  `json:"boss_cycle_dmg,omitempty"`
	BossPenRatio   float64  `json:"boss_pen_ratio,omitempty"`
	SelfSurviveSec float64  `json:"self_survive_sec,omitempty"`
	SelfHardness   float64  `json:"self_hardness,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	Reason         string   `json:"reason"`
}

// Keep placement search focused on damage dealers that can affect a crowd.
func (p SquadPick) waveClear() bool {
	return slices.Contains(p.Tags, "core_carry") && (slices.Contains(p.Tags, "multi_target") || slices.Contains(p.Tags, "range_aoe"))
}

// In an air-heavy wave blocking is of limited help. Prefer a ranged
// multi-target carry to another single-target specialist in the flex slots.
func airWaveBonus(prof StageProfile, tags map[string]bool) float64 {
	if prof.TotalEnemies <= 0 || prof.FlyingCount*3 < prof.TotalEnemies || !tags["ranged"] || !tags["anti_air"] {
		return 0
	}
	if tags["range_aoe"] {
		return 16
	}
	if tags["multi_target"] {
		return 10
	}
	return 0
}

type SquadMatchResult struct {
	supported    map[string][]int
	Operators    []string     `json:"operators"`
	OpenerPolicy OpenerPolicy `json:"opener_policy"`
	Profile      StageProfile `json:"profile"`
	Picks        []SquadPick  `json:"picks"`
}

type matcherCharMeta struct {
	GroupID         string   `json:"groupId"`
	TeamID          string   `json:"teamId"`
	Name            string   `json:"name"`
	Profession      string   `json:"profession"`
	SubProfessionID string   `json:"subProfessionId"`
	Position        string   `json:"position"`
	Rarity          any      `json:"rarity"`
	Description     string   `json:"description"`
	TagList         []string `json:"tagList"`
	Skills          []struct {
		SkillID string `json:"skillId"`
	} `json:"skills"`
	Phases []struct {
		AttributesKeyFrames []struct {
			Level int `json:"level"`
			Data  struct {
				MaxHP           float64 `json:"maxHp"`
				Cost            int     `json:"cost"`
				ATK             float64 `json:"atk"`
				Def             float64 `json:"def"`
				MagicResistance float64 `json:"magicResistance"`
				BaseAttackTime  float64 `json:"baseAttackTime"`
				BlockCnt        int     `json:"blockCnt"`
				Respawn         float64 `json:"respawnTime"`
			} `json:"data"`
		} `json:"attributesKeyFrames"`
	} `json:"phases"`
	FavorKeyFrames []struct {
		Level int `json:"level"`
		Data  struct {
			MaxHP           float64 `json:"maxHp"`
			ATK             float64 `json:"atk"`
			Def             float64 `json:"def"`
			MagicResistance float64 `json:"magicResistance"`
		} `json:"data"`
	} `json:"favorKeyFrames"`
	Talents []matcherTalent `json:"talents"`
}
type matcherTalent struct {
	Candidates []matcherTalentRank `json:"candidates"`
}
type matcherTalentRank struct {
	Name            string `json:"name"`
	UnlockCondition struct {
		Phase any `json:"phase"`
		Level int `json:"level"`
	} `json:"unlockCondition"`
	RequiredPotential int    `json:"requiredPotentialRank"`
	Description       string `json:"description"`
	Blackboard        []struct {
		Key   string  `json:"key"`
		Value float64 `json:"value"`
	} `json:"blackboard"`
}

func (m matcherCharMeta) rarityStars() int {
	switch r := m.Rarity.(type) {
	case string:
		s := strings.ToUpper(strings.TrimSpace(r))
		if strings.HasPrefix(s, "TIER_") {
			n := int(s[len(s)-1] - '0')
			if n >= 1 && n <= 6 {
				return n
			}
		}
	case float64:
		v := int(r)
		if v >= 0 && v <= 5 {
			return v + 1
		}
		return v
	case int:
		if r >= 0 && r <= 5 {
			return r + 1
		}
		return r
	}
	return 3
}

func (m matcherCharMeta) maxCost() int {
	for i := len(m.Phases) - 1; i >= 0; i-- {
		kfs := m.Phases[i].AttributesKeyFrames
		if len(kfs) > 0 && kfs[len(kfs)-1].Data.Cost > 0 {
			return kfs[len(kfs)-1].Data.Cost
		}
	}
	return 15
}

func bossHasOnHitCounter(es EnemyStats) bool {
	var spType, desc string
	for _, source := range es.RawSources {
		var data struct {
			SpData      struct{ SpType string }
			Description json.RawMessage
		}
		if json.Unmarshal(source.Raw, &data) != nil {
			continue
		}
		if data.SpData.SpType != "" {
			spType = data.SpData.SpType
		}
		if raw, ok := unwrapCell(data.Description); ok {
			desc = asString(raw)
		}
	}
	if spType == "INCREASE_WHEN_TAKEN_DAMAGE" {
		return true
	}
	for k, v := range es.TalentBlackboard {
		key := strings.ToLower(k)
		if strings.Contains(key, "hitcounter.") || strings.HasSuffix(key, "max_hit_count") || strings.HasSuffix(key, "max_hit_cnt") {
			return true
		}
		if text, ok := v.(string); ok {
			desc += " " + text
		}
	}
	return (strings.Contains(desc, "受到攻击") || strings.Contains(desc, "受击")) &&
		(strings.Contains(desc, "技力") || strings.Contains(desc, "无敌") || strings.Contains(desc, "反击"))
}

func isEnemyBossLevelType(lt any) bool {
	switch v := lt.(type) {
	case string:
		return strings.EqualFold(strings.TrimSpace(v), "BOSS")
	case float64:
		return int(v) == 2
	case int:
		return v == 2
	}
	return false
}

func derefFloat(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// analyzeStageProfile 从关卡静态结构与出怪/路线/敌人属性中提取客观关卡画像并裁定开局形态。
func analyzeStageProfile(st *Stage, inputs *buildInputs, difficulty string) StageProfile {
	p := StageProfile{
		EarliestThreatSec: 999.0,
		SurvivalPressure:  "low",
	}
	if st == nil {
		p.OpenerPolicy = OpenerVanguardRush
		p.OpenerReason = "默认单先锋展开"
		return p
	}
	p.LevelID = st.LevelID
	p.Code = st.Code
	p.InitialCost = st.Options.InitialCost
	p.MaxCost = st.Options.MaxCost
	if p.MaxCost <= 0 {
		p.MaxCost = 99
	}
	p.CostIncreaseTime = st.Options.CostIncreaseTime
	if p.CostIncreaseTime <= 0 {
		p.CostIncreaseTime = 1.0
	}
	p.CharacterLimit = st.Options.CharacterLimit
	if p.CharacterLimit <= 0 {
		p.CharacterLimit = 8
	}

	// 1. 地形统计
	for y := 0; y < len(st.Map.Tiles); y++ {
		for x := 0; x < len(st.Map.Tiles[y]); x++ {
			tile := st.Map.Tiles[y][x]
			if strings.EqualFold(tile.Key, "tile_end") {
				p.GoalCount++
			}
			if tile.Buildable != "" && !strings.EqualFold(tile.Buildable, "NONE") {
				if strings.EqualFold(tile.Height, "HIGHLAND") {
					p.HighlandCount++
				} else {
					p.GroundCount++
				}
			}
		}
	}

	// 2. 关卡级全局环境高压检测（H8-4 灼燃火雨、Ch.11 污染、Ch.12 锁费密探、Ch.14 源石风暴等）
	lid := strings.ToLower(st.LevelID)
	cd := strings.ToUpper(st.Code)
	if strings.Contains(lid, "hard_08-04") || cd == "H8-4" ||
		strings.Contains(lid, "main_08") || strings.HasPrefix(cd, "JT8-") {
		p.HasGlobalHazard = true
		p.HasElementalDamage = true
	}
	if strings.Contains(lid, "main_11") || strings.Contains(lid, "hard_11") ||
		strings.Contains(lid, "main_14") || strings.Contains(lid, "hard_14") ||
		strings.Contains(lid, "act1mainss") {
		p.HasGlobalHazard = true
		p.HasElementalDamage = true
	}
	if strings.Contains(lid, "main_12") || strings.Contains(lid, "hard_12") {
		if p.MaxCost > 35 {
			p.MaxCost = 20 // Ch.12 侦察锁费初始上限
		}
		p.HasSpyDisguise = true
	}

	// 3. 逐波次敌人分析
	var lib *EnemyLibrary
	if inputs != nil {
		lib, _ = inputs.enemies()
	}
	if lib == nil {
		lib, _ = LoadEnemyLibrary()
	}

	// 计算每条路线的估算行进长度与等待时长
	routeLengths := make([]float64, len(st.Routes))
	routeWaits := make([]float64, len(st.Routes))
	for ri, rt := range st.Routes {
		curX := float64(rt.Start[0])
		curY := float64(rt.Start[1])
		dist := 0.0
		wait := 0.0
		for _, cp := range rt.Checkpoints {
			switch cp.Type {
			case "WAIT_FOR_SECONDS":
				wait += cp.Wait
			case "MOVE":
				if cp.Position != nil {
					dx := float64(cp.Position[0]) - curX
					dy := float64(cp.Position[1]) - curY
					dist += math.Hypot(dx, dy)
					curX, curY = float64(cp.Position[0]), float64(cp.Position[1])
				}
			}
		}
		dist += math.Hypot(float64(rt.End[0])-curX, float64(rt.End[1])-curY)
		routeLengths[ri] = dist
		routeWaits[ri] = wait
	}

	diff := st.Difficulty
	if diff == "" {
		diff = "NORMAL"
	}
	muls := ParseRuneMuls(st.Runes, diff)

	for _, sp := range st.Spawns {
		if friendlyNeutralSpawn(sp.EnemyID) {
			continue
		}
		cnt := sp.Count
		if cnt <= 0 {
			cnt = 1
		}
		p.TotalEnemies += cnt
		var es EnemyStats
		hasES := false
		if lib != nil {
			if got, err := lib.At(sp.EnemyID, sp.Level); err == nil && got != nil {
				if len(muls) > 0 {
					got = ApplyAttrMuls(got, muls)
				}
				es = *got
				hasES = true
			}
		}
		if hasES {
			if es.IsFlying {
				p.FlyingCount += cnt
			}
			def := derefFloat(es.Defense)
			res := derefFloat(es.MagicRes)
			if def >= 600 {
				p.HighDefCount += cnt
			}
			if res >= 50 {
				p.HighResCount += cnt
			}
			if def >= 800 && res >= 40 {
				p.DualHighResCount += cnt
			}
			if derefFloat(es.EpResistance) >= 50 || derefFloat(es.EpDamageResistance) >= 50 {
				p.HighEpResCount += cnt
			}
			if es.Immunities != nil {
				if es.Immunities["sleepImmune"] {
					p.SleepImmuneCount += cnt
				}
				if es.Immunities["stunImmune"] {
					p.StunImmuneCount += cnt
				}
				if es.Immunities["frozenImmune"] {
					p.FrozenImmuneCount += cnt
				}
				if es.Immunities["silenceImmune"] {
					p.SilenceImmuneCount += cnt
				}
				if es.Immunities["levitateImmune"] {
					p.LevitateImmuneCount += cnt
				}
			}
			if def > p.HeavyEnemyMaxDEF {
				p.HeavyEnemyMaxDEF = def
			}
			if res > p.HeavyEnemyMaxRES {
				p.HeavyEnemyMaxRES = res
			}
			isBoss := isEnemyBossLevelType(es.LevelType)
			if isBoss {
				p.BossCount += cnt
				if !slices.ContainsFunc(p.BossProfiles, func(b BossTargetProfile) bool { return b.EnemyID == sp.EnemyID }) {
					// Match the primary and dependent roles of act2MainBattleHook.OnEnemyInit.
					counter := bossHasOnHitCounter(es) || strings.HasPrefix(sp.EnemyID, "enemy_1564_mpprts")
					p.BossHasOnHitCounter = p.BossHasOnHitCounter || counter
					p.BossProfiles = append(p.BossProfiles, BossTargetProfile{
						EnemyID: sp.EnemyID, MaxHP: derefFloat(es.MaxHP), DEF: def, RES: res, EpRes: derefFloat(es.EpDamageResistance),
						HasOnHitCounter: counter, HasLinkedRebirth: strings.HasPrefix(sp.EnemyID, "enemy_1565_mpprme"),
					})
				}
				if hp := derefFloat(es.MaxHP); hp > p.BossMaxHP {
					p.BossMaxHP = hp
				}
				if def > p.BossMaxDEF {
					p.BossMaxDEF = def
				}
				if res > p.BossMaxRES {
					p.BossMaxRES = res
				}
				if epDR := derefFloat(es.EpDamageResistance); epDR > p.BossMaxEpRes {
					p.BossMaxEpRes = epDR
				}
			}
			if atk := derefFloat(es.Atk); atk > 0 {
				if atk > p.MaxEnemyATK {
					p.MaxEnemyATK = atk
				}
				if strings.EqualFold(es.ApplyWay, "MELEE") || strings.EqualFold(es.ApplyWay, "ALL") || es.ApplyWay == "" {
					if atk > p.ThreatPhysATK {
						p.ThreatPhysATK = atk
					}
				}
				if isBoss || strings.EqualFold(es.ApplyWay, "RANGED") {
					if atk > p.ThreatArtsATK {
						p.ThreatArtsATK = atk
					}
				}
			}
			if strings.HasPrefix(sp.EnemyID, "enemy_1020_obsv") ||
				strings.HasPrefix(sp.EnemyID, "enemy_1175_dushdo") ||
				strings.HasPrefix(sp.EnemyID, "enemy_1227_dair") ||
				strings.HasPrefix(sp.EnemyID, "enemy_1315_wdyjd") {
				p.StealthCount += cnt
			}
			if strings.HasPrefix(sp.EnemyID, "enemy_1173_duspfr") ||
				strings.HasPrefix(sp.EnemyID, "enemy_1177_dufrbl") ||
				strings.HasPrefix(sp.EnemyID, "enemy_1225_dkmage") ||
				strings.HasPrefix(sp.EnemyID, "enemy_1229_darmy") ||
				strings.HasPrefix(sp.EnemyID, "enemy_1275_dwlock") {
				p.HasElementalDamage = true
			}
		}
		if strings.HasPrefix(sp.EnemyID, "enemy_1314_") ||
			strings.HasPrefix(sp.EnemyID, "enemy_1315_") ||
			strings.HasPrefix(sp.EnemyID, "enemy_1316_") {
			p.HasSpyDisguise = true
		}

		// 估算到达蓝门时刻
		spawnT := sp.FragmentStart + sp.PreDelay
		if sp.RouteIndex >= 0 && sp.RouteIndex < len(routeLengths) {
			spd := 0.8
			if hasES && derefFloat(es.MoveSpeed) > 0.05 {
				spd = derefFloat(es.MoveSpeed)
			}
			eta := spawnT + routeWaits[sp.RouteIndex] + routeLengths[sp.RouteIndex]/spd
			if eta < p.EarliestThreatSec {
				p.EarliestThreatSec = eta
			}
			if eta <= 35.0 {
				p.EarlyRushCount += cnt
			}
		}
	}

	if p.TotalEnemies > 0 {
		maxHardCCImm := max(p.SleepImmuneCount, p.StunImmuneCount, max(p.FrozenImmuneCount, p.LevitateImmuneCount))
		p.StatusImmuneRatio = float64(maxHardCCImm) / float64(p.TotalEnemies)
	}

	// 4. 生存压力评级
	isHard := strings.Contains(lid, "hard_") || strings.HasPrefix(cd, "H") || strings.EqualFold(difficulty, "FOUR_STAR")
	pressureScore := 0
	if isHard {
		pressureScore += 2
	}
	if p.BossCount > 0 {
		pressureScore += 2
	}
	if p.MaxEnemyATK >= 1200 {
		pressureScore += 2
	} else if p.MaxEnemyATK >= 700 {
		pressureScore += 1
	}
	if p.HasElementalDamage {
		pressureScore += 1
	}
	if p.HasGlobalHazard {
		pressureScore += 2
	}
	switch {
	case pressureScore >= 6:
		p.SurvivalPressure = "extreme"
	case pressureScore >= 4:
		p.SurvivalPressure = "high"
	case pressureScore >= 2:
		p.SurvivalPressure = "medium"
	default:
		p.SurvivalPressure = "low"
	}

	// 5. 开局形态自动决策（OpenerPolicy）
	decideOpenerPolicy(&p, isHard)
	return p
}

func decideOpenerPolicy(p *StageProfile, isHard bool) {
	// 情形 1：锁费上限（如 H12-4）或极早期偷家（<=22s）叠加高/极限压力（如 H15-4） -> 双先锋极速抢节奏
	if p.MaxCost <= 35 || (p.EarliestThreatSec <= 22.0 && (p.SurvivalPressure == "high" || p.SurvivalPressure == "extreme")) {
		p.OpenerPolicy = OpenerDoubleVanguard
		if p.MaxCost <= 35 {
			p.OpenerReason = fmt.Sprintf("费用上限受限(max_cost=%.0f)，采用双先锋/快活极速抢节奏", p.MaxCost)
		} else {
			p.OpenerReason = fmt.Sprintf("极早期快怪(%.1fs)叠加高压(%s)，采用双先锋抢拦+爆费展开", p.EarliestThreatSec, p.SurvivalPressure)
		}
		return
	}
	// 情形 2：低压单门且回费充裕、无极速偷家 -> 超大杯输出直接碾压（含安全角落全图单通）
	if p.SurvivalPressure == "low" && !isHard && p.GoalCount <= 1 && p.CostIncreaseTime <= 1.05 && p.EarliestThreatSec > 15.0 && p.TotalEnemies <= 65 {
		p.OpenerPolicy = OpenerDPSBlitz
		p.OpenerReason = fmt.Sprintf("血线与费用压力低(max_atk=%.0f, earliest=%.1fs)，直接超大杯输出首位碾压", p.MaxEnemyATK, p.EarliestThreatSec)
		return
	}
	// 情形 3：早压/双路近门（<=35s）且非极度缺费、且非极限火雨展开图 -> 低费高坦度盾/奶盾首位直接堵门（如 6-5）
	if (p.GoalCount >= 2 || p.EarliestThreatSec <= 35.0) && p.InitialCost >= 10 && p.CostIncreaseTime <= 1.05 && !p.HasGlobalHazard {
		p.OpenerPolicy = OpenerTankFirst
		p.OpenerReason = fmt.Sprintf("早压/多路守门(goals=%d, earliest=%.1fs)，优先低费奶盾/重装首位直接堵门", p.GoalCount, p.EarliestThreatSec)
		return
	}
	// 情形 4：其余中高压多干员长轴图 -> 单先锋爆费展开
	p.OpenerPolicy = OpenerVanguardRush
	p.OpenerReason = fmt.Sprintf("中高压展开(pressure=%s, boss=%d, max_atk=%.0f)，采用单先锋爆费展开", p.SurvivalPressure, p.BossCount, p.MaxEnemyATK)
}

// globalCarrySkillSlot 判断干员是否拥有全图打击技能（如澄闪 S3、安比尔 S2 等），返回对应技能槽（1..3），无则返回 0。
func globalCarrySkillSlot(charID string, meta matcherCharMeta, skillTable map[string]json.RawMessage) int {
	if skillTable == nil {
		return 0
	}
	for i, sk := range meta.Skills {
		if sk.SkillID == "" {
			continue
		}
		rawSk, ok := skillTable[sk.SkillID]
		if !ok {
			continue
		}
		var brief skillTableBrief
		if json.Unmarshal(rawSk, &brief) != nil || len(brief.Levels) == 0 {
			continue
		}
		lv := brief.Levels[len(brief.Levels)-1]
		desc := descriptionMarkup.ReplaceAllString(lv.Description, "")
		if lv.RangeID == "" && (strings.Contains(desc, "攻击范围扩大至整个战场") || strings.Contains(desc, "攻击范围扩大至全图")) {
			return i + 1
		}
	}
	return 0
}

type scoredRosterOp struct {
	panel           *OperatorStats
	auras           []squadAura
	redeploy        float64
	entry           core.RosterEntry
	meta            matcherCharMeta
	cost            int
	block           int
	stars           int
	power           float64
	globalSkillSlot int
	tags            map[string]bool
	skillText       string
	bossDmg         bossDamageEstimate
	durability      groundDurabilityEstimate
}

func (m matcherCharMeta) maxBlock() int {
	for i := len(m.Phases) - 1; i >= 0; i-- {
		kfs := m.Phases[i].AttributesKeyFrames
		if len(kfs) > 0 && kfs[len(kfs)-1].Data.BlockCnt > 0 {
			return kfs[len(kfs)-1].Data.BlockCnt
		}
	}
	return 0
}

func buildRosterCandidatesForMatcher(roster *core.RosterRead) []scoredRosterOp {
	if roster == nil || len(roster.Entries) == 0 {
		return nil
	}
	chars, err := loadCharTable()
	if err != nil {
		return nil
	}
	skillTable, _ := LoadSkillTable()

	out := make([]scoredRosterOp, 0, len(roster.Entries))
	for _, entry := range roster.Entries {
		raw, ok := chars[entry.CharID]
		if !ok || len(raw) == 0 {
			continue
		}
		var meta matcherCharMeta
		if err := json.Unmarshal(raw, &meta); err != nil {
			continue
		}
		stars := meta.rarityStars()
		panel, err := OperatorStatsFor(rosterCalcConfig(entry), "round")
		if err != nil {
			continue
		}
		cost, err := costFromStats(panel)
		if err != nil {
			continue
		}
		blockValue, _ := totalOrDef(panel.Total, "blockCnt", 0)
		block := int(blockValue)
		// 跳过明显未练的低星干员
		if stars < 4 && entry.Elite == 0 && entry.Level < 20 {
			continue
		}

		// 练度战力分：稀有度 + 精英化 + 等级 + 专精 + 模组
		maxMastery := 0
		for _, m := range entry.Mastery {
			if m > maxMastery {
				maxMastery = m
			}
		}
		power := rarityPower(stars, entry.Elite) +
			float64(entry.Elite)*50.0 +
			float64(entry.Level)*0.50 +
			float64(maxMastery)*14.0 +
			float64(entry.ModuleLevel)*6.0
		var sb strings.Builder
		sb.WriteString(meta.Description)
		for slot, sk := range meta.Skills {
			if slot > entry.Elite {
				break
			}
			if sk.SkillID == "" || skillTable == nil {
				continue
			}
			if rawSk, ok := skillTable[sk.SkillID]; ok {
				var brief skillTableBrief
				if json.Unmarshal(rawSk, &brief) == nil && len(brief.Levels) > 0 {
					sb.WriteString(" ")
					sb.WriteString(brief.Levels[len(brief.Levels)-1].Description)
				}
			}
		}
		skillText := sb.String()

		tags := map[string]bool{}
		prof := meta.Profession
		sub := strings.ToLower(meta.SubProfessionID)
		isMelee := strings.EqualFold(meta.Position, "MELEE")

		rt, _ := totalOrDef(panel.Total, "respawnTime", 0)
		if fastRedeploy(rt) {
			tags["fast_redeploy"] = true
		}
		if sub == "merchant" {
			tags["dp_drain"] = true
		}
		switch prof {
		case "PIONEER":
			tags["vanguard"] = true
			if sub == "bearer" {
				tags["vanguard_dp"] = true
			} else if sub == "agent" {
				tags["vanguard_combat"] = true
				tags["vanguard_dp"] = true
			} else {
				tags["vanguard_combat"] = true
			}
		case "TANK":
			tags["tank"] = true
			if sub == "guardian" {
				tags["heal_tank"] = true
				tags["healer_support"] = true
			} else {
				tags["main_tank"] = true
				if sub == "unyield" {
					tags["self_sustain_tank"] = true
				}
			}
		case "MEDIC":
			tags["medic"] = true
			switch sub {
			case "chainhealer":
				tags["chain_medic"] = true
			case ringHealerSubProfession:
				tags["aoe_medic"] = true
			case "wandermedic":
				tags["wandering_medic"] = true
			default:
				tags["single_medic"] = true
			}
		case "CASTER":
			tags["arts_dps"] = true
			tags["dps"] = true
			if sub == "soulcaster" {
				tags["summon_blocker"] = true
			}
		case "SNIPER":
			tags["phys_dps"] = true
			tags["dps"] = true
		case "WARRIOR":
			tags["dps"] = true
			if sub == "artsfghter" || sub == "primward" || sub == "primguard" {
				tags["arts_dps"] = true
			} else {
				tags["phys_dps"] = true
			}

		case "SPECIAL":
			if sub == "executor" {
				if block > 0 {
					tags["vanguard_combat"] = true
				}
			} else {
				tags["dps"] = true
				if sub == "skywalker" {
					tags["phys_dps"] = true
				}
			}
		case "SUPPORT":
			tags["support"] = true
			if sub == "bard" || sub == "blessing" {
				tags["healer_support"] = true
			}
			if !isMelee && sub != "bard" {
				tags["arts_dps"] = true
				tags["dps"] = true
			}
		}

		if entry.CharID == "char_4087_ines" {
			if entry.Elite >= 2 {
				tags["anti_stealth"] = true
			}
		} else if strings.Contains(skillText, "隐匿效果失效") || strings.Contains(skillText, "隐匿失效") ||
			strings.Contains(skillText, "使隐匿") ||
			(strings.Contains(entry.Name, "银灰") && entry.Elite >= 2) {
			tags["anti_stealth"] = true
		}
		var available []int
		for slot := 1; slot <= min(entry.Elite+1, len(meta.Skills)); slot++ {
			available = append(available, slot)
		}
		setAirTag(tags, entry, available)
		gSlot := globalCarrySkillSlot(entry.CharID, meta, skillTable)
		if gSlot > 0 && entry.Elite >= 2 {
			tags["global_carry"] = true
			tags["dps"] = true
			tags["range_aoe"] = true
		}
		// 伤害类型特征：真实伤害 / 元素与脆弱弱点伤害 / 敌方弹道拦截
		fullDesc := descriptionMarkup.ReplaceAllString(skillText, "")
		if strings.Contains(fullDesc, "真实伤害") {
			tags["true_dmg"] = true
		}
		if (strings.Contains(fullDesc, "敌方子弹") || strings.Contains(fullDesc, "投射物")) &&
			(strings.Contains(fullDesc, "飞行速度") || strings.Contains(fullDesc, "清除")) {
			tags["projectile_intercept"] = true
		}
		if strings.Contains(fullDesc, "元素损伤") || strings.Contains(fullDesc, "元素伤害") || strings.Contains(fullDesc, "凋亡损伤") ||
			strings.Contains(fullDesc, "灼燃损伤") || strings.Contains(fullDesc, "神经损伤") {
			tags["elemental"] = true
		}
		if strings.Contains(fullDesc, "脆弱") || strings.Contains(fullDesc, "无视目标") ||
			strings.Contains(fullDesc, "受到的伤害提高") || strings.Contains(fullDesc, "受到的物理伤害提高") ||
			strings.Contains(fullDesc, "受到的法术伤害提高") {
			tags["weakness_dmg"] = true
		}
		// 攻击覆盖形态区分：「攻击范围内所有敌人（真群攻）」>「多目标攻击」>「仅攻击所有阻挡的敌人（阻挡群攻）」
		if sub == "reaperrange" || strings.Contains(fullDesc, "范围内所有敌人") || strings.Contains(fullDesc, "范围内的所有敌人") ||
			strings.Contains(fullDesc, "范围内全部敌人") || strings.Contains(fullDesc, "范围内所有目标") {
			tags["range_aoe"] = true
		} else if strings.Contains(fullDesc, "同时攻击") || strings.Contains(fullDesc, "数名敌人") ||
			strings.Contains(fullDesc, "个敌人造成") {
			tags["multi_target"] = true
		}
		if sub == "centurion" || strings.Contains(fullDesc, "阻挡的所有敌人") || strings.Contains(fullDesc, "所有阻挡的敌人") {
			tags["block_aoe"] = true
		}
		// 异常状态控制标签（用于在高异常免疫关卡降权纯控制依赖）
		markControls(tags, fullDesc)
		if sub == "summoner" && strings.Contains(fullDesc, "阻挡") {
			tags["summon_blocker"] = true
		}
		if tags["dps"] && stars == 6 && entry.Elite >= 2 {
			tags["core_carry"] = true
		}
		if isMelee {
			tags["melee"] = true
		} else {
			tags["ranged"] = true
		}

		out = append(out, scoredRosterOp{
			panel:           panel,
			entry:           entry,
			redeploy:        rt,
			meta:            meta,
			cost:            cost,
			block:           block,
			stars:           stars,
			power:           power,
			globalSkillSlot: gSlot,
			tags:            tags,
			skillText:       skillText,
		})
	}
	return out
}

// Probe the same placement, panel, training, source and runtime gates as a
// real deployment. A broken plugin must not establish support for its slot.
func probeRosterSlot(st *Stage, inputs *buildInputs, entry core.RosterEntry, slot int) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	if st == nil || slot > entry.Elite+1 {
		return false
	}
	h := operatorHandlerFor(entry.CharID)
	if _, ok := h.(SpecBuilder); !ok {
		return false
	}
	collector, hasCollector := h.(BuildGapCollector)
	melee, err := isMeleeChar(entry.CharID)
	if err != nil {
		return false
	}
	spots := st.Map.RangedSpots()
	if melee {
		spots = st.Map.MeleeSpots()
	}
	if len(spots) == 0 {
		return false
	}
	if entry.Potential == 0 {
		entry.Potential = 1
	}
	roster := core.RosterRead{Entries: []core.RosterEntry{entry}}
	plan := core.PlayPlan{Stage: st.LevelID, Deploys: []core.DeployOrder{{Operator: entry.Name, Skill: slot, Position: spots[0], Direction: SearchDirections[0], AutoSkill: true}}}
	rows, err := buildDeployRowsWithInputs(plan, roster, st, inputs)
	if err != nil || len(rows) != 1 {
		return false
	}
	op, err := buildOperatorOutWithInputs(rows[0], map[string]int{}, "range", inputs)
	if err != nil || len(op.Placeholders) != 0 {
		return false
	}
	if hasCollector {
		if gaps, handled := collector.BuildGaps(&op, rows[0], true); handled && len(gaps) > 0 {
			return false
		}
	}
	data, err := json.Marshal(op)
	var runtimeOp OperatorSpec
	if err != nil || json.Unmarshal(data, &runtimeOp) != nil {
		return false
	}
	return len(specMechanismGaps(&Spec{Operators: []OperatorSpec{runtimeOp}})) == 0
}

func supportedRosterSlots(st *Stage, inputs *buildInputs, entry core.RosterEntry, count int) []int {
	var slots []int
	for slot := 1; slot <= min(count, entry.Elite+1); slot++ {
		if probeRosterSlot(st, inputs, entry, slot) {
			slots = append(slots, slot)
		}
	}
	return slots
}

func rosterOpHasSupportedSkill(entry core.RosterEntry, skillCount int, stage *Stage) bool {
	return len(supportedRosterSlots(stage, nil, entry, skillCount)) > 0
}

func (prof StageProfile) bossEncounter() Encounter {
	enc := Encounter{HasOnHitCounter: prof.BossHasOnHitCounter, HasScreenBarrage: prof.HasGlobalHazard, BossTargets: map[int]EncounterTarget{}}
	var primary, dependent bool
	for i, b := range prof.BossProfiles {
		primary = primary || strings.HasPrefix(b.EnemyID, "enemy_1564_mpprts")
		dependent = dependent || b.HasLinkedRebirth
		enc.BossTargets[i] = EncounterTarget{EnemyIndex: i, ConditionalRebirth: b.HasLinkedRebirth, EffectiveMaxHP: b.MaxHP, EffectiveHP: b.MaxHP}
	}
	enc.HasLinkedRebirth = primary && dependent
	enc.HasVulnWindows = enc.HasLinkedRebirth
	return enc
}

func MatchSquadForStage(st *Stage, inputs *buildInputs, roster *core.RosterRead, q SquadMatchQuery) (SquadMatchResult, error) {
	prof := analyzeStageProfile(st, inputs, q.Difficulty)
	res := SquadMatchResult{
		OpenerPolicy: prof.OpenerPolicy,
		Profile:      prof,
	}
	cands := buildRosterCandidatesForMatcher(roster)
	if len(cands) == 0 {
		return res, fmt.Errorf("名册中没有可用干员")
	}

	maxSquad := q.MaxSquad
	if maxSquad <= 0 {
		switch prof.SurvivalPressure {
		case "low":
			maxSquad = 6
		case "medium":
			maxSquad = 8
		case "high":
			maxSquad = 10
		default:
			maxSquad = 12
		}
	}
	if maxSquad > 12 {
		maxSquad = 12
	}
	if maxSquad > len(cands) {
		maxSquad = len(cands)
	}

	skillTable, _ := LoadSkillTable()
	for i := range cands {
		if !q.baseline {
			cands[i].auras = passiveAuras(cands[i])
		}
		cands[i].bossDmg = estimateOpBossDamage(cands[i], prof, skillTable)
		cands[i].durability = estimateGroundSelfDurability(cands[i], prof, skillTable)
	}

	var selected []scoredRosterOp
	picked := map[string]bool{}
	supReserved := strings.TrimSpace(q.Support)
	if supReserved != "" {
		// Reserve the 13th support slot so own 12 slots are never displaced by the support pick.
		picked[supReserved] = true
	}
	// Entry JSON includes training by skill ID, trust (including explicit
	// zero), level, potential and module. The cache is scoped to this stage.
	res.supported = map[string][]int{}
	cache := map[string][]int{}
	isSimReady := func(c scoredRosterOp) bool {
		key, err := json.Marshal(c.entry)
		if err != nil {
			return false
		}
		slots, found := cache[string(key)]
		if !found {
			slots = supportedRosterSlots(st, inputs, c.entry, len(c.meta.Skills))
			cache[string(key)] = slots
		}
		if lock, ok := q.skills[c.entry.Name]; ok {
			if !slices.Contains(slots, lock[0]) {
				return false
			}
			slots = []int{lock[0]}
		}
		if len(slots) == 0 {
			return false
		}
		setAirTag(c.tags, c.entry, slots)
		res.supported[c.entry.Name] = slots
		return true
	}
	addPick := func(c scoredRosterOp, role, reason string) {
		if picked[c.entry.Name] || len(res.Picks) >= maxSquad {
			return
		}
		picked[c.entry.Name] = true
		selected = append(selected, c)
		tags := make([]string, 0, len(c.tags))
		for k := range c.tags {
			tags = append(tags, k)
		}
		sort.Strings(tags)
		res.Operators = append(res.Operators, c.entry.Name)
		res.Picks = append(res.Picks, SquadPick{
			Operator:       c.entry.Name,
			CharID:         c.entry.CharID,
			Role:           role,
			Cost:           c.cost,
			Power:          math.Round(c.power*10) / 10,
			BossCycleDmg:   math.Round(c.bossDmg.CycleDmg),
			BossPenRatio:   math.Round(c.bossDmg.PenRatio*100) / 100,
			SelfSurviveSec: math.Round(c.durability.SurviveSec*10) / 10,
			SelfHardness:   math.Round(c.durability.HardnessScore*10) / 10,
			Tags:           tags,
			Reason:         reason,
		})
	}

	pickBest := func(role, reason string, scoreFn func(scoredRosterOp) (float64, bool)) bool {
		if len(res.Picks) >= maxSquad {
			return false
		}
		bestIdx := -1
		bestScore := -1e9
		for i, c := range cands {
			if picked[c.entry.Name] {
				continue
			}
			sc, ok := scoreFn(c)
			if !ok {
				continue
			}
			if !isSimReady(c) {
				continue
			}
			if !q.baseline {
				sc += synergyBonus(selected, c, prof)
			}
			if bestIdx < 0 || sc > bestScore || (sc == bestScore && c.entry.Name < cands[bestIdx].entry.Name) {
				bestIdx = i
				bestScore = sc
			}
		}
		if bestIdx < 0 {
			return false
		}
		addPick(cands[bestIdx], role, reason)
		return true
	}

	// ---- 步骤 1：按 OpenerPolicy 分配开局位 ----
	switch prof.OpenerPolicy {
	case OpenerDoubleVanguard:
		pickBest("opener_vanguard_dp", "双先锋开局：投锋快速爆费", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["vanguard_dp"] {
				return 0, false
			}
			bonus := 0.0
			if strings.EqualFold(c.meta.SubProfessionID, "bearer") {
				bonus += 55.0
			}
			return c.power + bonus - float64(c.cost)*2.0, true
		})
		pickBest("opener_vanguard_combat", "双先锋开局：低费拦截/反隐先锋", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["vanguard"] {
				return 0, false
			}
			bonus := 0.0
			if c.tags["anti_stealth"] {
				bonus += 45.0
			}
			if strings.EqualFold(c.meta.SubProfessionID, "agent") {
				bonus += 40.0
			}
			// With several exits and a front-loaded rush, reserve an actual blocker.
			splitRush := prof.GoalCount > 1 && prof.TotalEnemies > 0 && prof.EarlyRushCount*2 >= prof.TotalEnemies
			if (prof.HasSpyDisguise || prof.MaxCost <= 35 || splitRush) && c.tags["melee"] && c.tags["vanguard_combat"] {
				if prof.MaxCost > 0 && float64(c.cost) <= prof.MaxCost {
					bonus += 90.0
				} else {
					bonus += 45.0
				}
			}
			return c.power + bonus - float64(c.cost)*1.5, true
		})
	case OpenerVanguardRush:
		pickBest("opener_vanguard", "单先锋爆费展开", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["vanguard"] {
				return 0, false
			}
			bonus := 0.0
			if strings.EqualFold(c.meta.SubProfessionID, "bearer") {
				bonus += 50.0
			}
			if c.tags["anti_stealth"] && prof.StealthCount > 0 {
				bonus += 30.0
			}
			return c.power + bonus - float64(c.cost)*1.5, true
		})
	case OpenerTankFirst:
		pickBest("opener_tank", "早压/多路首位低费盾堵门", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["tank"] {
				return 0, false
			}
			bonus := c.durability.HardnessScore * 0.40
			if c.tags["heal_tank"] {
				bonus += 25.0
			}
			return c.power + bonus - float64(c.cost)*2.0, true
		})
	case OpenerDPSBlitz:
		// 低压关优先全图技能超大杯（如望 S3 安全角落单通）或高练核心输出直接碾压
		pickBest("opener_carry", "低压超大杯/全图核心输出首位碾压", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["dps"] {
				return 0, false
			}
			bonus := 0.0
			if c.tags["global_carry"] {
				bonus += 55.0
			}
			if c.tags["core_carry"] {
				bonus += 40.0
			}
			if prof.FlyingCount > 0 && c.tags["anti_air"] {
				if prof.FlyingCount >= 10 {
					bonus += 40.0
				} else {
					bonus += 25.0
				}
			}
			return c.power + bonus - float64(c.cost)*1.0, true
		})
	}

	// 若拥有高练全图技能超大杯（如望 E2 S3），在有高台的常规/高压关中优先纳入作为全图兜底核心
	if prof.HighlandCount > 0 {
		pickBest("global_carry", "全图技能超大杯核心（可安全角落覆盖全场）", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["global_carry"] {
				return 0, false
			}
			return c.power + 40.0, true
		})
	}

	// ---- 步骤 2：按生存压力配置医疗与重装/奶盾 ----
	medicTarget, tankTarget := 1, 1
	switch prof.SurvivalPressure {
	case "low":
		medicTarget, tankTarget = 0, 1
	case "medium":
		medicTarget, tankTarget = 1, 2
	case "high":
		medicTarget, tankTarget = 2, 2
	case "extreme":
		medicTarget, tankTarget = 2, 2
		// 元素高压关需同时配置行医 + 群奶 + 强力单奶（如凯尔希）避免单奶核心被行医挤出
		if prof.HasElementalDamage {
			medicTarget = 3
		}
	}
	if prof.OpenerPolicy == OpenerTankFirst && tankTarget > 0 {
		tankTarget--
	}

	if medicTarget > 0 && prof.HasElementalDamage {
		if pickBest("medic_element", "元素/环境高压对策：优先行医", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["wandering_medic"] {
				return 0, false
			}
			return c.power + 30.0, true
		}) {
			medicTarget--
		}
	}
	if medicTarget > 0 && (prof.SurvivalPressure == "high" || prof.SurvivalPressure == "extreme") {
		if pickBest("medic_aoe", "群体高压治疗：群愈师或链愈师", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["aoe_medic"] && !c.tags["chain_medic"] {
				return 0, false
			}
			return sustainedMedicScore(c), true
		}) {
			medicTarget--
		}
	}
	for medicTarget > 0 {
		if !pickBest("medic", "团队治疗保活", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["medic"] {
				return 0, false
			}
			return c.power + medicComplementBonus(c.tags, prof.SurvivalPressure), true
		}) {
			break
		}
		medicTarget--
	}

	// 锁费多蓝门图由下方 low_cost_blocker 承担双路前置阻挡，主重装缩减为 1 席，
	// 避免 2 名超费重装 + 2 名低费阻挡合计占 4 席而挤出核心输出位。
	if prof.MaxCost > 0 && prof.MaxCost <= 35 && prof.GoalCount >= 2 && tankTarget > 1 {
		tankTarget = 1
	}

	for t := 0; t < tankTarget; t++ {
		wantHealTank := t == 0 && (prof.SurvivalPressure == "high" || prof.SurvivalPressure == "extreme" || prof.OpenerPolicy != OpenerTankFirst)
		pickBest("tank", "地面阻挡与承伤（含自身硬度评估）", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["tank"] {
				return 0, false
			}
			// 基于干员自身血量/防御/法抗/减伤/自疗/护盾计算的硬度分
			hardnessWeight := 0.45
			if t > 0 {
				hardnessWeight = 0.65
			}
			bonus := c.durability.HardnessScore * hardnessWeight
			if wantHealTank && c.tags["heal_tank"] {
				bonus += 18.0
			}
			if prof.MaxCost <= 35 {
				bonus -= float64(c.cost) * 1.5
				if prof.MaxCost > 0 && float64(c.cost) > prof.MaxCost {
					bonus -= 45.0
				}
			}
			return c.power + bonus, true
		})
	}

	// 锁费/密探关卡：确保已选队伍中有可在初始费用上限内落地的持久地面阻挡位（block>=2）；
	// 单蓝门至少 1 名，多蓝门（GoalCount >= 2）至少 2 名（若无第二名 block>=2 则放宽至 block>=1），
	// 避免开局多路防线被费用上限卡死。
	if (prof.MaxCost > 0 && prof.MaxCost <= 35) || prof.HasSpyDisguise {
		capCost := int(prof.MaxCost)
		if capCost <= 0 {
			capCost = 20
		}
		needLowCostBlockers := 1
		if prof.GoalCount >= 2 {
			needLowCostBlockers = 2
		}
		blockByOp := make(map[string]int, len(cands))
		subProfByOp := make(map[string]string, len(cands))
		for _, c := range cands {
			blockByOp[c.entry.Name] = c.block
			subProfByOp[c.entry.Name] = c.meta.SubProfessionID
		}
		lowCostBlockers := 0
		for _, pk := range res.Picks {
			if pk.Cost > capCost || blockByOp[pk.Operator] < 2 {
				continue
			}
			if isUnstableGroundBlockerSubProf(subProfByOp[pk.Operator]) {
				continue
			}
			isMelee, isFlag, isFast := false, false, false
			for _, tg := range pk.Tags {
				switch tg {
				case "melee":
					isMelee = true
				case "vanguard_dp":
					isFlag = true
				case "fast_redeploy":
					isFast = true
				}
			}
			if isMelee && !isFlag && !isFast {
				lowCostBlockers++
			}
		}
		pickLowCostBlocker := func(minBlock int) bool {
			return pickBest("low_cost_blocker", "锁费/鉴谍低费地面阻挡位", func(c scoredRosterOp) (float64, bool) {
				if !c.tags["melee"] || c.tags["vanguard_dp"] || c.tags["fast_redeploy"] {
					return 0, false
				}
				if c.block < minBlock || c.cost > capCost {
					return 0, false
				}
				// 跳过切替身/起飞/0阻挡子职业（傀儡师/巡空者/伏击客），确保稳定地面拦截
				if isUnstableGroundBlockerSubProf(c.meta.SubProfessionID) {
					return 0, false
				}
				bonus := 0.0
				if c.tags["tank"] {
					bonus += 35.0
				} else if strings.EqualFold(c.meta.Profession, "WARRIOR") {
					bonus += 20.0
				}
				return c.power + bonus - float64(c.cost)*1.0, true
			})
		}
		for lowCostBlockers < needLowCostBlockers {
			if pickLowCostBlocker(2) {
				lowCostBlockers++
				continue
			}
			if lowCostBlockers >= 1 && pickLowCostBlocker(1) {
				lowCostBlockers++
				continue
			}
			break
		}
	}

	// ---- 步骤 3：特化对策位（反隐 / 密探快活） ----
	hasAntiStealth := false
	for _, pk := range res.Picks {
		for _, tg := range pk.Tags {
			if tg == "anti_stealth" {
				hasAntiStealth = true
			}
		}
	}
	if (prof.StealthCount > 0 || prof.HasSpyDisguise) && !hasAntiStealth {
		pickBest("anti_stealth", "隐匿/密探对策：反隐干员", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["anti_stealth"] {
				return 0, false
			}
			// 高难关卡不启用未精二（如 E0Lv1 伊内丝 / E1 银灰）的低练度反隐干员
			if (prof.SurvivalPressure == "high" || prof.SurvivalPressure == "extreme") && c.entry.Elite < 2 {
				return 0, false
			}
			return c.power + 20.0, true
		})
	}
	if prof.HasSpyDisguise || prof.SurvivalPressure == "extreme" {
		pickBest("fast_redeploy", "鉴谍/空降救火：快速复活", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["fast_redeploy"] || !c.tags["melee"] || c.block <= 0 || isUnstableGroundBlockerSubProf(c.meta.SubProfessionID) || c.tags["dp_drain"] {
				return 0, false
			}
			return c.power + 15.0 - float64(c.cost) - c.redeploy, true
		})
	}

	// ---- 步骤 4：按物法/元素/异常抗性与输出覆盖形态填满核心超大杯输出 ----
	needArts := prof.HighDefCount > 0 || prof.HighResCount <= prof.HighDefCount
	needPhys := prof.HighResCount > 0 || prof.FlyingCount > 0
	dualHighRes := prof.DualHighResCount > 0
	highEpRes := prof.TotalEnemies > 0 && float64(prof.HighEpResCount)/float64(prof.TotalEnemies) >= 0.4
	crowdStage := prof.TotalEnemies >= 40 || prof.GoalCount >= 2
	multiBlockNeed := prof.GoalCount >= 2 || prof.HasSpyDisguise || prof.SurvivalPressure == "extreme"

	// 机制级 BossStrategy.Bias 接入（零关卡/干员硬编码）
	strategyBindings := ResolveBossStrategies(prof.bossEncounter())

	dpsMechanismBonus := func(c scoredRosterOp) float64 {
		b := 0.0
		if prof.BossCount > 0 && prof.BossMaxHP > 0 && c.bossDmg.CycleDmg > 0 {
			// Boss 关定量有效伤害贡献：覆盖真伤/元素/高法穿/高 DPH 爆发，自动降权抛光区干员
			dmgRatio := math.Min(1.0, c.bossDmg.CycleDmg/prof.BossMaxHP)
			b += dmgRatio*80.0 + c.bossDmg.PenRatio*22.0
			if prof.BossHasOnHitCounter {
				// CycleDmg is already capped at 40 hits for on-hit-counter bosses;
				// keep the extra DPH tie-breaker modest so it does not crowd out
				// multi-lane summon blockers on high-pressure dual-goal stages.
				b += 12 * min(1.0, 40*c.bossDmg.EffectiveDPH/prof.BossMaxHP)
			}
			if c.bossDmg.PenRatio <= 0.12 && !c.tags["true_dmg"] && !c.tags["elemental"] && !c.tags["global_carry"] && !c.tags["weakness_dmg"] {
				b -= 35.0
			}
		} else if dualHighRes {
			extremeDual := prof.DualHighResCount >= 10
			if c.tags["true_dmg"] {
				if extremeDual {
					b += 65.0
				} else {
					b += 28.0
				}
			}
			if c.tags["weakness_dmg"] || c.tags["elemental"] {
				if highEpRes && !c.tags["weakness_dmg"] {
					b += 8.0
				} else if extremeDual && c.tags["elemental"] {
					b += 45.0
				} else {
					b += 20.0
				}
			}
		} else {
			if c.tags["true_dmg"] {
				b += 10.0
			}
			if c.tags["weakness_dmg"] || (c.tags["elemental"] && !highEpRes) {
				b += 8.0
			}
		}
		// 区分真群攻（攻击范围内所有敌人）> 多目标 > 阻挡群攻（仅打阻挡敌人）
		if crowdStage {
			if c.tags["range_aoe"] {
				b += 10.0
			} else if c.tags["multi_target"] {
				b += 6.0
			} else if c.tags["block_aoe"] {
				b += 4.0
			}
		}
		// 塑灵术士/召唤阻挡干员在多蓝门/鉴谍/高压图具备额外阻挡价值
		if multiBlockNeed && !q.directDefense && c.tags["summon_blocker"] {
			if prof.GoalCount >= 2 && prof.SurvivalPressure == "extreme" {
				b += 34.0
			} else {
				b += 22.0
			}
		}
		// 全局环境/弹幕高压关：优先具备敌方弹道减速/清除能力的干员
		if prof.HasGlobalHazard && c.tags["projectile_intercept"] {
			b += 55.0
		}
		// 高硬控免疫关卡：仅对非核心输出的纯控场位降权，避免误伤附带异常效果的高倍率核心输出
		if controlsResisted(prof, c.tags) && !c.tags["core_carry"] && !c.tags["true_dmg"] && !c.tags["range_aoe"] {
			b -= 12.0
		}
		if len(strategyBindings) > 0 {
			loadout := Loadout{
				Operator:     c.entry.Name,
				CharID:       c.entry.CharID,
				BossCycleDmg: c.bossDmg.CycleDmg,
				BossPenRatio: c.bossDmg.PenRatio,
				EffectiveDPH: c.bossDmg.EffectiveDPH,
				Burst:        c.tags["burst"] || c.tags["core_carry"],
				DeployCost:   c.cost,
				Respawn:      c.redeploy,
				Tags:         c.tags,
			}
			for _, sb := range strategyBindings {
				if sb.Family == FamilyBarrageEscort {
					// Already scored by prof.HasGlobalHazard projectile_intercept bonus above.
					continue
				}
				if delta := sb.Strategy.Bias(loadout, sb.Targets); delta.Bonus != 0 {
					// Keep strategy bias bounded so it complements quantitative bossDmg without displacing core carries.
					// Use positive affinity only as a tie-breaker. General lane
					// coverage must not be penalized for weak boss penetration.
					b += min(0.5, max(0.0, delta.Bonus)/60)
				}
			}
		}
		return b
	}

	if needArts {
		pickBest("core_arts_dps", "破甲/法伤核心输出", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["arts_dps"] && !c.tags["true_dmg"] {
				return 0, false
			}
			bonus := dpsMechanismBonus(c)
			if c.tags["core_carry"] {
				bonus += 30.0
			}
			return c.power + bonus, true
		})
	}
	if needPhys {
		pickBest("core_phys_dps", "高法抗/防空物理核心输出", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["phys_dps"] && !c.tags["true_dmg"] {
				return 0, false
			}
			bonus := dpsMechanismBonus(c)
			if c.tags["core_carry"] {
				bonus += 30.0
			}
			if prof.FlyingCount > 0 && c.tags["anti_air"] {
				if prof.FlyingCount >= 10 {
					bonus += 40.0
				} else {
					bonus += 25.0
				}
			}
			return c.power + bonus, true
		})
	}

	for len(res.Picks) < maxSquad {
		if !pickBest("flex_carry", "超大杯综合输出/补位", func(c scoredRosterOp) (float64, bool) {
			if !c.tags["dps"] && !c.tags["support"] {
				return 0, false
			}
			bonus := dpsMechanismBonus(c) + airWaveBonus(prof, c.tags)
			if c.tags["core_carry"] {
				bonus += 35.0
			}
			if prof.FlyingCount > 0 && c.tags["anti_air"] {
				bonus += 15.0
			}
			if prof.HighDefCount > prof.HighResCount && c.tags["arts_dps"] {
				bonus += 12.0
			} else if prof.HighResCount > prof.HighDefCount && c.tags["phys_dps"] {
				bonus += 12.0
			}
			return c.power + bonus, true
		}) {
			break
		}
	}

	// Boss 关配队总有效伤害兜底校验：若已选主力输出对 Boss 的单轮有效总伤偏低，
	// 用板凳中最高有效 Boss 输出的干员替换最低有效输出的 flex_carry 补位。
	if prof.BossCount > 0 && prof.BossMaxHP > 0 && len(res.Picks) > 0 {
		var top4Dmg []float64
		worstFlexIdx := -1
		worstFlexDmg := math.MaxFloat64
		for i, pk := range res.Picks {
			if pk.BossCycleDmg > 0 {
				top4Dmg = append(top4Dmg, pk.BossCycleDmg)
			}
			if pk.Role == "flex_carry" && pk.BossCycleDmg < worstFlexDmg {
				worstFlexDmg = pk.BossCycleDmg
				worstFlexIdx = i
			}
		}
		sort.Slice(top4Dmg, func(i, j int) bool { return top4Dmg[i] > top4Dmg[j] })
		sumTop4 := 0.0
		for i := 0; i < len(top4Dmg) && i < 4; i++ {
			sumTop4 += top4Dmg[i]
		}
		if worstFlexIdx >= 0 && sumTop4 < prof.BossMaxHP*0.75 {
			bestBenchIdx := -1
			bestBenchDmg := worstFlexDmg * 1.25
			for i, c := range cands {
				if picked[c.entry.Name] || !c.tags["dps"] || !isSimReady(c) {
					continue
				}
				if c.bossDmg.CycleDmg > bestBenchDmg {
					bestBenchDmg = c.bossDmg.CycleDmg
					bestBenchIdx = i
				}
			}
			if bestBenchIdx >= 0 {
				c := cands[bestBenchIdx]
				oldName := res.Picks[worstFlexIdx].Operator
				delete(picked, oldName)
				picked[c.entry.Name] = true
				tags := make([]string, 0, len(c.tags))
				for k := range c.tags {
					tags = append(tags, k)
				}
				sort.Strings(tags)
				res.Operators[worstFlexIdx] = c.entry.Name
				res.Picks[worstFlexIdx] = SquadPick{
					Operator:       c.entry.Name,
					CharID:         c.entry.CharID,
					Role:           "flex_carry",
					Cost:           c.cost,
					Power:          math.Round(c.power*10) / 10,
					BossCycleDmg:   math.Round(c.bossDmg.CycleDmg),
					BossPenRatio:   math.Round(c.bossDmg.PenRatio*100) / 100,
					SelfSurviveSec: math.Round(c.durability.SurviveSec*10) / 10,
					SelfHardness:   math.Round(c.durability.HardnessScore*10) / 10,
					Tags:           tags,
					Reason:         "Boss 关有效伤害补强",
				}
			}
		}
	}

	// If the caller explicitly requested a support operator, append it as the
	// 13th slot (12 own + 1 support) without evicting own core picks.
	if supReserved != "" {
		delete(picked, supReserved)
		supIdx := -1
		for i, c := range cands {
			if c.entry.Name == supReserved && isSimReady(c) {
				supIdx = i
				break
			}
		}
		if supIdx >= 0 {
			c := cands[supIdx]
			picked[c.entry.Name] = true
			tags := make([]string, 0, len(c.tags))
			for k := range c.tags {
				tags = append(tags, k)
			}
			sort.Strings(tags)
			res.Operators = append(res.Operators, c.entry.Name)
			res.Picks = append(res.Picks, SquadPick{
				Operator:       c.entry.Name,
				CharID:         c.entry.CharID,
				Role:           "support_carry",
				Cost:           c.cost,
				Power:          math.Round(c.power*10) / 10,
				BossCycleDmg:   math.Round(c.bossDmg.CycleDmg),
				BossPenRatio:   math.Round(c.bossDmg.PenRatio*100) / 100,
				SelfSurviveSec: math.Round(c.durability.SurviveSec*10) / 10,
				SelfHardness:   math.Round(c.durability.HardnessScore*10) / 10,
				Tags:           tags,
				Reason:         "指定满练助战核心",
			})
		}
	}

	return res, nil
}

// ensureSupportInRoster synthesizes a realistic full-promotion support entry
// (max elite, max level, potential 1, trust 100, skill Lv7, M3 on the primary
// or requested skill only, and highest supported normal combat module) without
// mutating the caller's roster. Arknights no longer caps support promotion to
// the player's own squad elite level.
func ensureSupportInRoster(roster *core.RosterRead, st *Stage, inputs *buildInputs, supportName string, preferred ...int) *core.RosterRead {
	supName := strings.TrimSpace(supportName)
	if supName == "" {
		return roster
	}
	entry, ok := synthesizeSupportRosterEntry(supName, st, inputs, preferred...)
	if !ok {
		return roster
	}
	out := &core.RosterRead{}
	if roster != nil {
		out.Entries = append([]core.RosterEntry(nil), roster.Entries...)
		out.Names = append([]string(nil), roster.Names...)
	}
	for i, e := range out.Entries {
		if e.Name == supName {
			if supportEntryStronger(e, entry) {
				out.Entries[i] = entry
			}
			return out
		}
	}
	out.Entries = append(out.Entries, entry)
	out.Names = append(out.Names, supName)
	sort.Strings(out.Names)
	return out
}

// supportEntryStronger returns true when the synthesized support
// entry is strictly stronger than the local roster entry on any training axis
// (elite, level, trust, skill level, mastery, or equipped module level).
func supportEntryStronger(cur, sup core.RosterEntry) bool {
	if cur.Elite != sup.Elite {
		return cur.Elite < sup.Elite
	}
	if cur.Level != sup.Level {
		return cur.Level < sup.Level
	}
	curTrust := 100.0
	if cur.Trust != nil {
		curTrust = *cur.Trust
	}
	supTrust := 100.0
	if sup.Trust != nil {
		supTrust = *sup.Trust
	}
	if curTrust < supTrust {
		return true
	}
	curSk := 7
	if cur.SkillLevel != nil {
		curSk = *cur.SkillLevel
	}
	supSk := 7
	if sup.SkillLevel != nil {
		supSk = *sup.SkillLevel
	}
	if curSk < supSk {
		return true
	}
	for k, sm := range sup.Mastery {
		if cur.Mastery[k] < sm {
			return true
		}
	}
	if sup.Module != nil && *sup.Module != "" {
		if cur.Module == nil || *cur.Module == "" || cur.ModuleLevel < sup.ModuleLevel {
			return true
		}
	}
	return false
}

func synthesizeSupportRosterEntry(supName string, st *Stage, inputs *buildInputs, preferred ...int) (core.RosterEntry, bool) {
	charTable, err := loadCharTable()
	if err != nil {
		return core.RosterEntry{}, false
	}
	var matchedID string
	var matchedRaw json.RawMessage
	for cid, raw := range charTable {
		if !strings.HasPrefix(cid, "char_") {
			continue
		}
		var hdr struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &hdr) == nil && hdr.Name == supName {
			matchedID = cid
			matchedRaw = raw
			break
		}
	}
	if matchedID == "" {
		return core.RosterEntry{}, false
	}
	var info struct {
		Phases []struct {
			MaxLevel int `json:"maxLevel"`
		} `json:"phases"`
		Skills []struct {
			UnlockCond struct {
				Phase string `json:"phase"`
			} `json:"unlockCond"`
			SkillID string `json:"skillId"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(matchedRaw, &info); err != nil || len(info.Phases) == 0 {
		return core.RosterEntry{}, false
	}
	maxElite := len(info.Phases) - 1
	maxLevel := info.Phases[maxElite].MaxLevel
	if maxLevel <= 0 {
		maxLevel = 1
	}
	trust := 100.0
	skillLv := 7
	mastery := map[string]int{}
	defaultSkill := ""
	for i, sk := range info.Skills {
		if sk.SkillID == "" || phaseOf(sk.UnlockCond.Phase) > maxElite {
			continue
		}
		defaultSkill = sk.SkillID
		if maxElite >= 2 && len(preferred) > 0 && preferred[0] == i+1 {
			break
		}
	}
	if maxElite >= 2 && defaultSkill != "" {
		mastery[defaultSkill] = 3
	}
	entry := core.RosterEntry{
		Name:           supName,
		CharID:         matchedID,
		Elite:          maxElite,
		Level:          maxLevel,
		Potential:      1,
		Trust:          &trust,
		SkillLevel:     &skillLv,
		DefaultSkillID: defaultSkill,
		Mastery:        mastery,
	}
	// Pick the first supported non-initial normal combat module at level 3 if available.
	if maxElite >= 2 {
		if eqTbl, err := loadExcelTableCached("uniequip_table"); err == nil {
			var charEquip map[string][]string
			var equipDict map[string]struct {
				Type           string `json:"type"`
				IsSpecialEquip bool   `json:"isSpecialEquip"`
			}
			_ = json.Unmarshal(eqTbl["charEquip"], &charEquip)
			_ = json.Unmarshal(eqTbl["equipDict"], &equipDict)
			for _, mid := range charEquip[matchedID] {
				meta, ok := equipDict[mid]
				if !ok || meta.Type != "ADVANCED" || meta.IsSpecialEquip {
					continue
				}
				m := mid
				cand := entry
				cand.Module = &m
				cand.ModuleLevel = 3
				if len(supportedRosterSlots(st, inputs, cand, len(info.Skills))) > 0 {
					entry = cand
					break
				}
			}
		}
	}
	return entry, true
}

// RoutePlans and its ground legs already use simulator coordinates.
func matcherDangerCells(st *Stage) map[[2]int]bool {
	plans, ordered, _ := st.RoutePlans()
	cells := map[[2]int]bool{}
	add := func(p RoutePlan) {
		if len(p.Points) > 0 {
			cells[cellOf(p.Points[0])] = true
		}
		if !p.HasLegs() {
			for _, pt := range p.Points {
				cells[cellOf(pt)] = true
			}
		}
		for _, leg := range p.Legs {
			if leg.Kind == "walk" {
				for _, pt := range leg.Points {
					cells[pt] = true
				}
			}
		}
	}
	if len(st.Spawns) == 0 {
		for _, p := range ordered {
			add(p)
		}
	} else {
		for _, item := range st.ActiveTimeline() {
			if !friendlyNeutralSpawn(item.Spawn.EnemyID) {
				add(plans[item.Spawn.RouteIndex])
			}
		}
	}
	return cells
}

// injectSafeCornerCandidatesForGlobalCarries 为拥有全图技能的干员（如澄闪 S3）
// 注入远离所有敌方路径的「安全角落高台位」，绕开传统普攻范围 Dwell==0 的几何剪枝盲区，
// 让求解器在 depth=1 即可直接尝试安全角落单通。
func injectSafeCornerCandidatesForGlobalCarries(
	st *Stage,
	baseCands []CandidateRow,
	roster *core.RosterRead,
	operators []string,
	queries ...SolveQuery,
) []CandidateRow {
	if st == nil || roster == nil || len(operators) == 0 {
		return baseCands
	}
	chars, err := loadCharTable()
	if err != nil {
		return baseCands
	}
	skillTable, _ := LoadSkillTable()

	rosterByName := make(map[string]core.RosterEntry, len(roster.Entries))
	for _, e := range roster.Entries {
		rosterByName[e.Name] = e
	}

	routePts := matcherDangerCells(st)
	if len(routePts) == 0 {
		return baseCands
	}

	// 找出所有可部署高台格并按到敌方路径的最小距离降序排序（越远越安全）
	type safeCell struct {
		pos     [2]int
		minDist float64
	}
	var highCells []safeCell
	for y := 0; y < len(st.Map.Tiles); y++ {
		for x := 0; x < len(st.Map.Tiles[y]); x++ {
			tile := st.Map.Tiles[y][x]
			if !tile.DeployableRanged() {
				continue
			}

			minD := math.Inf(1)
			for rp := range routePts {
				d := math.Hypot(float64(x-rp[0]), float64(y-rp[1]))
				if d < minD {
					minD = d
				}
			}
			highCells = append(highCells, safeCell{pos: [2]int{x, y}, minDist: minD})
		}
	}
	if len(highCells) == 0 {
		return baseCands
	}
	sort.Slice(highCells, func(i, j int) bool {
		if highCells[i].minDist != highCells[j].minDist {
			return highCells[i].minDist > highCells[j].minDist
		}
		if highCells[i].pos[0] != highCells[j].pos[0] {
			return highCells[i].pos[0] < highCells[j].pos[0]
		}
		return highCells[i].pos[1] < highCells[j].pos[1]
	})

	existing := make(map[string]bool, len(baseCands))
	maxDwell := 10.0
	for _, c := range baseCands {
		if c.Dwell > maxDwell {
			maxDwell = c.Dwell
		}
		key := fmt.Sprintf("%s@%d,%d@%s@S%d", c.Operator, c.Position[0], c.Position[1], c.Direction, c.Skill)
		existing[key] = true
	}

	out := append([]CandidateRow(nil), baseCands...)
	for _, opName := range operators {
		entry, ok := rosterByName[opName]
		if !ok || entry.Elite < 2 {
			continue
		}
		raw, ok := chars[entry.CharID]
		if !ok {
			continue
		}
		var meta matcherCharMeta
		if json.Unmarshal(raw, &meta) != nil {
			continue
		}
		gSlot := globalCarrySkillSlot(entry.CharID, meta, skillTable)
		var q SolveQuery
		if len(queries) > 0 {
			q = queries[0]
		}
		if !q.slotAllowed(entry, gSlot) {
			continue
		}
		level, mastery, err := resolveSlotTraining(entry, gSlot, q.Skills)
		if err != nil {
			continue
		}
		if gSlot <= 0 || !strings.EqualFold(meta.Position, "RANGED") {
			continue
		}
		// 注入最安全的 2 个角落高台格（朝向指向地图中心，技能绑定全图技能槽）
		injected := 0
		for _, sc := range highCells {
			if injected >= 2 {
				break
			}
			dir := "Left"
			if sc.pos[0] < st.Map.Width/2 {
				dir = "Right"
			}
			key := fmt.Sprintf("%s@%d,%d@%s@S%d", opName, sc.pos[0], sc.pos[1], dir, gSlot)
			if existing[key] {
				continue
			}
			existing[key] = true
			out = append(out, CandidateRow{
				Operator:    opName,
				CharID:      entry.CharID,
				Position:    sc.pos,
				Direction:   dir,
				Skill:       gSlot,
				GlobalSkill: gSlot,
				SkillLevel:  level, Mastery: mastery,
				Dwell: maxDwell + 1.0, // 确保进入 depth=1 优先评估
			})
			injected++
		}
	}
	return out
}

// injectEarlyThreatInterceptCandidates 在 depth=1 开始前，直接从关卡出怪/路线中识别
// 最早抵达蓝门的极早威胁路线（<= 32s），从全图合法落位池（leakIdx）为非投锋低费地面阻挡干员
// 注入直接踩在极早威胁路线上的拦截格，避免 PerOp 剪枝漏掉边路抢拦格。
func injectEarlyThreatInterceptCandidates(
	st *Stage,
	inputs *buildInputs,
	baseCands []CandidateRow,
	roles map[string]opRoleInfo,
	leakIdx *leakRouteIndex,
) []CandidateRow {
	if st == nil || leakIdx == nil || len(leakIdx.entries) == 0 || len(st.Routes) == 0 {
		return baseCands
	}
	var lib *EnemyLibrary
	if inputs != nil {
		lib, _ = inputs.enemies()
	}
	if lib == nil {
		lib, _ = LoadEnemyLibrary()
	}

	if lib == nil {
		return baseCands
	}
	arrivals, _, err := EnemyArrivals(st, lib, 1, nil)
	if err != nil {
		return baseCands
	}
	earlyCells := map[[2]int]bool{}
	for _, a := range arrivals {
		if a.ArrivesAt > 32 || a.Vanished {
			continue
		}
		es, err := StatsForSpawn(lib, st, a.EnemyID, a.Level)
		if err != nil || es.IsFlying {
			continue
		}
		for _, v := range a.Visits {
			earlyCells[v.Cell] = true
		}
	}
	if len(earlyCells) == 0 {
		return baseCands
	}

	existing := make(map[string]bool, len(baseCands))
	maxDwell := 10.0
	for _, c := range baseCands {
		if c.Dwell > maxDwell {
			maxDwell = c.Dwell
		}
		key := fmt.Sprintf("%s@%d,%d@%s@S%d", c.Operator, c.Position[0], c.Position[1], c.Direction, c.Skill)
		existing[key] = true
	}

	out := append([]CandidateRow(nil), baseCands...)
	perOpAdded := map[string]int{}
	for _, e := range leakIdx.entries {
		op := e.cand.Operator
		r := roles[op]
		// 仅针对非投锋、低费地面阻挡干员（<=24 费，能赶在 20s 左右落地堵门）
		if !e.isMelee || r.IsFlagBearer || r.Profession == "MEDIC" {
			continue
		}
		if e.deployCost > 24 || perOpAdded[op] >= 1 {
			continue
		}
		if !earlyCells[e.cand.Position] {
			continue
		}
		key := fmt.Sprintf("%s@%d,%d@%s@S%d", op, e.cand.Position[0], e.cand.Position[1], e.cand.Direction, e.cand.Skill)
		if existing[key] {
			continue
		}
		existing[key] = true
		perOpAdded[op]++
		cand := e.cand
		if cand.Dwell < maxDwell*0.85 {
			cand.Dwell = maxDwell * 0.85
		}
		out = append(out, cand)
	}
	return out
}

// MatchSquadByLevel 供 IPC/CLI 独立调用的关卡感知配队入口。
func MatchSquadByLevel(level, path string, q SquadMatchQuery) (SquadMatchResult, error) {
	var st *Stage
	var err error
	if path != "" {
		st, err = loadStageFromFile(path, q.Difficulty)
	} else {
		if level == "" {
			return SquadMatchResult{}, fmt.Errorf("match_squad 少了 level 或 path")
		}
		st, err = LoadStage(level)
	}
	if err != nil {
		return SquadMatchResult{}, err
	}
	if q.Roster == "" {
		return SquadMatchResult{}, fmt.Errorf("match_squad 少了 roster（名册文件路径）")
	}
	rr, err := core.ReadRoster(q.Roster)
	if err != nil {
		return SquadMatchResult{}, fmt.Errorf("读名册 %s 失败：%w", q.Roster, err)
	}
	inputs := newBuildInputs(level, path, q.Difficulty)
	roster := &rr
	if strings.TrimSpace(q.Support) != "" {
		roster = ensureSupportInRoster(roster, st, inputs, q.Support, q.skills[strings.TrimSpace(q.Support)][0])
	}
	inputs.roster = roster
	return MatchSquadForStage(st, inputs, roster, q)
}

func rarityPower(stars, elite int) float64 {
	score := float64(stars) * 25
	if stars == 6 && elite >= 2 {
		score += 30
	}
	return score
}

// For the group slot compare sustained throughput against three wounded
// allies. Remove the generic rarity prior since the panel already reflects
// rarity. Preserve the investment terms and the later complementary slot.
func sustainedMedicScore(c scoredRosterOp) float64 {
	score := c.power - rarityPower(c.stars, c.entry.Elite)
	if c.panel == nil {
		return score
	}
	base := matcherPanel(c.panel)
	targets := max(1, c.panel.HealTargets)
	hps := base.ATK * float64(targets) * base.ASPD / (100 * base.BAT)
	bb, _ := collectTalentBlackboard(c.entry, c.meta)
	regenRatio := bb["atk_to_hp_recovery_ratio"]
	if c.entry.Module != nil && *c.entry.Module != "" && c.entry.ModuleLevel > 0 {
		if parts, err := moduleParts(*c.entry.Module, c.entry.ModuleLevel); err == nil {
			pot := c.entry.Potential
			if pot <= 0 {
				pot = 1
			}
			if v, ok := moduleTalentBBFloat(parts, c.entry.Elite, c.entry.Level, pot, "atk_to_hp_recovery_ratio"); ok {
				regenRatio = v
			}
		}
	}
	hps += 3 * base.ATK * regenRatio
	return score + hps/10
}

// Group and elemental slots are selected first. Prefer a single-target
// healer for the remaining extreme-pressure slot, with a soft fallback
// when the roster has a substantially stronger group healer.
func medicComplementBonus(tags map[string]bool, pressure string) float64 {
	if pressure == "extreme" && tags["single_medic"] {
		return 30
	}
	if tags["aoe_medic"] || tags["wandering_medic"] || tags["chain_medic"] {
		return 15
	}
	return 0
}
