package main

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"rios-sim/core"
	"rios-sim/mechanisms"
)

const (
	headb2CharID         = "char_1051_headb2"
	headb2SourceKey      = "headb2_1051_source"
	headb2Badge          = "uniequip_001_headb2"
	headb2Module         = "uniequip_002_headb2"
	headb2S3Hits         = 5
	headb2S3Interval     = 1.8
	headb2S3SplashRadius = 1.5
)

type headb2Handler struct{}

func init() {
	core.RegisterImplementedOperator(headb2CharID, "怒潮凛冬")
	registerOperatorHandler(headb2Handler{})
}

func (headb2Handler) CharID() string { return headb2CharID }

var headb2Claim = PluginClaimSpec{
	AllowedModules: map[string]bool{headb2Badge: true, headb2Module: true},
	TraitKeys: map[string]bool{
		"attack@ability_range_radius": true,
		"attack@atk_scale_2":          true,
		"atk_scale_e":                 true,
		"cnt":                         true,
	},
	TalentKeys: map[string]bool{
		"atk":                     true,
		"attack@sluggish":         true,
		"attack@splash_atk_scale": true,
		"damage_scale":            true,
		"def":                     true,
		"scale_bonus":             true,
	},
	SkillKeys: map[int]map[string]bool{
		1: {
			"atk":          true,
			"attack_speed": true,
		},
		2: {
			"atk":                    true,
			"def":                    true,
			"headb2_s_2[second].atk": true,
			"headb2_s_2[second].def": true,
			"sp_per_highland":        true,
		},
		3: {
			"atk_base":               true,
			"atk_scale":              true,
			"atk_step":               true,
			"splash_atk_scale_bonus": true,
			"unmovable":              true,
		},
	},
}

var headb2ModTraitKeys = map[string]bool{
	"attack@ability_range_radius": true,
	"attack@atk_scale_2":          true,
	"atk_scale_e":                 true,
	"cnt":                         true,
}

var headb2ModTalentKeys = map[string]bool{
	"damage_scale":            true,
	"attack@splash_atk_scale": true,
	"attack@sluggish":         true,
}

type headb2Runtime struct {
	slot      int
	direction string

	// Trait (base + HAM-X module)
	splashRadius  float64
	splashScale   float64
	modTraitScale float64 // 1.15 when HAM-X module equipped
	modTraitCnt   int     // 3 when HAM-X module equipped

	// Talent 1: 汹涌怒火 (E1+, upgraded by HAM-X Lv2/Lv3)
	splashDmgScale   float64 // 1.0 (E0), 1.24 (E1/E2), 1.32 (Mod2), 1.40 (Mod3)
	highlandScale    float64 // 0 (E0), 0.24 / 0.27 (Pot5)
	highlandSluggish float64 // 0 (E0/E1), 0.5 (E2)

	// Talent 2: 万众巨潮 (E2, wired through TeamAuras)
	t2Atk        float64
	t2Def        float64
	t2ScaleBonus float64

	// Skill 1: 誓不低头
	s1Atk  float64
	s1Aspd float64

	// Skill 2: 绝不罢休
	s2Duration      float64
	s2Atk1          float64
	s2Def1          float64
	s2Atk2          float64
	s2Def2          float64
	s2SPPerHighland float64

	// Skill 3: 无可抵挡
	s3AtkBase       float64
	s3AtkScale      float64
	s3AtkStep       float64
	s3HighlandBonus float64
	s3Unmovable     float64

	// Mutable combat state
	s2Activations int
	s2Second      bool

	s3Active  bool
	s3Step    int
	s3Pending []float64
}

