package main

import (
	"encoding/json"
	"errors"
	"strings"
)

// ErrPureLowRaritySquad is returned when a solve request contains only 1★–3★
// operators and no support operator (P2-3 anti-self-imposed-restriction guard).
var ErrPureLowRaritySquad = errors.New("已拦截纯三星及以下自限编队：请至少编入 1 名四星及以上核心干员，或选择 1 名助战干员后再开始解算")

// checkPureLowRarityGuard rejects pure 1★–3★ squads with no support operator,
// while permitting low-rarity squads paired with any 4★+ operator or a support.
func checkPureLowRarityGuard(ops []string, support string, chars map[string]json.RawMessage) error {
	if strings.TrimSpace(support) != "" || len(ops) == 0 || len(chars) == 0 {
		return nil
	}
	resolved := 0
	for _, op := range ops {
		name := strings.TrimSpace(op)
		if name == "" {
			continue
		}
		cid := name
		if _, direct := chars[cid]; !direct {
			var ok bool
			cid, ok = byNameCharID(name)
			if !ok {
				continue
			}
		}
		raw, ok := chars[cid]
		if !ok {
			continue
		}
		var meta matcherCharMeta
		if err := json.Unmarshal(raw, &meta); err != nil {
			continue
		}
		resolved++
		if meta.rarityStars() >= 4 {
			return nil
		}
	}
	if resolved == 0 {
		return nil
	}
	return ErrPureLowRaritySquad
}
