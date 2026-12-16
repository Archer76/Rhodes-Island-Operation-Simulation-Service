package main

import (
	"rios-sim/app/solver"
	"rios-sim/mechanisms"
)

// 机制缺口判定与格式化已解耦至 rios-sim/app/solver；本文件仅保留 TUI 内部薄转发。

const mechanismIncompleteMessage = solver.MechanismIncompleteMessage

func finalMechanismGaps(c *appCtx) (bool, []mechanisms.Gap) {
	return solver.CheckMechanismGaps(c.solveStatus, c.solvePlaceholders, c.solveVerdict, c.solvePlan)
}

func mechanismGapLines(gaps []mechanisms.Gap) string {
	return solver.FormatMechanismGaps(gaps)
}
