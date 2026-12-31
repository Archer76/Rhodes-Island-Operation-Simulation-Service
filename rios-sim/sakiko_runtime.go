package main

import (
	"fmt"
	"math"
	"reflect"
)

// --- Sakiko Skills ---

const (
	sakikoFeverMax      = 100.0
	sakikoFeverDuration = 10.0
)

type sakikoTimbre uint8

const (
	sakikoTimbrePiano sakikoTimbre = iota
	sakikoTimbreOrgan
)

func isAveMujicaChar(charID string) bool {
	switch charID {
	case "char_4182_oblvns", "char_4183_mortis", "char_4184_dolris", "char_4185_amoris", "char_4186_tmoris":
		return true
	default:
		return false
	}
}

type sakikoRuntimeNote struct {
	id          int
	kind        string // "ordinary", "s1", "s2_piano", "s2_organ", "s3_piano", "s3_organ"
	dmgType     string // "PHYSICAL", "MAGIC"
	raw         float64
	speed       float64
	passThrough bool
	passbyDelay float64
	passbyLeft  float64
	passing     bool
	hitEnemies  map[int]bool

	phase          sakikoNotePhase
	born           float64
	freeEntered    float64
	firstFree      bool
	target         int
	pos            [2]float64
	dir            [2]float64
	origin         [2]float64
	axis           [2]float64
	positive       bool
	turnWeight     float64
	outOfRangeTime float64
}

type sakikoRuntimeState struct {
	Source          *SakikoSourceSpec
	Slot            int
	Timbre          sakikoTimbre
	S1Scales        [8]float64
	S1Angle         float64
	S2PianoATKBuff  float64
	S2OrganASPDBuff float64
	S2PassbyDelay   float64
	S3ATKScale      float64
	S3ASPDBuff      float64

	Fever       float64
	FeverActive bool
	FeverTimer  float64

	Notes      []*sakikoRuntimeNote
	NextNoteID int

	S1Activations         int
	S2Toggles             int
	S3Activations         int
	FeverTriggers         int
	FeverDeathPreventions int
	FeverRetreats         int
}

func newSakikoRuntimeState(src *SakikoSourceSpec) *sakikoRuntimeState {
	if src == nil {
		return nil
	}
	st := &sakikoRuntimeState{
		Source: src,
		Slot:   src.Slot,
		Timbre: sakikoTimbrePiano,
	}
	bb := src.SkillBlackboard
	switch src.Slot {
	case 1:
		keys := [8]string{
			"atk_scale", "atk_scale_2", "atk_scale_3", "atk_scale_4",
			"atk_scale_5", "atk_scale_6", "atk_scale_7", "atk_scale_8",
		}
		for i, k := range keys {
			st.S1Scales[i] = bb[k]
		}
		st.S1Angle = bb["angle"]
		if st.S1Angle == 0 {
			st.S1Angle = 15
		}
	case 2:
		st.S2PianoATKBuff = bb["attack@atk"]
		st.S2OrganASPDBuff = bb["attack@attack_speed"]
		st.S2PassbyDelay = bb["attack@passby_delay"]
		if st.S2PassbyDelay <= 0 {
			st.S2PassbyDelay = 0.5
		}
	case 3:
		st.S3ATKScale = bb["attack@atk_scale"]
		if st.S3ATKScale <= 0 {
			st.S3ATKScale = 1.0
		}
		st.S3ASPDBuff = bb["attack@attack_speed"]
	}
	return st
}

func (st *sakikoRuntimeState) extraASPD() float64 {
	if st == nil {
		return 0
	}
	if st.Slot == 2 && st.Timbre == sakikoTimbreOrgan {
		return st.S2OrganASPDBuff
	}
	return 0
}

func (st *sakikoRuntimeState) activeNoteCount() int {
	if st == nil {
		return 0
	}
	n := 0
	for _, note := range st.Notes {
		if note != nil && note.phase != sakikoNoteRemoved {
			n++
		}
	}
	return n
}

func (st *sakikoRuntimeState) addFever(amount, t float64, opName string, verdict *Verdict) {
	if st == nil || st.FeverActive || amount <= 0 {
		return
	}
	st.Fever += amount
	if st.Fever >= sakikoFeverMax {
		st.Fever = sakikoFeverMax
		st.FeverActive = true
		st.FeverTimer = sakikoFeverDuration
		st.FeverTriggers++
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "sakiko_fever_start", Who: opName,
			})
		}
	}
}

func (st *sakikoRuntimeState) sourceRetreat() {
	if st == nil {
		return
	}
	for _, note := range st.Notes {
		if note != nil && note.phase != sakikoNoteTracking {
			note.phase = sakikoNoteRemoved
		}
	}
}

func (o *operator) sakikoActiveNoteCount() int {
	n := 0
	if o.sakikoStore != nil {
		n += o.sakikoStore.count()
	}
	if o.sakikoState != nil {
		n += o.sakikoState.activeNoteCount()
	}
	return n
}

func (o *operator) sakikoPenetration() (defPen, resPen float64) {
	if o == nil || o.spec.SakikoSource == nil {
		return 0, 0
	}
	src := o.spec.SakikoSource
	cnt := o.sakikoActiveNoteCount()
	maxCnt := src.MaxNoteCount
	if maxCnt <= 0 {
		maxCnt = 10
	}
	n := math.Min(float64(cnt), float64(maxCnt))
	defPen = math.Min(1.0, n*src.DefPenetrateRatio)
	resPen = math.Min(1.0, n*src.MagicResistPenetrateRatio)
	return defPen, resPen
}

func (o *operator) sakikoRangedScaleFor(target *enemy, isSkill bool, verdict *Verdict) float64 {
	if target != nil && target.blockedBy == o {
		return 1.0
	}
	if isSkill && o.spec.SakikoSource != nil && o.spec.SakikoSource.RangedDamageNoPenalty {
		if verdict != nil && o.spec.RangedAtkScale > 0 && o.spec.RangedAtkScale != 1 {
			verdict.SkillRangedExemptions++
		}
		return 1.0
	}
	if o.spec.RangedAtkScale > 0 {
		return o.spec.RangedAtkScale
	}
	return 1.0
}