func headb2Decode(s *PluginSourceSpec) (*headb2Runtime, error) {
	bad := fmt.Errorf("invalid Headb2 trait, talents, skill or module")
	if s == nil || !s.ConsumerImplemented || s.CharID != headb2CharID ||
		s.Elite < 0 || s.Elite > 2 || s.Level < 1 ||
		s.Potential < 1 || s.Potential > 6 ||
		s.Slot < 1 || s.Slot > s.Elite+1 ||
		s.SkillLevel < 1 || s.SkillLevel > 10 ||
		s.OperatorSkill == nil ||
		s.SkillID != fmt.Sprintf("skchr_headb2_%d", s.Slot) ||
		s.OperatorSkill.Level != s.SkillLevel ||
		s.OperatorSkill.ID != s.SkillID {
		return nil, bad
	}

	b, _, _ := extractRawBlackboardMap(s.TraitCandidate)
	r := &headb2Runtime{
		slot:           s.Slot,
		direction:      s.Direction,
		splashRadius:   b["attack@ability_range_radius"],
		splashScale:    b["attack@atk_scale_2"],
		splashDmgScale: 1.0,
	}
	if r.splashRadius <= 0 || r.splashScale <= 0 {
		return nil, bad
	}

	hasT1, hasT2 := false, false
	for _, tal := range s.Talents {
		m, _, _ := extractRawBlackboardMap(tal.Raw)
		switch tal.Group {
		case 0:
			hasT1 = true
			r.splashDmgScale = m["damage_scale"]
			r.highlandScale = m["attack@splash_atk_scale"]
			r.highlandSluggish = m["attack@sluggish"]
		case 1:
			hasT2 = true
			r.t2Atk = m["atk"]
			r.t2Def = m["def"]
			r.t2ScaleBonus = m["scale_bonus"]
		default:
			return nil, bad
		}
	}
	if s.Elite == 0 && (hasT1 || hasT2) {
		return nil, bad
	}
	if s.Elite >= 1 && (!hasT1 || r.splashDmgScale <= 1.0 || r.highlandScale <= 0) {
		return nil, bad
	}
	if s.Elite == 1 && (hasT2 || r.highlandSluggish != 0) {
		return nil, bad
	}
	if s.Elite == 2 && (!hasT2 || r.highlandSluggish <= 0 || r.t2Atk <= 0 || r.t2Def <= 0 || r.t2ScaleBonus <= 1.0) {
		return nil, bad
	}

	switch s.ModuleID {
	case "", headb2Badge:
		if s.ModuleLevel != 0 || len(s.ModuleTalentOverrides) > 0 || len(s.ModuleTraitOverride) > 0 || s.Module != nil {
			return nil, bad
		}
	case headb2Module:
		if s.Elite != 2 || s.Level < 60 || s.ModuleLevel < 1 || s.ModuleLevel > 3 ||
			s.Module == nil || s.Module.ID != headb2Module || s.Module.Level != s.ModuleLevel {
			return nil, bad
		}
		tm, _, _ := extractRawBlackboardMap(s.ModuleTraitOverride)
		if len(tm) == 0 {
			return nil, bad
		}
		for k := range tm {
			if !headb2ModTraitKeys[k] {
				return nil, bad
			}
		}
		if tm["attack@ability_range_radius"] <= 0 || tm["attack@atk_scale_2"] <= 0 ||
			tm["atk_scale_e"] <= 1.0 || int(tm["cnt"]) < 1 {
			return nil, bad
		}
		r.splashRadius = tm["attack@ability_range_radius"]
		r.splashScale = tm["attack@atk_scale_2"]
		r.modTraitScale = tm["atk_scale_e"]
		r.modTraitCnt = int(tm["cnt"])

		wantTalOverrides := 0
		if s.ModuleLevel >= 2 {
			wantTalOverrides = 1
		}
		if len(s.ModuleTalentOverrides) != wantTalOverrides {
			return nil, bad
		}
		for _, mt := range s.ModuleTalentOverrides {
			m, _, _ := extractRawBlackboardMap(mt)
			if len(m) == 0 {
				return nil, bad
			}
			for k := range m {
				if !headb2ModTalentKeys[k] {
					return nil, bad
				}
			}
			if m["damage_scale"] <= 1.0 || m["attack@splash_atk_scale"] <= 0 || m["attack@sluggish"] <= 0 {
				return nil, bad
			}
			r.splashDmgScale = m["damage_scale"]
			r.highlandScale = m["attack@splash_atk_scale"]
			r.highlandSluggish = m["attack@sluggish"]
		}
	default:
		return nil, bad
	}

	b, _, _ = extractRawBlackboardMap(s.OperatorSkill.Raw)
	switch r.slot {
	case 1:
		r.s1Atk = b["atk"]
		r.s1Aspd = b["attack_speed"]
		if r.s1Atk <= 0 || r.s1Aspd <= 0 {
			return nil, bad
		}
	case 2:
		var skMeta struct {
			Duration float64 `json:"duration"`
		}
		_ = json.Unmarshal(s.OperatorSkill.Raw, &skMeta)
		r.s2Duration = skMeta.Duration
		r.s2Atk1 = b["atk"]
		r.s2Def1 = b["def"]
		r.s2Atk2 = b["headb2_s_2[second].atk"]
		r.s2Def2 = b["headb2_s_2[second].def"]
		r.s2SPPerHighland = b["sp_per_highland"]
		if r.s2Duration <= 0 || r.s2Atk1 <= 0 || r.s2Def1 <= 0 ||
			r.s2Atk2 <= r.s2Atk1 || r.s2Def2 <= r.s2Def1 || r.s2SPPerHighland <= 0 {
			return nil, bad
		}
	case 3:
		r.s3AtkBase = b["atk_base"]
		r.s3AtkScale = b["atk_scale"]
		r.s3AtkStep = b["atk_step"]
		r.s3HighlandBonus = b["splash_atk_scale_bonus"]
		r.s3Unmovable = b["unmovable"]
		if r.s3AtkBase <= 0 || r.s3AtkScale <= 0 || r.s3AtkStep <= 0 ||
			r.s3HighlandBonus <= 0 || r.s3Unmovable <= 0 {
			return nil, bad
		}
	}
	return r, nil
}

