package main

import (
	"fmt"
	"math"
)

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