func sakikoRotateVec(v [2]float64, deg float64) [2]float64 {
	rad := deg * math.Pi / 180.0
	c, s := math.Cos(rad), math.Sin(rad)
	return [2]float64{v[0]*c - v[1]*s, v[0]*s + v[1]*c}
}

func (o *operator) sakikoSpawnRuntimeNote(
	t float64,
	kind, dmgType string,
	raw, speed float64,
	target *enemy,
	angleOffsetDeg float64,
	passThrough bool,
	passbyDelay float64,
	verdict *Verdict,
) *sakikoRuntimeNote {
	st := o.sakikoState
	if st == nil {
		return nil
	}
	origin := [2]float64{float64(o.cell[0]), float64(o.cell[1])}
	baseDir := [2]float64{1, 0}
	targetIdx := -1
	turnWeight := 7.0 / 30.0
	if target != nil && target.alive() {
		targetIdx = target.index
		baseDir = sakikoUnitDirOrDefault(origin, target.position, baseDir)
		turnWeight = 1.0 / 6.0
	}
	dir := sakikoRotateVec(baseDir, angleOffsetDeg)
	if l := math.Hypot(dir[0], dir[1]); l > 0 {
		dir[0] /= l
		dir[1] /= l
	} else {
		dir = [2]float64{1, 0}
	}
	id := st.NextNoteID
	st.NextNoteID++
	note := &sakikoRuntimeNote{
		id:          id,
		kind:        kind,
		dmgType:     dmgType,
		raw:         raw,
		speed:       speed,
		passThrough: passThrough,
		passbyDelay: passbyDelay,
		phase:       sakikoNoteFree,
		born:        t,
		freeEntered: t,
		firstFree:   true,
		target:      targetIdx,
		pos:         origin,
		dir:         dir,
		origin:      origin,
		axis:        dir,
		positive:    id%2 == 0,
		turnWeight:  turnWeight,
	}
	st.Notes = append(st.Notes, note)
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{
			T: t, Kind: "sakiko_note_launch", Who: o.spec.Name,
		})
	}
	return note
}

func (o *operator) sakikoOnSkillActivate(t float64, verdict *Verdict) {
	st := o.sakikoState
	if st == nil || o.spec.SakikoSource == nil {
		return
	}
	switch st.Slot {
	case 1:
		// S1「新月的苏醒」：瞬发演奏 8 枚阶梯法术音符，立即结束施放以保留剩余充能。
		st.S1Activations++
		var target *enemy
		if o.sim != nil && o.sim.enemies != nil {
			cells := o.targetRange()
			for _, e := range o.sim.operatorEnemies() {
				if e == nil || !e.alive() || e.leaked || e.offMap {
					continue
				}
				ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
				if inCells(cells, ec) {
					target = e
					break
				}
			}
		}
		atk := o.atk()
		ranged := o.sakikoRangedScaleFor(target, true, verdict)
		for i := 0; i < 8; i++ {
			scale := st.S1Scales[i]
			if scale <= 0 {
				continue
			}
			angle := (float64(i) - 3.5) * st.S1Angle
			o.sakikoSpawnRuntimeNote(t, "s1", "MAGIC", atk*ranged*scale, sakikoNoteSpeed, target, angle, false, 0, verdict)
		}
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "sakiko_s1_cast", Who: o.spec.Name,
			})
		}
		o.skillActive = false
		o.skillTimer = 0

	case 2:
		// S2「满月的舞会」：切换钢琴 <-> 风琴音色，切换后立即回落以便继续充能。
		if st.Timbre == sakikoTimbrePiano {
			st.Timbre = sakikoTimbreOrgan
		} else {
			st.Timbre = sakikoTimbrePiano
		}
		st.S2Toggles++
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "sakiko_s2_toggle", Who: o.spec.Name,
			})
		}
		o.skillActive = false
		o.skillTimer = 0
		o.sp = 0
		o.spClock.Reset()

	case 3:
		// S3「残月的余响」：持续 25s，范围扩大至 3-21，双音色极值索敌与 Fever 免死。
		st.S3Activations++
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "sakiko_s3_start", Who: o.spec.Name,
			})
		}
	}
}

func (o *operator) sakikoOnSkillDeactivate() {
	// S3 结束时无需清空已在飞行中的音符；Fever 维持自身周期。
}

// sakikoShouldInterceptAttack 判断本次攻击是否由 sakiko_skills.go 接管：
// - S2 常态/切换音色攻击
// - S3 技能开启期间双音色 4 音符齐射
// - 无精确模组（E0/E1/E2 无模组或 Mod 1）的基础音符攻击
// Mod 2/3 非技能普通攻击仍保留既有 sakikoStore 路径以保证回归测试比特级一致。
func sakikoShouldInterceptAttack(op *operator) bool {
	if op == nil || op.spec.CharID != sakikoCharID || op.sakikoState == nil || op.spec.SakikoSource == nil {
		return false
	}
	if op.sakikoState.Slot == 2 {
		return true
	}
	if op.sakikoState.Slot == 3 && op.skillActive {
		return true
	}
	if !op.spec.SakikoSource.HasExactModuleNotes {
		return true
	}
	return false
}

func sakikoPickExtremeTargets(op *operator, enemies []*enemy) (highestRES, highestDEF *enemy) {
	cells := op.targetRange()
	for _, e := range enemies {
		if e == nil || !e.alive() || e.leaked || e.offMap {
			continue
		}
		ec := [2]int{int(math.RoundToEven(e.position[0])), int(math.RoundToEven(e.position[1]))}
		if !inCells(cells, ec) {
			continue
		}
		if highestRES == nil || e.res() > highestRES.res() || (e.res() == highestRES.res() && e.index < highestRES.index) {
			highestRES = e
		}
		if highestDEF == nil || e.def() > highestDEF.def() || (e.def() == highestDEF.def() && e.index < highestDEF.index) {
			highestDEF = e
		}
	}
	return highestRES, highestDEF
}

