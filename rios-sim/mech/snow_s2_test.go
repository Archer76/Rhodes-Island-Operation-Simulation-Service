package mech

import "testing"

func TestSnowS2TemporaryGrowthAndOrder(t *testing.T) {
	home, other := [2]int{0, 0}, [2]int{4, 4}
	f := clockSnow(5)
	f.spec.MaxLayers = 5
	f.spec.Ground = append(f.spec.Ground, other)
	f.layers[home] = 4
	f.spreadCap = 3
	f.walkable = map[[2]int]bool{{0, 1}: true, {-1, 0}: true, {0, -1}: true, {1, 0}: true, {1, 1}: true, {0, 2}: true}
	f.cast()
	if f.layers[other] != 1 || f.layers[[2]int{0, 1}] != 1 || f.layers[[2]int{-1, 0}] != 1 || f.layers[[2]int{0, -1}] != 1 || len(f.layers) != 5 {
		t.Fatal("expected independent spread down, left, up and three temporary slots", f.layers)
	}
	delete(f.layers, [2]int{-1, 0})
	f.cast()
	if len(f.layers) != 5 || f.layers[[2]int{-1, 0}] != 1 || f.layers[[2]int{0, 1}] != 2 || f.layers[[2]int{0, 2}] != 0 {
		t.Fatal("cleared slot / second pulse", f.layers)
	}
	f.spreadCap = 20
	for i := 0; i < 2; i++ {
		f.cast()
	}
	if f.layers[[2]int{0, 2}] != 0 || f.layers[[2]int{1, 1}] != 0 {
		t.Fatal("diagonal or premature second hop", f.layers)
	}
	f.cast()
	if f.layers[[2]int{0, 2}] != 1 {
		t.Fatal("missing second hop", f.layers)
	}
}

type snowS2Ctx struct{ snowNeutralCtx }

func (*snowS2Ctx) Operators() []OpView {
	return []OpView{{Alive: true, ATK: 100, SnowGroundOnly: true, SnowSpreadCap: 20}}
}

func TestSnowS2GroundSlowWithoutFreeze(t *testing.T) {
	m, err := newSnow([]byte(`{"freeze":true,"fields":[{"ground":[[0,0]],"interval":5,"max_layers":5,"slow_per_layer":0.12,"magic_scale":1}]}`))
	if err != nil {
		t.Fatal(err)
	}
	s := m.(*Snow)
	f := s.fields[0]
	f.layers[[2]int{}] = 5
	c := &snowS2Ctx{}
	c.enemies = []EnemyView{{Alive: true, Index: 1, SnowExcluded: true}, {Alive: true, Index: 2}}
	s.SnowTickFrame(c)
	if len(c.freeze) != 0 || len(c.slow) != 1 || c.slow[0] != 2 || len(c.hit) != 1 || c.hit[0] != 2 || f.slowAt([2]int{}) != 0.4 {
		t.Fatal(c.freeze, c.slow, c.hit)
	}
	c.enemies[0].Cell = [2]int{1, 0}
	s.SnowTickFrame(c)
	if f.layers[[2]int{}] != 5 {
		t.Fatal("excluded enemy consumed snow")
	}
}

func TestSnowS2PulseUnderOccupant(t *testing.T) {
	f := clockSnow(5)
	f.firstOn = map[[2]int]int{}
	f.lastCell = map[int][2]int{1: {}}
	f.spreadCap = 20
	f.cast()
	c := &snowS2Ctx{}
	e := EnemyView{Index: 1, Alive: true}
	f.enter(c, [2]int{}, e, 100)
	f.enter(c, [2]int{1, 0}, e, 100)
	if len(c.hit) != 0 || len(f.layers) != 0 {
		t.Fatal("stationary unit must clear on exit without re-entry damage", c.hit, f.layers)
	}
}
