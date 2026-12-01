package main

import "testing"

func TestOperatorHandlerRegistry(t *testing.T) {
	expected := []string{
		"char_2027_wang",
		"char_1050_chen3",
		"char_2023_ling",
		"char_1035_wisdel",
		"char_2025_shu",
		"char_4132_ascln",
		"char_4133_logos",
		"char_2012_typhon",
		"char_4247_oxi",
		"char_4244_tocka",
		"char_4230_mcnist",
		"char_4145_ulpia",
		"char_4195_radian",
		"char_4246_dminon",
		"char_1046_sbell2",
	}
	for _, id := range expected {
		h := operatorHandlerFor(id)
		if h == nil {
			t.Fatalf("missing OperatorHandler for %s", id)
		}
		if _, ok := h.(SpecBuilder); !ok {
			t.Fatalf("handler for %s does not implement SpecBuilder", id)
		}
	}
	if operatorHandlerFor("char_nonexistent_test") != nil {
		t.Fatalf("expected nil for unregistered charID")
	}
}