func sakikoExecuteAttack(op *operator, targets []*enemy, enemies []*enemy, t float64, verdict *Verdict) {
	st := op.sakikoState
	if st == nil || op.spec.SakikoSource == nil {
		return
	}
	atk := op.atk()
	var primary *enemy
	if len(targets) > 0 {
		primary = targets[0]
	}

	switch {
	case st.Slot == 3 && op.skillActive:
		// S3「残月的余响」：同时演奏 2 枚钢琴物理音符（追法抗最高）与 2 枚风琴法术音符（追防御最高）
		highRES, highDEF := sakikoPickExtremeTargets(op, enemies)
		if highRES == nil {
			highRES = primary
		}
		if highDEF == nil {
			highDEF = primary
		}
		rangedPiano := op.sakikoRangedScaleFor(highRES, true, verdict)
		rangedOrgan := op.sakikoRangedScaleFor(highDEF, true, verdict)
		rawPiano := atk * rangedPiano * st.S3ATKScale
		rawOrgan := atk * rangedOrgan * st.S3ATKScale
		op.sakikoSpawnRuntimeNote(t, "s3_piano", "PHYSICAL", rawPiano, sakikoNoteSpeed*1.5, highRES, -10, false, 0, verdict)
		op.sakikoSpawnRuntimeNote(t, "s3_piano", "PHYSICAL", rawPiano, sakikoNoteSpeed*1.5, highRES, 10, false, 0, verdict)
		op.sakikoSpawnRuntimeNote(t, "s3_organ", "MAGIC", rawOrgan, sakikoNoteSpeed*0.65, highDEF, -15, false, 0, verdict)
		op.sakikoSpawnRuntimeNote(t, "s3_organ", "MAGIC", rawOrgan, sakikoNoteSpeed*0.65, highDEF, 15, false, 0, verdict)

	case st.Slot == 2:
		// S2「满月的舞会」：按当前音色发射（Fever 期间二连击）
		burst := 1
		if st.FeverActive {
			burst = 2
		}
		ranged := op.sakikoRangedScaleFor(primary, false, verdict)
		raw := atk * ranged
		for i := 0; i < burst; i++ {
			angle := 0.0
			if burst == 2 {
				if i == 0 {
					angle = -8
				} else {
					angle = 8
				}
			}
			if st.Timbre == sakikoTimbrePiano {
				op.sakikoSpawnRuntimeNote(t, "s2_piano", "PHYSICAL", raw, sakikoNoteSpeed*1.5, primary, angle, true, st.S2PassbyDelay, verdict)
			} else {
				op.sakikoSpawnRuntimeNote(t, "s2_organ", "MAGIC", raw, sakikoNoteSpeed*0.65, primary, angle, false, 0, verdict)
			}
		}
		spOnAttack(op)

	default:
		// 无模组 / Mod 1 基础音符（遵循远程 80% 惩罚与精确天赋一参数）
		ranged := op.sakikoRangedScaleFor(primary, false, verdict)
		op.sakikoSpawnRuntimeNote(t, "ordinary", "PHYSICAL", atk*ranged, sakikoNoteSpeed, primary, 0, false, 0, verdict)
		spOnAttack(op)
	}
}

func sakikoExecuteNoTargetAttack(op *operator, t float64, verdict *Verdict) {
	sakikoExecuteAttack(op, nil, nil, t, verdict)
}

func sakikoSinePosition(origin, axis [2]float64, entered, t float64, positive bool) ([2]float64, [2]float64, bool) {
	x := (t - entered) * 1.3
	if x > 6*math.Pi {
		return [2]float64{}, [2]float64{}, false
	}
	sign := -1.0
	if positive {
		sign = 1.0
	}
	period := math.Min(3, math.Floor(x/(2*math.Pi))+1)
	y := sign * 0.3 * period * math.Sin(x)
	pos := [2]float64{
		origin[0] + axis[0]*x - axis[1]*y,
		origin[1] + axis[1]*x + axis[0]*y,
	}
	dy := sign * 0.3 * period * math.Cos(x)
	tx := axis[0] - axis[1]*dy
	ty := axis[1] + axis[0]*dy
	if l := math.Hypot(tx, ty); l > 0 {
		return pos, [2]float64{tx / l, ty / l}, true
	}
	return pos, axis, true
}

func (o *operator) sakikoApplyRuntimeNoteHit(note *sakikoRuntimeNote, target *enemy, t float64, verdict *Verdict) float64 {
	if target == nil || !target.alive() {
		return 0
	}
	defPen, resPen := o.sakikoPenetration()
	dmg := resolveDamage(note.raw, note.dmgType, 1.0, target.def()*(1-defPen), target.res()*(1-resPen), 0)
	dealt := target.takeTyped(dmg, note.dmgType, o, false)
	if dealt > 0 {
		if !target.alive() && !target.pendingReborn() {
			target.deathTime = t
		}
		if o.sakikoState != nil && o.spec.SakikoSource != nil && o.spec.SakikoSource.Talent2FeverCount > 0 {
			o.sakikoState.addFever(o.spec.SakikoSource.Talent2FeverCount, t, o.spec.Name, verdict)
		}
		if verdict != nil {
			verdict.DamageDealt += dealt
			verdict.Events = append(verdict.Events, Event{
				T: t, Kind: "sakiko_note_hit", Who: o.spec.Name,
			})
			if !target.alive() && !target.pendingReborn() {
				verdict.Events = append(verdict.Events, Event{
					T: t, Kind: "kill", Who: target.spec.Name,
				})
			}
		}
	}
	return dealt
}