func (headb2Handler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, level int) error {
	s, err := buildPluginSourceSpec(st, row, level)
	if err != nil {
		return err
	}
	r, err := headb2Decode(s)
	if err != nil {
		return err
	}
	// Keep OperatorOut splash fields synchronized with decoded module/talent values
	// so buildspec.go's highland_cells gate is always open at E1/E2.
	rad, sc, ds := r.splashRadius, r.splashScale, r.splashDmgScale
	out.SplashRadius = &rad
	out.SplashScale = &sc
	out.SplashDamageScale = &ds
	if r.highlandScale > 0 {
		hi := r.highlandScale
		out.HighlandSplashScale = &hi
		if r.highlandSluggish > 0 {
			sl := r.highlandSluggish
			out.HighlandSplashSluggish = &sl
		}
	}
	return setOperatorOutCustomSource(out, headb2SourceKey, s)
}

func (headb2Handler) AdjustBoundSkill(out *OperatorOut, _ *OperatorStats, _ DeployRow, _ *SkillMeta, sk *SkillSpec, act *Profile) error {
	s, _, err := getOperatorOutCustomSource[PluginSourceSpec](out, headb2SourceKey)
	if err != nil {
		return err
	}
	r, err := headb2Decode(s)
	if err != nil {
		return err
	}
	switch r.slot {
	case 2:
		if sk != nil {
			// First activation is timed (16s); 2nd+ activation becomes infinite in OnSkillActivate.
			sk.Infinite = false
			sk.Duration = r.s2Duration
		}
		if act != nil {
			if len(s.SkillRangeAbsCells) > 0 {
				act.TargetRange = &TargetRangeSpec{Cells: s.SkillRangeAbsCells}
			}
			act.ATK = out.ATK * (1.0 + r.s2Atk1)
			act.DEF = out.DEF * (1.0 + r.s2Def1)
		}
	case 3:
		if sk != nil {
			// Keep skillActive true across the 5-hit 1.8s channel so T2 aura stays active
			// and SP does not recharge until the 5th slam finishes and Tick deactivates it.
			sk.Infinite = true
			sk.Duration = 0
		}
		if act != nil {
			act.ATK = out.ATK * (1.0 + r.s3AtkBase)
		}
	}
	return nil
}

func headb2Gaps(s *PluginSourceSpec, name string, i int) []mechanisms.Gap {
	g := pluginAuditGaps(s, name, i, true, headb2Claim)
	if _, err := headb2Decode(s); err != nil {
		g = append(g, mechanisms.Gap{
			ID:       "headb2.invalid_source",
			CharID:   headb2CharID,
			Operator: name,
			Instance: i,
			Source:   "operator_spec",
			Status:   "unimplemented",
			Reason:   err.Error(),
		})
	}
	return g
}

