package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"rios-sim/timing"
	"slices"
	"sync"
)

// Enemy and legacy normal records have one event. Operator actions can have several.
// The offline catalog also retains all skill, direction and multi-hit timelines.
type attackAnimation struct {
	MaxScale float64   `json:"max_scale,omitempty"`
	Healing  bool      `json:"healing,omitempty"`
	Seconds  []float64 `json:"event_seconds,omitempty"`
	Length   float64   `json:"duration_seconds,omitempty"`
	Events   []int     `json:"on_attack"`
	Duration int       `json:"duration"`
}
type animationIndex map[string]attackAnimation

var animationCache sync.Map

func loadAnimations() (animationIndex, error) {
	path := os.Getenv("RIOS_ANIM_TIMING")
	if path == "" {
		return nil, nil
	}
	if v, ok := animationCache.Load(path); ok {
		return v.(animationIndex), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var catalog struct {
		Schema    int            `json:"schema"`
		FPS       int            `json:"fps"`
		Normal    animationIndex `json:"normal"`
		Operators animationIndex `json:"operators"`
	}
	if err = json.Unmarshal(data, &catalog); err != nil {
		return nil, fmt.Errorf("RIOS_ANIM_TIMING: %w", err)
	}
	if catalog.Schema != 1 || catalog.FPS != 30 || len(catalog.Normal)+len(catalog.Operators) == 0 {
		return nil, fmt.Errorf("invalid animation catalog %s", path)
	}
	for key, a := range catalog.Normal {
		if key == "" || len(a.Events) != 1 || a.Duration <= 0 || a.Events[0] < 0 || a.Events[0] > a.Duration {
			return nil, fmt.Errorf("invalid normal attack timing for %q", key)
		}
	}
	if catalog.Normal == nil {
		catalog.Normal = make(animationIndex)
	}
	for key, a := range catalog.Operators {
		if key == "" || a.MaxScale < .1 || a.Duration <= 0 || len(a.Events) == 0 || !slices.IsSorted(a.Events) || a.Events[0] < 0 || a.Events[len(a.Events)-1] > a.Duration ||
			(len(a.Seconds) > 0 && (len(a.Seconds) != len(a.Events) || a.Length <= 0 || !slices.IsSorted(a.Seconds) || a.Seconds[0] < 0 || a.Seconds[len(a.Seconds)-1] > a.Length+1e-6)) {
			return nil, fmt.Errorf("invalid operator attack timing for %q", key)
		}
		catalog.Normal[key] = a
	}
	v, _ := animationCache.LoadOrStore(path, catalog.Normal)
	return v.(animationIndex), nil
}

// Consecutive eligible frames only. Losing the target or being interrupted
// starts a fresh animation. Cooldown runs from the start, not the event.
type attackWindup[T any] struct {
	target        *T
	last, elapsed int
}

func (w *attackWindup[T]) step(frame int, target *T, a attackAnimation) (started, hit bool) {
	started = w.target != target || w.last+1 != frame
	if started {
		w.elapsed = 0
	} else {
		w.elapsed++
	}
	w.target, w.last = target, frame
	hit = w.elapsed == a.Events[0]
	if hit {
		w.target = nil
	}
	return
}

// A hybrid keeps its launch mode through the event, even if blocked mid-shot.
func (e *enemy) normalAnimation() (attackAnimation, bool) {
	w := &e.windup
	continuing := w.target != nil && w.last+1 == e.sim.Frame() && w.target.alive() && w.target.deploySeq == e.windupDeploySeq && !e.routePaused
	if !continuing {
		w.target = nil
	}
	index := e.sim.animations
	a, ok := index[e.spec.EnemyID]
	if !ok {
		blocked := e.blockedBy != nil
		if continuing {
			blocked = e.windupBlocked
		}
		mode := "/Attack"
		if blocked {
			mode = "/Combat"
		}
		a, ok = index[e.spec.EnemyID+mode]
	}
	return a, ok && (continuing || float64(a.Duration)/gameLogicFPS <= timing.AttackInterval(e.interval()))
}

// PRTS 作战机制/sandbox, timeMode=0. Scale once at windup start, using
// unrounded clip seconds where available so rounding happens only once.
func (a attackAnimation) eventFrames(interval float64) []int {
	if a.MaxScale == 0 {
		return a.Events
	}
	duration := a.Length
	if duration <= 0 {
		duration = float64(a.Duration) / gameLogicFPS
	}
	scale := min(a.MaxScale, max(.1, interval/duration))
	frames := make([]int, len(a.Events))
	for i, f := range a.Events {
		raw := float64(f)
		if len(a.Seconds) > 0 {
			raw = a.Seconds[i] * gameLogicFPS
		}
		frames[i] = int(math.Round(raw * scale))
	}
	return frames
}

type healLock struct {
	target *operator
	seq    int
}

func (l healLock) valid() bool {
	return l.target != nil && l.target.alive() && l.target.deploySeq == l.seq
}

type operatorSwing struct {
	power             float64
	start, last, next int
	skill             bool
	events            []int
	targets           []*enemy
	heals             []healLock
	extra             healLock
}

func (op *operator) attackAnimationFor(interval float64) (attackAnimation, bool) {
	if op.sim == nil || op.sim.animations == nil || op.sim.frame == nil || interval <= 0 {
		return attackAnimation{}, false
	}
	key := op.spec.CharID
	if op.skillActive {
		switch op.spec.AnimationSkillSlot {
		case 1:
			key += "/S1"
		case 2:
			key += "/S2"
		case 3:
			key += "/S3"
		default:
			return attackAnimation{}, false
		}
	}
	a, ok := op.sim.animations[key]
	if !ok || (a.MaxScale == 0 && float64(a.Duration)/gameLogicFPS > interval) {
		return attackAnimation{}, false
	}
	if len(a.Events) > 1 {
		// Animation events alone do not grant additional attacks.
		if a.Healing || op.timedHits() != len(a.Events) {
			return attackAnimation{}, false
		}
	}
	return a, true
}

func (op *operator) timedHits() int {
	if !op.skillActive && op.spec.CharID == "char_252_bibeak" {
		return 2
	}
	if op.spec.ComboHits > 1 && math.Abs(op.atkScale()-1) < 1e-9 {
		return op.spec.ComboHits
	}
	return op.hitCount()
}

func (op *operator) resumeSwing() *operatorSwing {
	s := op.swing
	if s == nil {
		return nil
	}
	if op.sim == nil || op.sim.frame == nil || s.last+1 != op.sim.Frame() || s.skill != op.skillActive {
		op.swing = nil
		return nil
	}
	s.targets = slices.DeleteFunc(s.targets, func(e *enemy) bool {
		return !e.alive() || e.leaked || e.offMap || e.isNeutralAlly() || e.disguisedNeutral
	})
	s.heals = slices.DeleteFunc(s.heals, func(l healLock) bool { return !l.valid() })
	if !s.extra.valid() {
		s.extra = healLock{}
	}
	if len(s.targets)+len(s.heals) == 0 && s.extra.target == nil {
		op.swing = nil
		return nil
	}
	return s
}

func (op *operator) beginSwing(a attackAnimation, interval float64, targets []*enemy, heals []*operator, extra *operator) *operatorSwing {
	f := op.sim.Frame()
	s := &operatorSwing{start: f, last: f, skill: op.skillActive, events: a.eventFrames(interval), targets: slices.Clone(targets)}
	for _, h := range heals {
		s.heals = append(s.heals, healLock{h, h.deploySeq})
	}
	if extra != nil {
		s.extra = healLock{extra, extra.deploySeq}
	}
	op.swing = s
	return s
}

// Include all events quantized to this frame. Keep hit indices for final-hit bonuses.
func (s *operatorSwing) advance(f int) (int, int) {
	s.last = f
	first := s.next
	for s.next < len(s.events) && s.events[s.next] <= f-s.start {
		s.next++
	}
	return first, s.next
}