func sakikoRuntimeTick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op.spec.CharID != sakikoCharID || op.sakikoState == nil {
			continue
		}
		st := op.sakikoState
		if !op.alive() {
			st.sourceRetreat()
			continue
		}

		// 1. Fever 计时器推进与结束清算（S3 Fever 免死成员在 Fever 结束后退场）
		if st.FeverActive {
			st.FeverTimer -= dt
			if st.FeverTimer <= 0 {
				st.FeverActive = false
				st.FeverTimer = 0
				st.Fever = 0
				if verdict != nil {
					verdict.Events = append(verdict.Events, Event{
						T: t, Kind: "sakiko_fever_end", Who: op.spec.Name,
					})
				}
				for _, ally := range ops {
					if ally != nil && ally.alive() && ally.sakikoFeverDeathPrevented {
						ally.sakikoFeverDeathPrevented = false
						for _, b := range ally.blocking {
							b.blockedBy = nil
						}
						ally.blocking = nil
						ally.hp = 0
						ally.retreated = true
						st.FeverRetreats++
						if verdict != nil {
							verdict.Events = append(verdict.Events, Event{
								T: t, Kind: "sakiko_fever_retreat", Who: ally.spec.Name,
							})
						}
					}
				}
			} else {
				st.Fever = math.Max(0, (st.FeverTimer/sakikoFeverDuration)*sakikoFeverMax)
			}
		}

		// 2. S1「新月的苏醒」2 层充能满时自动释放一次
		if st.Slot == 1 && op.spec.Skill != nil && !op.skillActive {
			maxCharge := op.spec.Skill.MaxCharge
			if maxCharge <= 0 && st.Source != nil {
				maxCharge = st.Source.SkillMaxCharge
			}
			if maxCharge >= 2 && op.spec.Skill.SPCost > 0 {
				fullSP := op.spec.Skill.SPCost * float64(maxCharge)
				if op.spClock.ReadyNumeric(op.sp, fullSP) {
					activate(op, t, spec, nil, verdict, false)
				}
			}
		}

		// 3. 推进 sakikoState.Notes（基础音符 / S1 / S2 / S3 音符）
		rangeCells := op.targetRange()
		noteDelay := 1.0
		if st.Source != nil && st.Source.NoteDelay > 0 {
			noteDelay = st.Source.NoteDelay
		}
		for _, note := range st.Notes {
			if note == nil || note.phase == sakikoNoteRemoved {
				continue
			}

			// 3a. S2 钢琴穿过态：命中后继续沿原方向直飞 passby_delay 秒并可穿透沿途其他敌人
			if note.passing {
				step := note.speed * dt
				nextPos := [2]float64{note.pos[0] + note.dir[0]*step, note.pos[1] + note.dir[1]*step}
				for _, e := range enemies {
					if e == nil || !e.alive() || e.leaked || e.offMap {
						continue
					}
					if note.hitEnemies[e.index] {
						continue
					}
					if sakikoPointToSegmentDist(e.position, note.pos, nextPos) <= sakikoNoteHitRadius {
						note.hitEnemies[e.index] = true
						op.sakikoApplyRuntimeNoteHit(note, e, t, verdict)
					}
				}
				note.pos = nextPos
				note.passbyLeft -= dt
				if note.passbyLeft <= 0 {
					note.phase = sakikoNoteRemoved
				}
				continue
			}

			// 3b. 自由态
			if note.phase == sakikoNoteFree {
				if note.target >= 0 {
					var target *enemy
					for _, e := range enemies {
						if e != nil && e.index == note.target && e.alive() {
							target = e
							break
						}
					}
					if target != nil {
						note.dir = sakikoUnitDirOrDefault(note.pos, target.position, note.dir)
						note.pos[0] += note.dir[0] * note.speed * dt
						note.pos[1] += note.dir[1] * note.speed * dt
						if !note.firstFree || t-note.born >= 0.1 {
							note.phase = sakikoNoteTracking
							note.firstFree = false
							if verdict != nil {
								verdict.Events = append(verdict.Events, Event{
									T: t, Kind: "sakiko_note_acquire", Who: op.spec.Name,
								})
							}
						}
					} else {
						note.target = -1
						note.origin = note.pos
						note.axis = note.dir
						note.freeEntered = t
						note.firstFree = false
					}
				} else {
					pos, dir, ok := sakikoSinePosition(note.origin, note.axis, note.freeEntered, t, note.positive)
					if !ok {
						note.phase = sakikoNoteRemoved
						continue
					}
					note.pos = pos
					note.dir = dir
					// 索敌：在 1 格追踪半径内找最近存活敌人
					bestIdx := -1
					bestDist := math.Inf(1)
					for _, e := range enemies {
						if e == nil || !e.alive() || e.leaked || e.offMap {
							continue
						}
						d := math.Hypot(e.position[0]-note.pos[0], e.position[1]-note.pos[1])
						if d < 1.0 && d < bestDist {
							bestDist = d
							bestIdx = e.index
						}
					}
					if bestIdx >= 0 && (!note.firstFree || t-note.born >= 0.1) {
						note.target = bestIdx
						note.phase = sakikoNoteTracking
						note.firstFree = false
						if verdict != nil {
							verdict.Events = append(verdict.Events, Event{
								T: t, Kind: "sakiko_note_acquire", Who: op.spec.Name,
							})
						}
					}
				}
			}

			// 3c. 追踪态
			if note.phase == sakikoNoteTracking {
				var target *enemy
				for _, e := range enemies {
					if e != nil && e.index == note.target && e.alive() {
						target = e
						break
					}
				}
				if target == nil {
					note.phase = sakikoNoteFree
					note.target = -1
					note.origin = note.pos
					note.axis = note.dir
					note.freeEntered = t
					note.firstFree = false
					continue
				}
				dist := math.Hypot(target.position[0]-note.pos[0], target.position[1]-note.pos[1])
				hit := dist <= sakikoNoteHitRadius
				if !hit {
					if dist > 0 {
						ux := (target.position[0] - note.pos[0]) / dist
						uy := (target.position[1] - note.pos[1]) / dist
						w := note.turnWeight
						note.dir = [2]float64{
							note.dir[0]*(1-w) + ux*w,
							note.dir[1]*(1-w) + uy*w,
						}
					}
					step := note.speed * dt
					nextPos := [2]float64{
						note.pos[0] + note.dir[0]*step,
						note.pos[1] + note.dir[1]*step,
					}
					if sakikoPointToSegmentDist(target.position, note.pos, nextPos) <= sakikoNoteHitRadius {
						hit = true
					}
					note.pos = nextPos
				}
				if hit {
					op.sakikoApplyRuntimeNoteHit(note, target, t, verdict)
					if note.passThrough && note.passbyDelay > 0 {
						note.passing = true
						note.passbyLeft = note.passbyDelay
						if note.hitEnemies == nil {
							note.hitEnemies = map[int]bool{}
						}
						note.hitEnemies[target.index] = true
						if l := math.Hypot(note.dir[0], note.dir[1]); l > 0 {
							note.dir[0] /= l
							note.dir[1] /= l
						}
					} else {
						note.phase = sakikoNoteRemoved
					}
				}
			}

			// 3d. 飘出攻击范围 delay 秒后消失（仅自由态生效）
			if note.phase == sakikoNoteFree {
				nc := [2]int{int(math.RoundToEven(note.pos[0])), int(math.RoundToEven(note.pos[1]))}
				if !inCells(rangeCells, nc) {
					note.outOfRangeTime += dt
					if note.outOfRangeTime >= noteDelay {
						note.phase = sakikoNoteRemoved
					}
				} else {
					note.outOfRangeTime = 0
				}
			}
		}
	}
}

