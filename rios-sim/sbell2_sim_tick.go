package main

// sbell2SimTick 驱动圣聆初雪在主战斗循环 sim.go 中的全局逻辑（按 ops 扫描）
func sbell2SimTick(ops []*operator, enemies []*enemy, dt, t float64, spec *Spec, verdict *Verdict) {
	for _, op := range ops {
		if op == nil || op.spec.CharID != sbell2CharID || op.sbell2Runtime == nil {
			continue
		}
		rt := op.sbell2Runtime
		cfg := rt.Config

		if !op.alive() {
			rt.S2Active = false
			continue
		}

		// 1. 部署瞬间（Y 模组 Lv3 first_snow：实际积雪层由 SnowTickFrame 在步 3.5 即时落地，这里保留事件记录）
		if !rt.DeployedInitDone {
			rt.DeployedInitDone = true
			if cfg.T1FirstSnow {
				if verdict != nil {
					verdict.Events = append(verdict.Events, Event{
						T:    t,
						Kind: "sbell2_first_snow",
						Who:  op.spec.Name,
					})
				}
			}
		}

		// 2. S1 充能数同步（从通用状态机 SP 同步）
		if cfg.Slot == 1 && op.spec.Skill != nil && cfg.SPCost > 0 {
			maxCharges := cfg.MaxCharge
			if op.spec.Skill.MaxCharge > maxCharges {
				maxCharges = op.spec.Skill.MaxCharge
			}
			if maxCharges < 1 {
				maxCharges = 1
			}
			charges := 0
			for charges < maxCharges && op.spClock.ReadyNumeric(op.sp, float64(charges+1)*float64(cfg.SPCost)) {
				charges++
			}
			rt.S1Charges = charges
		}

		// 3. 技能三持续时间与诱导吸引剩余时长推进
		if op.skillActive && cfg.Slot == 3 {
			if rt.S3AttractRemaining > 0 {
				rt.S3AttractRemaining -= dt
				if rt.S3AttractRemaining < 0 {
					rt.S3AttractRemaining = 0
				}
			}
		} else {
			rt.S3AttractRemaining = 0
		}

		// 4. 技能二持续状态判定
		rt.S2Active = op.skillActive && cfg.Slot == 2
	}
}
