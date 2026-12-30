package main

import (
	"encoding/json"
	"fmt"
)

func bossNum(values map[string]float64, key string, fallback float64) float64 {
	if v, ok := values[key]; ok {
		return v
	}
	return fallback
}

// Keep stage-specific route legs and difficulty-adjusted stats in the spec.
// No battle-time access to the enemy database is needed.
func (c *spawnCtx) bossBranches(id string) (map[string][]SpawnSpec, error) {
	var keys []string
	switch id {
	case "enemy_1591_mutwin":
		if actions := c.st.Branches["boss"]; len(actions) == 0 || actions[0].EnemyKey != "enemy_1593_musnake" {
			return nil, nil
		}
		keys = []string{"boss"}
	case "enemy_1572_folchr":
		keys = []string{"folchr_m2_route", "folchr_fearpj_route"}
	case "enemy_1599_dctwch":
		keys = []string{"dctwch_p2_route"}
	case "enemy_1595_agbmes":
		keys = []string{"agbmes_branch", "enemy_1597_agbbms"}
	case "enemy_1553_lrdead_2":
		keys = []string{"enemy_1553_lrdead"}
	default:
		return nil, nil
	}
	out := map[string][]SpawnSpec{}
	for _, key := range keys {
		actions := c.st.Branches[key]
		if key == "enemy_1553_lrdead" || key == "enemy_1597_agbbms" {
			actions = []BranchAction{{EnemyKey: key, Count: 1, RouteIndex: -1}}
		}
		for _, a := range actions {
			level := summonLevel(c.defs, a.EnemyKey)
			stats, err := c.statsFor(a.EnemyKey, level)
			if err != nil {
				return nil, err
			}
			var legs []RouteLeg
			if a.RouteIndex >= 0 {
				if a.RouteIndex >= len(c.st.ExtraRoutes) {
					return nil, fmt.Errorf("%s route %d out of range", key, a.RouteIndex)
				}
				legs = c.st.LegsOf(c.st.ExtraRoutes[a.RouteIndex])
			}
			v := viewOf(stats, a.EnemyKey, level, legs, nil, c.lib, c.p3rArmed)
			raw, err := json.Marshal(unitSpecOf(v, 0, nil))
			if err != nil {
				return nil, err
			}
			var sp SpawnSpec
			if err = json.Unmarshal(raw, &sp); err != nil {
				return nil, err
			}
			if key == "boss" {
				for _, row := range c.st.Spawns {
					if row.EnemyID == id {
						sp.BossWave = row.WaveIndex + 1
						break
					}
				}
			}
			sp.BranchPhase = a.phase
			for i := 0; i < a.Count; i++ {
				sp.Time = a.PreDelay + float64(i)*a.Interval
				out[key] = append(out[key], sp)
			}
		}
	}
	return out, nil
}

func bossStart(sp SpawnSpec, fallback [2]float64) [2]float64 {
	for _, l := range sp.Legs {
		if len(l.Points) > 0 {
			return l.Points[0]
		}
	}
	return fallback
}

func switchBossRoute(e *enemy, sp SpawnSpec) {
	releaseEnemyBlock(e)
	setRoute(e, [][2]float64{bossStart(sp, e.position)})
	if len(sp.Legs) > 0 {
		e.spec.Legs = sp.Legs
	}
}

func (c *simCtx) spawnBossUnit(sp SpawnSpec, pos [2]float64) *enemy {
	if len(sp.Legs) == 0 {
		sp.Legs = []LegSpec{{Kind: "static", Points: [][2]float64{pos}}}
	}
	index := c.nextEnemyIndex
	c.nextEnemyIndex++
	child := newEnemy(sp, index, bossStart(sp, pos), c)
	*c.enemies = append(*c.enemies, child)
	return child
}

func (c *simCtx) summonBranch(e *enemy, key string, t float64) {
	c.summonBranchPhase(e, key, 0, t)
}

func (c *simCtx) summonBranchPhase(e *enemy, key string, cast int, t float64) {
	templates := e.spec.BossBranches[key]
	if len(templates) == 0 {
		return
	}
	phase := cast % max(1, templates[len(templates)-1].BranchPhase+1)
	for _, sp := range templates {
		if sp.BranchPhase != phase {
			continue
		}
		if sp.Time <= 0 {
			c.spawnBossUnit(sp, e.position)
		} else {
			sp.Time += t
			c.pendingBranch = append(c.pendingBranch, sp)
		}
	}
}

func (c *simCtx) releaseBossWave(t float64) {
	if c.bossReleased {
		return
	}
	c.bossRelease = t
	c.bossReleased = true
}
func (c *simCtx) addLife(value int) {
	if c.life != nil {
		*c.life += value
	} else if c.verdict != nil {
		c.verdict.Life += value
	}
}

// These waits also exclude the boss from opposing selectors. Keep unrelated
// stealth and camouflage flags intact when the wait ends.
func setBossImmunity(e *enemy, on bool) {
	e.invincible = on
	if on {
		e.targetFree |= tfInvincible
	} else {
		e.targetFree &^= tfInvincible
	}
}

// Explicit-path builds may have no stage code. Recognize boss stages from
// their actual spawn rows in that case.
func stageHasBoss(st *Stage, ids ...string) bool {
	if st.LevelID != "" || st.Code != "" {
		return false
	}
	for i := range st.Spawns {
		for _, id := range ids {
			if st.Spawns[i].EnemyID == id {
				return true
			}
		}
	}
	return false
}