// sakikoTryPreventFatalDamage 实现 S3「残月的余响」Fever 期间 Ave Mujica 成员免死：
// 受到致命伤害时不撤退（保留 1 HP 并标记），待 Fever 结束后统一退场。
func sakikoTryPreventFatalDamage(o *operator, dealt float64) bool {
	if o == nil || !isAveMujicaChar(o.spec.CharID) || o.hp-dealt > 0 {
		return false
	}
	if o.sim == nil || o.sim.objs == nil {
		return false
	}
	for _, other := range *o.sim.objs {
		if other == nil || !other.alive() || other.spec.CharID != sakikoCharID {
			continue
		}
		if other.skillActive && other.sakikoState != nil && other.sakikoState.Slot == 3 && other.sakikoState.FeverActive {
			o.hp = 1
			o.damageTaken += dealt
			o.sakikoFeverDeathPrevented = true
			other.sakikoState.FeverDeathPreventions++
			if o.sim.verdict != nil {
				var tm float64
				if o.sim.time != nil {
					tm = *o.sim.time
				}
				o.sim.verdict.Events = append(o.sim.verdict.Events, Event{
					T: tm, Kind: "sakiko_fever_death_prevent", Who: o.spec.Name,
				})
			}
			return true
		}
	}
	return false
}

const dolrisID = "char_4184_dolris"

type dolrisHandler struct{ declarativePluginOp }
type dolrisS1 struct {
	cells [][2]int
	heal  float64
}

func (h dolrisHandler) OnDeploy(o *operator, _ *Spec, _ float64, _ *Verdict) error {
	src, ok, err := getOperatorSpecCustomSource[PluginSourceSpec](o.spec, h.sourceKey)
	if err != nil {
		return err
	}
	if !ok || src == nil {
		return fmt.Errorf("dolris: missing %s", h.sourceKey)
	}
	if src.Slot != 1 {
		return nil
	}
	if src.OperatorSkill == nil || len(src.SkillRangeAbsCells) == 0 {
		return fmt.Errorf("dolris: missing S1 range or skill")
	}
	n, _, _ := extractRawBlackboardMap(src.OperatorSkill.Raw)
	heal := n["attack@heal_value_s1"]
	if heal <= 0 {
		return fmt.Errorf("dolris: missing S1 heal")
	}
	setOperatorState(o, &dolrisS1{cells: src.SkillRangeAbsCells, heal: heal})
	if o.sim != nil {
		o.sim.hasDolris = true
	}
	return nil
}

// Redirect before checking heal immunity. A blocked heal never falls back
// to the injured unit. Equal ratios keep deployment order.
func dolrisBeforeDamage(victim *operator) {
	ctx := victim.sim
	if ctx.ops == nil || !victim.alive() {
		return
	}
	for _, source := range *ctx.ops {
		rt, ok := getOperatorState[dolrisS1](source)
		if !ok || !source.alive() || !source.skillActive || !inCells(rt.cells, mrOpCell(victim)) {
			continue
		}
		target := victim
		lowest := 1.0
		for _, ally := range *ctx.ops {
			if ally == nil || ally.spec.CharID != "char_4182_oblvns" || !ally.alive() || !inCells(rt.cells, mrOpCell(ally)) {
				continue
			}
			if ratio := ally.hp / ally.maxHP(); ratio < lowest {
				target, lowest = ally, ratio
			}
		}
		target.healFromCharacter(source, rt.heal, ctx.verdict)
	}
}

// --- Sakiko Note Acquire ---

// Explicit eligible-target snapshot. Eligibility must be established outside
// this geometry kernel; hidden/camouflage and other selectors are not inferred.
type sakikoNoteCandidate struct {
	index    int
	position [2]float64
}

func nearestSakikoOrdinaryNoteTarget(position [2]float64, candidates []sakikoNoteCandidate) (int, error) {
	for _, x := range position {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return -1, fmt.Errorf("祥子音符位置非法")
		}
	}
	seen := map[int]bool{}
	best := -1
	distance := math.Inf(1)
	tie := false
	for _, c := range candidates {
		if c.index < 0 || seen[c.index] {
			return -1, fmt.Errorf("祥子音符候选身份非法或重复")
		}
		seen[c.index] = true
		for _, x := range c.position {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return -1, fmt.Errorf("祥子音符候选位置非法")
			}
		}
		d := math.Hypot(c.position[0]-position[0], c.position[1]-position[1])
		if d == 1 {
			return -1, fmt.Errorf("祥子音符追踪半径边界包含关系未证")
		}
		if d > 1 {
			continue
		}
		if d < distance {
			distance = d
			best = c.index
			tie = false
		} else if d == distance {
			tie = true
		}
	}
	if tie {
		return -1, fmt.Errorf("祥子音符等距最近目标优先级未证")
	}
	return best, nil
}

// A dispatched free-state update with explicitly certified eligible targets.
// Tracking invalidation remains the state update's responsibility, not a search.
func (s *sakikoOrdinaryStore) acquire(id int, t float64, position [2]float64, candidates []sakikoNoteCandidate) error {
	if id < 0 || id >= len(s.notes) {
		return fmt.Errorf("祥子音符身份不存在")
	}
	n := s.notes[id].state
	if n.phase != sakikoNoteFree || n.target >= 0 {
		return fmt.Errorf("祥子音符索敌须自由状态且无目标")
	}
	if e := s.validateSource(); e != nil {
		return e
	}
	target, e := nearestSakikoOrdinaryNoteTarget(position, candidates)
	if e != nil {
		return e
	}
	return s.update(id, t, false, target)
}

