package mech

import (
	"math"
	"rios-sim/timing"
	"testing"
)

func clockSnow(interval float64) *SnowField {
	return &SnowField{spec: SnowFieldSpec{Interval: interval, MaxLayers: 99, Ground: [][2]int{{0, 0}}}, layers: map[[2]int]int{}}
}
func TestSnowFrameCycleExactBoundaryAndNeighbors(t *testing.T) {
	for _, tc := range []struct {
		interval float64
		frames   int
	}{{.5, 15}, {5.5, 165}, {math.Nextafter(.5, math.Inf(1)), 16}, {.51, 16}} {
		f := clockSnow(tc.interval)
		for i := 1; i <= tc.frames; i++ {
			f.tickMode(timing.DT, true)
			want := 0
			if i == tc.frames {
				want = 1
			}
			if f.layers[[2]int{0, 0}] != want {
				t.Fatalf("interval=%g update=%d layers=%d want=%d", tc.interval, i, f.layers[[2]int{0, 0}], want)
			}
		}
	}
	f := clockSnow(.51)
	for i := 1; i <= 46; i++ {
		f.tickMode(timing.DT, true)
	}
	if f.layers[[2]int{0, 0}] != 3 {
		t.Fatal("cycle lost remainder", f.layers)
	}
	legacy := clockSnow(.5)
	legacy.tick(1.5)
	if legacy.layers[[2]int{0, 0}] != 3 {
		t.Fatal("arbitrary dt lost catch-up", legacy.layers)
	}
}

type snowNeutralCtx struct {
	clockMechCtx
	hit, slow, freeze []int
}

func (c *snowNeutralCtx) Operators() []OpView { return []OpView{{Alive: true, ATK: 100}} }
func (c *snowNeutralCtx) EnemyHP(int) float64 { return 1000 }
func (c *snowNeutralCtx) SetEnemyFrozen(i int, on bool) {
	if on {
		c.freeze = append(c.freeze, i)
	}
}
func (c *snowNeutralCtx) ScaleEnemySpeed(i int, m float64) {
	if m < 1 {
		c.slow = append(c.slow, i)
	}
}
func (c *snowNeutralCtx) HitEnemy(i int, raw float64, kind string, src int) float64 {
	c.hit = append(c.hit, i)
	return raw
}

func TestSnowNeutralDoesNotClaimFirstEntry(t *testing.T) {
	m, err := newSnow([]byte(`{"freeze":true,"fields":[{"ground":[[0,0]],"interval":5,"max_layers":1,"slow_per_layer":0.2,"magic_scale":1}]}`))
	if err != nil {
		t.Fatal(err)
	}
	s := m.(*Snow)
	f := s.fields[0]
	cell := [2]int{}
	f.layers[cell] = 1
	c := &snowNeutralCtx{}
	c.enemies = []EnemyView{{Alive: true, Index: 1, Neutral: true}, {Alive: true, Index: 2}}
	s.SnowTickFrame(c)
	for _, indices := range [][]int{c.hit, c.slow, c.freeze} {
		if len(indices) != 1 || indices[0] != 2 {
			t.Fatalf("unexpected effects %v", indices)
		}
	}
	if _, ok := f.lastCell[1]; ok || f.firstOn[cell] != 2 {
		t.Fatal("neutral consumed snow")
	}
	c.enemies[0].Neutral = false
	s.SnowTickFrame(c)
	if len(c.hit) != 2 || c.hit[1] != 1 {
		t.Fatalf("revealed enemy did not enter snow: %v", c.hit)
	}
}