func (headb2Handler) BuildGaps(out *OperatorOut, row DeployRow, _ bool) ([]mechanisms.Gap, bool) {
	s, _, _ := getOperatorOutCustomSource[PluginSourceSpec](out, headb2SourceKey)
	return headb2Gaps(s, out.Name, row.PlanIdx), true
}

func (headb2Handler) RemainingGaps(o OperatorSpec, i int) []mechanisms.Gap {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o, headb2SourceKey)
	return headb2Gaps(s, o.Name, i)
}

func (h headb2Handler) RemainingGapsForSpec(_ *Spec, o OperatorSpec, i int) []mechanisms.Gap {
	return h.RemainingGaps(o, i)
}

func (headb2Handler) OnDeploy(o *operator, _ *Spec, _ float64, _ *Verdict) error {
	s, _, _ := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, headb2SourceKey)
	r, err := headb2Decode(s)
	if err == nil {
		setOperatorState(o, r)
	}
	return err
}

func (headb2Handler) OnExit(o *operator, _ float64, _ *Verdict) {
	setOperatorState(o, nil)
}

func (headb2Handler) OnSkillActivate(o *operator, t float64, _ bool, _ *Verdict) {
	r, ok := getOperatorState[headb2Runtime](o)
	if !ok {
		return
	}
	switch r.slot {
	case 2:
		r.s2Activations++
		if r.s2Activations >= 2 {
			r.s2Second = true
			o.skillTimer = math.Inf(1)
		} else {
			r.s2Second = false
		}
	case 3:
		r.s3Active = true
		r.s3Step = 0
		r.s3Pending = make([]float64, headb2S3Hits)
		for i := 0; i < headb2S3Hits; i++ {
			r.s3Pending[i] = t + float64(i)*headb2S3Interval
		}
	}
}

func (headb2Handler) OnSkillDeactivate(o *operator) {
	r, ok := getOperatorState[headb2Runtime](o)
	if !ok {
		return
	}
	r.s2Second = false
	r.s3Active = false
	r.s3Step = 0
	r.s3Pending = nil
}

func (headb2Handler) ModifyATK(o *operator, cur float64) float64 {
	r, ok := getOperatorState[headb2Runtime](o)
	if !ok || !o.skillActive {
		return cur
	}
	if r.slot == 2 && r.s2Second {
		return cur + o.spec.ATK*(r.s2Atk2-r.s2Atk1)
	}
	return cur
}

func (headb2Handler) ModifyDEF(o *operator, cur float64) float64 {
	r, ok := getOperatorState[headb2Runtime](o)
	if !ok || !o.skillActive {
		return cur
	}
	if r.slot == 2 && r.s2Second {
		return cur + o.spec.DEF*(r.s2Def2-r.s2Def1)
	}
	return cur
}

func (headb2Handler) PerformAttack(o *operator, _ []*operator, es []*enemy, power, t float64, v *Verdict) bool {
	r, ok := getOperatorState[headb2Runtime](o)
	if !ok {
		return false
	}
	// Suppress normal auto-attacks while S3's 5-hit hammer channel is in progress.
	if r.s3Active {
		return true
	}
	targets := pickTargets(o, es, o.maxTarget(), t)
	if len(targets) == 0 {
		return false
	}
	var spec *Spec
	if o.sim != nil {
		spec = o.sim.spec
	}
	for _, target := range targets {
		cells := splashTiles(target.position, r.splashRadius)
		atkPower := r.applyModTraitPower(power, es, cells)

		// 1. Primary target hit
		headb2DealPhysical(o, target, atkPower, 1.0, t, v)

		// 2. Hammer trait splash (other enemies in splashTiles, boosted by T1 damage_scale)
		if len(cells) > 0 {
			splashScale := r.splashScale * r.splashDmgScale
			for _, e := range es {
				if e == target || !e.alive() || e.leaked || e.offMap {
					continue
				}
				cx, cy := e.cell()
				if hasCell(cells, cx, cy) {
					headb2DealPhysical(o, e, atkPower, splashScale, t, v)
				}
			}
			// 3. T1 highland shockwave (+ sluggish at E2) + S2 passive SP per triggered highland
			triggered := r.triggerHighlandSplash(o, spec, es, cells, atkPower, 1.0, 0, 0, t, v)
			r.grantS2HighlandSP(o, triggered)
		}
	}
	return true
}