// --- Sakiko Note Damage ---

// Explicit damage event, not a note inventory or projectile scheduler. Current
// count includes the hitting note (public talent notes). Other penetration is
// supplied explicitly; this local ordinary-attribute path excludes range overrides.
func (o *operator) consumeSakikoNoteDamage(t float64, target *enemy, raw float64, kind string, count int, otherDefPen, otherResPen float64) (float64, error) {
	if o.spec.CharID != "char_4182_oblvns" || o.spec.ExactModuleTalent == nil {
		return 0, fmt.Errorf("祥子音符穿透缺少精确升级来源")
	}
	r := o.spec.ExactModuleTalent
	p, e := resolveExactCountModuleTalentPart(&OperatorStats{CharID: o.spec.CharID, Module: r.ModuleID, ModuleLevel: r.ModuleLevel, Elite: r.Elite, Level: r.Level, Potential: r.Potential}, r.RawPart)
	if e != nil || p == nil || !reflect.DeepEqual(p, r) {
		return 0, fmt.Errorf("祥子音符穿透来源或派生载荷不一致")
	}
	if !o.alive() {
		return 0, fmt.Errorf("祥子离场后的穿透授出存续未证")
	}
	if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 || count < 0 || math.IsNaN(raw) || math.IsInf(raw, 0) || raw < 0 {
		return 0, fmt.Errorf("祥子音符数量或缓存伤害非法")
	}
	for _, v := range []float64{otherDefPen, otherResPen} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
			return 0, fmt.Errorf("祥子外来百分比穿透非法")
		}
	}
	if kind != "PHYSICAL" && kind != "MAGIC" && kind != "TRUE" {
		return 0, fmt.Errorf("祥子音符伤害类型未定义")
	}
	if target == nil || !target.alive() {
		return 0, nil
	}
	n := math.Min(float64(count), bbValue(p.Blackboard, "max_cnt", 0))
	defPen := math.Min(1, otherDefPen+n*bbValue(p.Blackboard, "def_penetrate_ratio", 0))
	resPen := math.Min(1, otherResPen+n*bbValue(p.Blackboard, "magic_resist_penetrate_ratio", 0))
	dmg := resolveDamage(raw, kind, 1, target.def()*(1-defPen), target.res()*(1-resPen), 0)
	got := target.takeTyped(dmg, kind, o, false)
	if got > 0 && !target.alive() && !target.pendingReborn() {
		target.deathTime = t
	}
	return got, nil
}

// --- Sakiko Note Motion ---

// Binds a free sine segment to its actual inventory identity. Ordinary no-target
// launch only. This is not a simulation scheduler or collision detector.
type sakikoFreeSineBinding struct {
	store       *sakikoOrdinaryStore
	id          int
	trajectory  sakikoOrdinarySine
	moduleID    string
	moduleLevel int
	generation  uint64
	reentered   bool
}

func (s *sakikoOrdinaryStore) launchSine(t float64, origin, direction [2]float64, positive bool, cachedATK, cachedScale float64) (*sakikoFreeSineBinding, error) {
	if e := s.validateSource(); e != nil {
		return nil, e
	}
	trajectory, e := newSakikoOrdinarySine(s.owner.spec, t, origin, direction, positive)
	if e != nil {
		return nil, e
	}
	id, e := s.launch(t, -1, cachedATK, cachedScale)
	if e != nil {
		return nil, e
	}
	return &sakikoFreeSineBinding{store: s, id: id, trajectory: trajectory, moduleID: s.owner.spec.ExactModuleTalent.ModuleID, moduleLevel: s.owner.spec.ExactModuleTalent.ModuleLevel}, nil
}

// Bind a newly entered free segment after a dispatched tracking-loss update.
// Caller provides exact current position/direction; no tracking integrator is inferred.
func (b *sakikoFreeSineBinding) reenter(t float64, position, direction [2]float64, positive bool) (*sakikoFreeSineBinding, error) {
	s, id := b.store, b.id
	if s == nil {
		return nil, fmt.Errorf("祥子正弦重入无库存绑定")
	}

	if b.reentered {
		return nil, fmt.Errorf("祥子自由段已重入，不重复抽取轨迹")
	}
	if id < 0 || id >= len(s.notes) {
		return nil, fmt.Errorf("祥子重入音符身份不存在")
	}
	if e := s.validateSource(); e != nil {
		return nil, e
	}
	note := s.notes[id]
	n := note.state
	p := s.owner.spec.ExactModuleTalent
	if n.phase != sakikoNoteFree || n.target >= 0 || n.firstFree || n.freeGeneration != b.generation+1 || t != n.freeEntered || n.lastUpdate != n.freeEntered {
		return nil, fmt.Errorf("祥子正弦重入须对应追踪失效的入态时刻")
	}
	if note.moduleID != p.ModuleID || note.moduleLevel != p.ModuleLevel {
		return nil, fmt.Errorf("祥子音符重入来源更换未证")
	}
	trajectory, e := newSakikoOrdinarySine(s.owner.spec, t, position, direction, positive)
	if e != nil {
		return nil, e
	}
	b.reentered = true
	return &sakikoFreeSineBinding{store: s, id: id, trajectory: trajectory, moduleID: p.ModuleID, moduleLevel: p.ModuleLevel, generation: n.freeGeneration}, nil
}

// Explicitly dispatched update: evaluate actual free trajectory before choosing
// nearest. Once tracking begins this segment must no longer drive acquisition.
func (b *sakikoFreeSineBinding) acquire(t float64, candidates []sakikoNoteCandidate) ([2]float64, error) {
	if b.store == nil || b.id < 0 || b.id >= len(b.store.notes) {
		return [2]float64{}, fmt.Errorf("祥子正弦库存绑定非法")
	}
	if e := b.store.validateSource(); e != nil {
		return [2]float64{}, e
	}
	p := b.store.owner.spec.ExactModuleTalent
	if p.ModuleID != b.moduleID || p.ModuleLevel != b.moduleLevel {
		return [2]float64{}, fmt.Errorf("祥子正弦发射后来源更换未证")
	}
	n := b.store.notes[b.id].state
	if n.freeGeneration != b.generation || n.phase != sakikoNoteFree || (b.generation == 0 && !n.firstFree) {
		return [2]float64{}, fmt.Errorf("祥子首段自由轨迹已退出，重新入态轨迹须另建")
	}
	position, e := b.trajectory.position(t)
	if e != nil {
		return [2]float64{}, e
	}
	if e = b.store.acquire(b.id, t, position, candidates); e != nil {
		return [2]float64{}, e
	}
	return position, nil
}

