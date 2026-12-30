package main

import "strings"

// Identify actual escorts at spawn. A disguised spy still participates in
// blocking and must become selectable once its disguise is broken.
func isCivilianID(id string) bool {
	switch id {
	case act55EnemyUpeopl, "enemy_3004_speople", "enemy_5061_yrpeop":
		return true
	}
	return strings.HasPrefix(id, "enemy_1313_wdfmr") || strings.HasPrefix(id, "enemy_1114_ursciv")
}

// Include chapter-specific friendly targets that are not civilian escorts.
func friendlyNeutralSpawn(id string) bool {
	base, _ := act53BaseKind(id)
	return isCivilianID(id) || isAct3MainMobMcreep(id) || base == "enemy_10232_aglina" ||
		strings.HasPrefix(id, reunionCh8Ftrtal) || strings.HasPrefix(id, act1MainMobLramiy)
}

// The world list is append-only. Keep stable enemy identities and ordering
// for operator skills that enumerate targets without calling pickTargets.
// Movement, stage mechanics and enemy attacks always see the full list.
type operatorTargets struct {
	scanned  int
	filtered []*enemy
}

func (s *operatorTargets) list(all []*enemy) []*enemy {
	for i := s.scanned; i < len(all); i++ {
		if all[i] != nil && all[i].civilian {
			if s.filtered == nil {
				s.filtered = make([]*enemy, i, len(all))
				copy(s.filtered, all[:i])
			}
		} else if s.filtered != nil {
			s.filtered = append(s.filtered, all[i])
		}
	}
	s.scanned = len(all)
	if s.filtered == nil {
		return all
	}
	return s.filtered
}

func (c *simCtx) operatorEnemies() []*enemy {
	if c == nil || c.enemies == nil {
		return nil
	}
	all := c.targets.list(*c.enemies)
	if c.absentSnake != nil {
		for i, e := range all {
			if e == c.absentSnake {
				return append(all[:i:i], all[i+1:]...)
			}
		}
	}
	return all
}