func (headb2Handler) Tick(ops []*operator, enemies []*enemy, _ float64, t float64, spec *Spec, verdict *Verdict) {
	for _, o := range ops {
		if o == nil || o.spec.CharID != headb2CharID {
			continue
		}
		r, ok := getOperatorState[headb2Runtime](o)
		if !ok || !r.s3Active || len(r.s3Pending) == 0 {
			continue
		}
		if !o.alive() {
			r.s3Active = false
			r.s3Step = 0
			r.s3Pending = nil
			continue
		}
		for len(r.s3Pending) > 0 && r.s3Pending[0] <= t+1e-9 {
			r.s3Pending = r.s3Pending[1:]
			r.executeS3Strike(o, spec, enemies, t, verdict)
			r.s3Step++
			if r.s3Step >= headb2S3Hits {
				deactivate(o)
				break
			}
		}
	}
}

func (r *headb2Runtime) applyModTraitPower(power float64, es []*enemy, cells [][2]int) float64 {
	if r.modTraitScale <= 1.0 || r.modTraitCnt <= 0 || len(cells) == 0 {
		return power
	}
	cnt := 0
	for _, e := range es {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		cx, cy := e.cell()
		if hasCell(cells, cx, cy) {
			cnt++
		}
	}
	if cnt >= r.modTraitCnt {
		return power * r.modTraitScale
	}
	return power
}

func (r *headb2Runtime) grantS2HighlandSP(o *operator, triggered int) {
	if r.slot != 2 || triggered <= 0 || o.skillActive || o.spec.Skill == nil || r.s2SPPerHighland <= 0 {
		return
	}
	sk := o.spec.Skill
	capSP := sk.SPCost * float64(max(1, sk.MaxCharge))
	o.sp = o.spClock.AddNumeric(o.sp, float64(triggered)*r.s2SPPerHighland, capSP)
}

func headb2FacingVector(dir string) (float64, float64) {
	switch dir {
	case "Left":
		return -1, 0
	case "Up":
		return 0, -1
	case "Down":
		return 0, 1
	default: // Right
		return 1, 0
	}
}

func (r *headb2Runtime) executeS3Strike(o *operator, spec *Spec, es []*enemy, t float64, v *Verdict) {
	fx, fy := headb2FacingVector(r.direction)
	center := [2]float64{o.cell[0] + fx, o.cell[1] + fy}

	// Power = baseATK * (1 + atk_base + atk_step*step + auraAtkPct + shuAtkPct) + ulpiaAuraAtk
	buff := r.s3AtkBase + r.s3AtkStep*float64(r.s3Step) + o.auraAtkPct + o.shuAtkPct
	power := o.spec.ATK*(1.0+buff) + o.ulpiaAuraAtk

	cells := splashTiles(center, headb2S3SplashRadius)
	power = r.applyModTraitPower(power, es, cells)

	// Main target: highest-progress alive enemy in the tile directly in front (may be nil).
	mainCell := [2]int{int(math.Round(center[0])), int(math.Round(center[1]))}
	var mainTarget *enemy
	for _, e := range es {
		if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
			continue
		}
		cx, cy := e.cell()
		if cx != mainCell[0] || cy != mainCell[1] {
			continue
		}
		if mainTarget == nil || e.progress > mainTarget.progress {
			mainTarget = e
		}
	}
	if mainTarget != nil {
		headb2DealPhysical(o, mainTarget, power, r.s3AtkScale, t, v)
	}

	// Trait splash in the expanded 1.5-radius circle (13 tiles).
	splashScale := r.splashScale * r.splashDmgScale
	for _, e := range es {
		if e == mainTarget || e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		cx, cy := e.cell()
		if hasCell(cells, cx, cy) {
			headb2DealPhysical(o, e, power, splashScale, t, v)
		}
	}

	// Highland shockwave with BFS diffusion (max hops = r.s3Step: 0, 1, 2, 3, 4),
	// boosted by splash_atk_scale_bonus (3.5x), replacing sluggish with unmovable root.
	r.triggerHighlandSplash(o, spec, es, cells, power, r.s3HighlandBonus, r.s3Unmovable, r.s3Step, t, v)
}

