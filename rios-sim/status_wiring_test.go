package main

import "testing"

func TestStatusWiringIntegration(t *testing.T) {
	e := &enemy{
		spec: SpawnSpec{RES: 20},
		hp:   1000,
	}

	// 1. fragileState 接入 enemy.take：干员伤害吃脆弱，机制伤害（src == nil）不吃脆弱
	e.fragile.Add("test-fragile", 0.3, 5.0)
	dealtOp := e.take(100, &operator{})
	if dealtOp != 130 {
		t.Fatalf("expected fragile op damage 130, got %v", dealtOp)
	}
	dealtMech := e.take(100, nil)
	if dealtMech != 100 {
		t.Fatalf("expected mech damage 100 without fragile, got %v", dealtMech)
	}

	// 2. refractionState 接入 enemy.effectiveRes
	e.refraction.Set(true)
	if got := e.effectiveRes(70); got != 90 {
		t.Fatalf("expected effectiveRes with refraction=90, got %v", got)
	}
	e.refraction.Set(false)
	if got := e.effectiveRes(70); got != 20 {
		t.Fatalf("expected effectiveRes without refraction=20, got %v", got)
	}

	// 3. control.go + palsyState 接入 abnormalFlags
	if blocksMove(e.abnormalFlags()) || blocksAttack(e.abnormalFlags(), e.invincible) {
		t.Fatal("fresh enemy should not be blocked from move or attack")
	}
	e.stunTimer = 1.0
	if !blocksAttack(e.abnormalFlags(), false) {
		t.Fatal("stunned enemy should be blocked from attack")
	}
	if blocksMove(e.abnormalFlags()) {
		t.Fatal("stun alone should not trigger blocksMove")
	}
	e.stunTimer = 0
	e.diverIdle = 1.0
	if !blocksMove(e.abnormalFlags()) {
		t.Fatal("self-bind should trigger blocksMove")
	}

	// 4. element.go 满抗归零对齐法伤
	if got := resolveElementDamage(1000, 100); got != 0 {
		t.Fatalf("expected element damage at 100 res to be 0, got %v", got)
	}
}