// --- Sakiko Note Sine ---

// Ordinary no-target launch profile only: amplitude .3 and x-speed 1.3.
// Public 特殊机制#扩张正弦方向 defines local sin(x), first three periods.
// Sign is an explicit external random outcome, not an expected-value path.
type sakikoOrdinarySine struct {
	origin, axis [2]float64
	entered      float64
	sign         float64
}

func newSakikoOrdinarySine(source OperatorSpec, t float64, origin, direction [2]float64, positive bool) (sakikoOrdinarySine, error) {
	if !validSkillRangedExemption(source.CharID, source.SkillRangedExemption) {
		return sakikoOrdinarySine{}, fmt.Errorf("祥子正弦运动缺少精确模组来源")
	}
	if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
		return sakikoOrdinarySine{}, fmt.Errorf("祥子正弦入态时间非法")
	}
	for _, v := range [][2]float64{origin, direction} {
		for _, x := range v {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return sakikoOrdinarySine{}, fmt.Errorf("祥子正弦坐标非法")
			}
		}
	}
	length := math.Hypot(direction[0], direction[1])
	if length == 0 || math.IsInf(length, 0) {
		return sakikoOrdinarySine{}, fmt.Errorf("祥子正弦方向未定义")
	}
	sign := -1.0
	if positive {
		sign = 1
	}
	return sakikoOrdinarySine{origin: origin, axis: [2]float64{direction[0] / length, direction[1] / length}, entered: t, sign: sign}, nil
}
func (p sakikoOrdinarySine) position(t float64) ([2]float64, error) {
	if p.sign != 1 && p.sign != -1 {
		return [2]float64{}, fmt.Errorf("祥子正弦随机分支未给定")
	}
	if math.IsNaN(t) || math.IsInf(t, 0) || t < p.entered {
		return [2]float64{}, fmt.Errorf("祥子正弦求值时间非法")
	}
	x := (t - p.entered) * 1.3
	if x > 6*math.Pi {
		return [2]float64{}, fmt.Errorf("祥子扩张正弦第三周期之后轨迹未证")
	}
	period := math.Min(3, math.Floor(x/(2*math.Pi))+1)
	y := p.sign * .3 * period * math.Sin(x)
	out := [2]float64{p.origin[0] + p.axis[0]*x - p.axis[1]*y, p.origin[1] + p.axis[1]*x + p.axis[0]*y}
	for _, v := range out {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return [2]float64{}, fmt.Errorf("祥子正弦位置溢出")
		}
	}
	return out, nil
}

// --- Sakiko Note State ---

// Ordinary (non-skill) notes only. Public movement-state rules:
// https://prts.wiki/w/丰川祥子#天赋 . This kernel does not schedule updates,
// pick nearest targets, integrate motion, detect hits or authorize combat.
type sakikoNotePhase uint8

const (
	sakikoNoteFree sakikoNotePhase = iota
	sakikoNoteTracking
	sakikoNoteRemoved
)

type sakikoOrdinaryNote struct {
	phase            sakikoNotePhase
	born, lastUpdate float64
	freeEntered      float64
	firstFree        bool
	freeGeneration   uint64
	target           int // -1 is explicitly no target; index 0 is a valid identity.
}

func newSakikoOrdinaryNote(source OperatorSpec, t float64, target int) (*sakikoOrdinaryNote, error) {
	if !validSkillRangedExemption(source.CharID, source.SkillRangedExemption) {
		return nil, fmt.Errorf("祥子音符状态缺少精确模组来源")
	}
	if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 || target < -1 {
		return nil, fmt.Errorf("祥子音符初态参数非法")
	}
	return &sakikoOrdinaryNote{phase: sakikoNoteFree, born: t, lastUpdate: t, freeEntered: t, firstFree: true, target: target}, nil
}

// An already-dispatched update. Caller provides target validity and, only when
// there is no target, the independently selected nearest eligible target.
func (n *sakikoOrdinaryNote) update(t float64, valid bool, nearest int) error {
	if math.IsNaN(t) || math.IsInf(t, 0) || t < n.lastUpdate || nearest < -1 {
		return fmt.Errorf("祥子音符更新时间或目标非法")
	}
	if valid && n.target < 0 {
		return fmt.Errorf("祥子音符不存在目标却声明有效")
	}
	n.lastUpdate = t
	switch n.phase {
	case sakikoNoteFree:
		if n.target < 0 {
			n.target = nearest
			valid = nearest >= 0
		}
		if valid && (!n.firstFree || t-n.born >= .1) {
			n.phase = sakikoNoteTracking
			n.firstFree = false
		}
	case sakikoNoteTracking:
		if !valid {
			n.phase = sakikoNoteFree
			n.freeGeneration++
			n.freeEntered = t
			n.target = -1
		}
	}
	return nil
}

// Ordinary notes have no post-hit state. No damage is applied by this method.
func (n *sakikoOrdinaryNote) hit() error {
	if n.phase != sakikoNoteTracking {
		return fmt.Errorf("祥子普通音符非追踪状态不能认领命中")
	}
	n.phase = sakikoNoteRemoved
	return nil
}

// Source retreat removes all notes except those currently tracking. This does
// not decide the subsequent lifetime of retained notes or their cached damage.
func (n *sakikoOrdinaryNote) sourceRetreat() {
	if n.phase != sakikoNoteTracking {
		n.phase = sakikoNoteRemoved
	}
}

// --- Sakiko Note Store ---

// Local ordinary-note inventory. Events are explicitly dispatched; no trajectory,
// collision discovery, random launch angle or timeout schedule is inferred.
type sakikoStoredNote struct {
	state       *sakikoOrdinaryNote
	raw         float64
	moduleID    string
	moduleLevel int
}
type sakikoOrdinaryStore struct {
	owner *operator
	notes []*sakikoStoredNote
}