// triggerHighlandSplash fires T1 highland shockwaves from highland tiles inside `cells`
// (plus up to `maxHops` orthogonal BFS diffusion steps to adjacent highland tiles during S3).
// Each highland tile triggers at most once per strike; returns total triggered highland count.
func (r *headb2Runtime) triggerHighlandSplash(
	o *operator,
	spec *Spec,
	es []*enemy,
	cells [][2]int,
	power float64,
	bonus float64,
	rootSec float64,
	maxHops int,
	t float64,
	v *Verdict,
) int {
	if r.highlandScale <= 0 || spec == nil || len(spec.HighlandCells) == 0 || len(cells) == 0 {
		return 0
	}
	highland := make(map[[2]int]bool, len(spec.HighlandCells))
	for _, c := range spec.HighlandCells {
		highland[[2]int{c[0], c[1]}] = true
	}

	type bfsNode struct {
		cell [2]int
		hop  int
	}
	visited := make(map[[2]int]bool)
	queue := make([]bfsNode, 0, len(cells))
	triggeredCells := make([][2]int, 0, len(cells))

	for _, c := range cells {
		if highland[c] && !visited[c] {
			visited[c] = true
			queue = append(queue, bfsNode{cell: c, hop: 0})
			triggeredCells = append(triggeredCells, c)
		}
	}

	// Deterministic BFS diffusion across 4-way adjacent highland tiles.
	dirs := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.hop >= maxHops {
			continue
		}
		for _, d := range dirs {
			nb := [2]int{cur.cell[0] + d[0], cur.cell[1] + d[1]}
			if highland[nb] && !visited[nb] {
				visited[nb] = true
				queue = append(queue, bfsNode{cell: nb, hop: cur.hop + 1})
				triggeredCells = append(triggeredCells, nb)
			}
		}
	}

	if len(triggeredCells) == 0 {
		return 0
	}
	sort.Slice(triggeredCells, func(i, j int) bool {
		if triggeredCells[i][0] != triggeredCells[j][0] {
			return triggeredCells[i][0] < triggeredCells[j][0]
		}
		return triggeredCells[i][1] < triggeredCells[j][1]
	})

	scale := r.highlandScale * bonus
	for _, cell := range triggeredCells {
		for _, victimCell := range crossCells(cell) {
			for _, e := range es {
				if e == nil || !e.alive() || e.leaked || e.offMap || e.spec.IsFlying || e.isNeutralAlly() {
					continue
				}
				cx, cy := e.cell()
				if cx != victimCell[0] || cy != victimCell[1] {
					continue
				}
				headb2DealPhysical(o, e, power, scale, t, v)
				if !e.alive() {
					continue
				}
				if rootSec > 0 {
					e.applyBind(rootSec)
				} else if r.highlandSluggish > 0 {
					e.sluggishTimer = math.Max(e.sluggishTimer, r.highlandSluggish)
				}
			}
		}
	}
	return len(triggeredCells)
}

func headb2DealPhysical(o *operator, e *enemy, power, scale, t float64, v *Verdict) float64 {
	if e == nil || !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() {
		return 0
	}
	if p := e.dodgeVs("PHYSICAL"); p > 0 && o.ensureProbRNG().chance(p) {
		return 0
	}
	dmg := resolveDamage(power, "PHYSICAL", scale, e.def(), e.res(), 0)
	dealt := e.takeTyped(dmg, "PHYSICAL", o, false)
	if dealt <= 0 {
		return 0
	}
	if v != nil {
		v.DamageDealt += dealt
	}
	if !e.alive() && !e.pendingReborn() && e.deathTime < 0 {
		e.deathTime = t
		if v != nil {
			v.Events = append(v.Events, Event{T: t, Kind: "kill", Who: e.spec.Name})
		}
	}
	return dealt
}
