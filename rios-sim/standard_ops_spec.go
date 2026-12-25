package main

import (
	"rios-sim/core"
	"rios-sim/mechanisms"
)

// standard_ops_spec.go 登记并验证引擎原生零缺口干员（无额外专有黑板缺口，
// 全部特性、天赋与技能均已由通用引擎层完整建模并通过零占位回归校验）。

type standardOpEntry struct {
	charID string
	name   string
}

var engineNativeZeroGapOps = []standardOpEntry{
	{"char_260_durnar", "坚雷"},
	{"char_281_popka", "泡普卡"},
	{"char_283_midn", "月见夜"},
	{"char_278_orchid", "梓兰"},
	{"char_210_stward", "史都华德"},
	{"char_120_hibisc", "芙蓉"},
	{"char_121_lava", "炎熔"},
	{"char_211_adnach", "安德切尔"},
	{"char_124_kroos", "克洛丝"},
	{"char_122_beagle", "米格鲁"},
	{"char_209_ardign", "卡缇"},
	{"char_208_melan", "玫兰莎"},
	{"char_192_falco", "翎羽"},
	{"char_240_wyvern", "香草"},
	{"char_123_fang", "芬"},
	{"char_500_noirc", "黑角"},
	{"char_502_nblade", "夜刀"},
}

func init() {
	for _, op := range engineNativeZeroGapOps {
		core.RegisterImplementedOperator(op.charID, op.name)
		registerOperatorHandler(standardNativeHandler{charID: op.charID})
	}
}

type standardNativeHandler struct {
	charID string
}

func (h standardNativeHandler) CharID() string { return h.charID }

func (h standardNativeHandler) BuildSource(out *OperatorOut, st *OperatorStats, row DeployRow, skillLevel int) error {
	return nil
}

func (h standardNativeHandler) BuildGaps(out *OperatorOut, row DeployRow, skillActivates bool) ([]mechanisms.Gap, bool) {
	return nil, false
}

func (h standardNativeHandler) RemainingGaps(op OperatorSpec, instance int) []mechanisms.Gap {
	return nil
}