// Both independent authenticated payloads must name the same module tier.
// Their validators already bind each tier to the same canonical part hash.
func (s *sakikoOrdinaryStore) validateSource() error {
	if s.owner == nil {
		return fmt.Errorf("祥子音符库存无来源")
	}
	r, p := s.owner.spec.SkillRangedExemption, s.owner.spec.ExactModuleTalent
	if !validSkillRangedExemption(s.owner.spec.CharID, r) || p == nil || r.ModuleID != p.ModuleID || r.ModuleLevel != p.ModuleLevel {
		return fmt.Errorf("祥子音符库存来源混档或缺失")
	}
	exact, e := resolveExactCountModuleTalentPart(&OperatorStats{CharID: s.owner.spec.CharID, Module: p.ModuleID, ModuleLevel: p.ModuleLevel, Elite: p.Elite, Level: p.Level, Potential: p.Potential}, p.RawPart)
	if e != nil || exact == nil || !reflect.DeepEqual(exact, p) {
		return fmt.Errorf("祥子音符库存天赋来源非法")
	}
	return nil
}
func (s *sakikoOrdinaryStore) launch(t float64, target int, cachedATK, cachedScale float64) (int, error) {
	if s.owner == nil || !s.owner.alive() {
		return -1, fmt.Errorf("祥子音符库存无持有者")
	}
	if math.IsNaN(cachedATK) || math.IsInf(cachedATK, 0) || cachedATK < 0 || math.IsNaN(cachedScale) || math.IsInf(cachedScale, 0) || cachedScale < 0 || math.IsInf(cachedATK*cachedScale, 0) {
		return -1, fmt.Errorf("祥子音符缓存攻击或倍率非法")
	}
	if e := s.validateSource(); e != nil {
		return -1, e
	}
	n, e := newSakikoOrdinaryNote(s.owner.spec, t, target)
	if e != nil {
		return -1, e
	}
	s.notes = append(s.notes, &sakikoStoredNote{state: n, raw: cachedATK * cachedScale, moduleID: s.owner.spec.ExactModuleTalent.ModuleID, moduleLevel: s.owner.spec.ExactModuleTalent.ModuleLevel})
	return len(s.notes) - 1, nil
}
func (s *sakikoOrdinaryStore) count() int {
	n := 0
	for _, v := range s.notes {
		if v.state.phase != sakikoNoteRemoved {
			n++
		}
	}
	return n
}
func (s *sakikoOrdinaryStore) update(id int, t float64, valid bool, nearest int) error {
	if id < 0 || id >= len(s.notes) {
		return fmt.Errorf("祥子音符身份不存在")
	}
	return s.notes[id].state.update(t, valid, nearest)
}
func (s *sakikoOrdinaryStore) hit(t float64, id int, target *enemy, otherDefPen, otherResPen float64) (float64, error) {
	if s.owner == nil || id < 0 || id >= len(s.notes) {
		return 0, fmt.Errorf("祥子音符命中身份不存在")
	}
	if e := s.validateSource(); e != nil {
		return 0, e
	}
	n := s.notes[id]
	if n.moduleID != s.owner.spec.ExactModuleTalent.ModuleID || n.moduleLevel != s.owner.spec.ExactModuleTalent.ModuleLevel {
		return 0, fmt.Errorf("祥子音符发射后来源更换未证")
	}
	if n.state.phase != sakikoNoteTracking || target == nil || !target.alive() || target.index != n.state.target {
		return 0, fmt.Errorf("祥子音符命中目标或状态不一致")
	}
	if t < n.state.lastUpdate {
		return 0, fmt.Errorf("祥子音符命中早于状态更新")
	}
	// Count BEFORE removal, including this hitting note. Ordinary notes are physical.
	got, e := s.owner.consumeSakikoNoteDamage(t, target, n.raw, "PHYSICAL", s.count(), otherDefPen, otherResPen)
	if e != nil {
		return 0, e
	}
	if e = n.state.hit(); e != nil {
		return 0, e
	}
	return got, nil
}
func (s *sakikoOrdinaryStore) sourceRetreat() {
	for _, v := range s.notes {
		v.state.sourceRetreat()
	}
}

// --- Sakiko Note Turn ---

// Ordinary-note launch branch is immutable: acquisition/loss later does not
// select another launch profile. No random launch angle or motion integration.
type sakikoOrdinaryTurn struct{ weight float64 }

func newSakikoOrdinaryTurn(source OperatorSpec, hadTargetAtLaunch bool) (sakikoOrdinaryTurn, error) {
	if !validSkillRangedExemption(source.CharID, source.SkillRangedExemption) {
		return sakikoOrdinaryTurn{}, fmt.Errorf("祥子音符转向缺少精确模组来源")
	}
	weight := 7.0 / 30
	if hadTargetAtLaunch {
		weight = 1.0 / 6
	}
	return sakikoOrdinaryTurn{weight: weight}, nil
}

// One explicitly supplied frame of tracking. PRTS 弹道#转向速度 specifies a
// weighted direction and its example explicitly keeps the resulting magnitude.
// Do NOT renormalize current or output. Target direction alone is unit length.
func (p sakikoOrdinaryTurn) next(current, position, target [2]float64) ([2]float64, error) {
	if p.weight != 1.0/6 && p.weight != 7.0/30 {
		return [2]float64{}, fmt.Errorf("祥子普通音符转向分支非法")
	}
	for _, v := range [][2]float64{current, position, target} {
		for _, x := range v {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return [2]float64{}, fmt.Errorf("祥子音符转向向量非有限")
			}
		}
	}
	dx, dy := target[0]-position[0], target[1]-position[1]
	length := math.Hypot(dx, dy)
	if length == 0 || math.IsInf(length, 0) {
		return [2]float64{}, fmt.Errorf("祥子音符重合或溢出目标方向未定义，须先处理命中")
	}
	return [2]float64{current[0]*(1-p.weight) + dx/length*p.weight, current[1]*(1-p.weight) + dy/length*p.weight}, nil
}
