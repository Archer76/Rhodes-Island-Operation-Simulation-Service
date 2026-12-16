package main

// mech_summon_form.go: Self-contained runtime & data consumers for two related
// entity/state mechanism families:
//   1. summon_entity: tokenKey / token blackboard resolution, deploy/despawn
//      lifecycle, HP/ATK/DEF/RES/block/range/cost/slot/limit interactions,
//      finite-lifespan expiry, tactician auto-revive, and token fusion upgrades.
//   2. form_switch: <替身> Dollkeeper substitution (fatal-damage intercept &
//      timed return), toggleable stance/form switching (状态和初始状态间切换),
//      and second-and-subsequent skill activation variants (第二次及以后使用 /
//      bracketed [tag].key blackboards).
//
// ============================================================================
// WIRING HOOK INSTRUCTIONS (for final integration into sim.go / skill.go /
// mechanism_semantics.go — kept strictly out of existing files during parallel
// swarm authoring):
//
// 1. sim.go (`type operator struct`):
//      summonPool *MechSummonPool
//      formState  *MechFormState
//
// 2. sim.go (operator deploy initialization in `runSim`):
//      pool, form, err := ParseOperatorSummonFormFromSpec(op.spec)
//      if err != nil { return nil, err }
//      op.summonPool, op.formState = pool, form
//
// 3. entity_framework.go (`processEntityDeploys`, before `deployGenericEntity`):
//      if owner.summonPool != nil {
//          if _, err := owner.summonPool.TryDeploy(ctx, owner, req, nil); err != nil {
//              return queue, err
//          }
//          continue
//      }
//
// 4. sim.go (battle loop stage 5.6 alongside `operatorTickers`):
//      for _, op := range ops {
//          if op == nil || !op.alive() { continue }
//          if op.summonPool != nil {
//              if err := op.summonPool.Tick(edCtx, op, dt, t); err != nil { return nil, err }
//          }
//          if op.formState != nil {
//              op.formState.Tick(op, dt, t, verdict)
//          }
//      }
//
// 5. sim.go (`operator.hurtWithMeta`, before `o.hp = math.Max(0, o.hp-dealt)`):
//      if o.formState != nil && o.formState.TryInterceptFatalDamage(o, dealt, simT, simVerdict) {
//          return
//      }
//
// 6. sim.go (`operator.takeWithMeta`, incoming damage reduction):
//      if o.formState != nil {
//          amount = o.formState.ModifyIncomingDamage(amount, dmgType)
//      }
//
// 7. skill.go (`activate` & `deactivate`):
//      // In activate(), right after `op.spCharges++`:
//      if op.formState != nil { op.formState.OnSkillActivate(op, t, verdict) }
//      // In deactivate(), before `op.hp = math.Min(op.hp, op.spec.MaxHP)`:
//      if op.formState != nil { op.formState.OnSkillDeactivate(op, 0, nil) }
//
// 8. skill.go & sim.go (stat / block / damage-type queries):
//      - maxHP():      if o.formState != nil { base = o.formState.ModifyMaxHP(o, base) }
//      - atk():        if o.formState != nil { res  = o.formState.ModifyATK(o, res) }
//      - defense():    if o.formState != nil { res  = o.formState.ModifyDEF(o, res) }
//      - res():        if o.formState != nil { base = o.formState.ModifyRES(o, base) }
//      - interval():   if o.formState != nil { extraAspd += o.formState.ExtraASPD() }
//      - damageType(): if o.formState != nil { if dt, ok := o.formState.OverrideDamageType(); ok { return dt } }
//      - maxTarget():  if o.formState != nil && o.formState.AttacksAllBlocked() && len(o.blocking) > 1 { return len(o.blocking) }
//      - blockCap():   if o.formState != nil { cap = o.formState.ModifyBlockCount(cap) }
//
// 9. entity_framework.go (`operator.runExitCleanup`):
//      if o.summonPool != nil { o.summonPool.OnOwnerExit(t, verdict) }
//
// 10. mechanism_gaps.go / mechanism_semantics.go (gap filtering):
//      gaps = FilterSummonFormConsumedGaps(gaps, SummonFormGapCapabilities{Summon: summonCfg, Form: formCfg})
// ============================================================================

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"rios-sim/mechanisms"
)

const (
	mechSummonCustomSourceKey = "mech_summon_pool"
	mechFormCustomSourceKey   = "mech_form_switch"
)

// ============================================================================
// PART 1: summon_entity (召唤物 / 装置实体部署与生命周期)
// ============================================================================

// MechTokenResolved holds exact attributes interpolated from character_table.json
// for a token_* or trap_* entity at (Elite, Level).
type MechTokenResolved struct {
	TokenKey        string  `json:"token_key"`
	Name            string  `json:"name"`
	Position        string  `json:"position"`          // "MELEE", "RANGED", "ALL", or ""
	SubProfessionID string  `json:"sub_profession_id"` // e.g. "notchar1", "notchar2", "trap"
	RangeID         string  `json:"range_id,omitempty"`
	DamageType      string  `json:"damage_type"` // "PHYSICAL" or "MAGIC"
	Elite           int     `json:"elite"`
	Level           int     `json:"level"`
	MaxHP           float64 `json:"max_hp"`
	ATK             float64 `json:"atk"`
	DEF             float64 `json:"def"`
	RES             float64 `json:"res"`
	BaseAttackTime  float64 `json:"base_attack_time"`
	ASPD            float64 `json:"aspd"`
	AttackInterval  float64 `json:"attack_interval"`
	BlockCnt        int     `json:"block_cnt"`
	Cost            int     `json:"cost"`
	MaxDeployCount  int     `json:"max_deploy_count"`
	RespawnTime     float64 `json:"respawn_time"`
	TauntLevel      int     `json:"taunt_level"`
	MassLevel       int     `json:"mass_level"`
	BaseForceLevel  int     `json:"base_force_level"`
}

// ResolveMechTokenRecord loads a token_* or trap_* record from character_table.json
// and interpolates its exact stats at (elite, level) using the same keyframe
// banker's-rounding rules as OperatorStatsFor / interpolateTokenCharStats.
func ResolveMechTokenRecord(tokenKey string, elite, level int) (MechTokenResolved, error) {
	if strings.TrimSpace(tokenKey) == "" {
		return MechTokenResolved{}, fmt.Errorf("mech summon: empty tokenKey")
	}
	records, err := loadExcelTableRecords("character_table")
	if err != nil {
		return MechTokenResolved{}, fmt.Errorf("mech summon: load character_table: %w", err)
	}
	raw, ok := records[tokenKey]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return MechTokenResolved{}, fmt.Errorf("mech summon: token %q not found in character_table", tokenKey)
	}
	return ResolveMechTokenRaw(tokenKey, raw, elite, level)
}

// ResolveMechTokenRaw parses and interpolates a single raw character_table JSON entry.
func ResolveMechTokenRaw(tokenKey string, raw json.RawMessage, elite, level int) (MechTokenResolved, error) {
	if len(raw) == 0 {
		return MechTokenResolved{}, fmt.Errorf("mech summon: empty raw token record for %q", tokenKey)
	}
	var char struct {
		Name            string `json:"name"`
		Description     string `json:"description"`
		Position        string `json:"position"`
		SubProfessionID string `json:"subProfessionId"`
		Phases          []struct {
			MaxLevel  int               `json:"maxLevel"`
			RangeID   string            `json:"rangeId"`
			KeyFrames []json.RawMessage `json:"attributesKeyFrames"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &char); err != nil {
		return MechTokenResolved{}, fmt.Errorf("mech summon: unmarshal %q: %w", tokenKey, err)
	}
	if len(char.Phases) == 0 {
		return MechTokenResolved{}, fmt.Errorf("mech summon: %q has no phases", tokenKey)
	}
	if elite < 0 {
		elite = 0
	}
	if elite >= len(char.Phases) {
		elite = len(char.Phases) - 1
	}
	ph := char.Phases[elite]
	if level < 1 {
		level = 1
	}
	if ph.MaxLevel > 0 && level > ph.MaxLevel {
		level = ph.MaxLevel
	}
	attrs := interpolateKeyframes(parseFrames(ph.KeyFrames), float64(level), "round")
	if len(attrs) == 0 {
		return MechTokenResolved{}, fmt.Errorf("mech summon: %q produced empty attributes at E%d L%d", tokenKey, elite, level)
	}

	hp, _ := toFloat(attrs["maxHp"])
	atk, _ := toFloat(attrs["atk"])
	def, _ := toFloat(attrs["def"])
	res, _ := toFloat(attrs["magicResistance"])
	bat, _ := toFloat(attrs["baseAttackTime"])
	aspd, _ := toFloat(attrs["attackSpeed"])
	if aspd <= 0 {
		aspd = 100
	}
	interval := bat
	if bat > 0 {
		interval = bat * (100.0 / math.Max(aspdMin, aspd))
	}
	blk, _ := toFloat(attrs["blockCnt"])
	cost, _ := toFloat(attrs["cost"])
	maxDeploy, _ := toFloat(attrs["maxDeployCount"])
	respawn, _ := toFloat(attrs["respawnTime"])
	taunt, _ := toFloat(attrs["tauntLevel"])
	mass, _ := toFloat(attrs["massLevel"])
	baseForce, _ := toFloat(attrs["baseForceLevel"])

	dmgType := "PHYSICAL"
	cleanDesc := mechanismText(char.Description)
	if strings.Contains(cleanDesc, "法术伤害") || strings.Contains(cleanDesc, "造成法术") {
		dmgType = "MAGIC"
	}

	name := char.Name
	if name == "" {
		name = tokenKey
	}

	return MechTokenResolved{
		TokenKey:        tokenKey,
		Name:            name,
		Position:        char.Position,
		SubProfessionID: char.SubProfessionID,
		RangeID:         ph.RangeID,
		DamageType:      dmgType,
		Elite:           elite,
		Level:           level,
		MaxHP:           hp,
		ATK:             atk,
		DEF:             def,
		RES:             res,
		BaseAttackTime:  bat,
		ASPD:            aspd,
		AttackInterval:  interval,
		BlockCnt:        int(blk),
		Cost:            int(cost),
		MaxDeployCount:  int(maxDeploy),
		RespawnTime:     respawn,
		TauntLevel:      int(taunt),
		MassLevel:       int(mass),
		BaseForceLevel:  int(baseForce),
	}, nil
}

// MechSummonStatMods modifies a token's resolved base stats (additive/multiplicative
// buffs from owner talents/skills or owner stat inheritance).
type MechSummonStatMods struct {
	MaxHPPct      float64 `json:"max_hp_pct,omitempty"`
	MaxHPFlat     float64 `json:"max_hp_flat,omitempty"`
	ATKPct        float64 `json:"atk_pct,omitempty"`
	ATKFlat       float64 `json:"atk_flat,omitempty"`
	DEFPct        float64 `json:"def_pct,omitempty"`
	DEFFlat       float64 `json:"def_flat,omitempty"`
	RESFlat       float64 `json:"res_flat,omitempty"`
	BlockDelta    int     `json:"block_delta,omitempty"`
	ASPDDelta     float64 `json:"aspd_delta,omitempty"`
	OwnerHPRatio  float64 `json:"owner_hp_ratio,omitempty"`
	OwnerATKRatio float64 `json:"owner_atk_ratio,omitempty"`
	OwnerDEFRatio float64 `json:"owner_def_ratio,omitempty"`
	OwnerRESRatio float64 `json:"owner_res_ratio,omitempty"`
}

// MechSummonBlackboard stores parsed token-related blackboard parameters along
// with the exact list of keys consumed (for zero-approximation gap claiming).
type MechSummonBlackboard struct {
	MaxStock          int                `json:"max_stock,omitempty"`
	InitialStock      int                `json:"initial_stock,omitempty"`
	MaxOnField        int                `json:"max_on_field,omitempty"`
	SkillStockAdd     int                `json:"skill_stock_add,omitempty"`
	CostDelta         int                `json:"cost_delta,omitempty"`
	HasCostOverride   bool               `json:"has_cost_override,omitempty"`
	CostOverride      int                `json:"cost_override,omitempty"`
	Lifespan          float64            `json:"lifespan,omitempty"`
	RespawnTime       float64            `json:"respawn_time,omitempty"`
	AutoReviveSec     float64            `json:"auto_revive_sec,omitempty"`
	StatMods          MechSummonStatMods `json:"stat_mods,omitempty"`
	ConsumedKeys      []string           `json:"consumed_keys,omitempty"`
}

// ParseSummonBlackboard extracts recognized token blackboard parameters and records
// every consumed key explicitly.
func ParseSummonBlackboard(bb map[string]any) MechSummonBlackboard {
	var out MechSummonBlackboard
	if len(bb) == 0 {
		return out
	}
	consumed := map[string]bool{}
	for _, key := range mechanisms.Keys(bb) {
		val, ok := toFloat(bb[key])
		if !ok {
			continue
		}
		plain := strings.TrimPrefix(key, "$")
		tail := plain
		if idx := strings.LastIndex(tail, "@"); idx >= 0 {
			tail = tail[idx+1:]
		}
		switch tail {
		case "max_token_cnt", "token_max_cnt":
			out.MaxStock = int(math.RoundToEven(val))
			consumed[key] = true
		case "token_cnt", "init_token_cnt":
			out.InitialStock = int(math.RoundToEven(val))
			consumed[key] = true
		case "token_max_deploy_cnt", "token_deploy_cnt", "max_token_deploy_cnt":
			out.MaxOnField = int(math.RoundToEven(val))
			consumed[key] = true
		case "skill_token_cnt_add", "token_cnt_add":
			out.SkillStockAdd = int(math.RoundToEven(val))
			consumed[key] = true
		case "token_cost":
			out.HasCostOverride = true
			out.CostOverride = int(math.RoundToEven(val))
			consumed[key] = true
		case "token_cost_delta":
			out.CostDelta = int(math.RoundToEven(val))
			consumed[key] = true
		case "token_duration", "token_life_time", "token_lifetime":
			if val > 0 {
				out.Lifespan = val
			}
			consumed[key] = true
		case "token_respawn_time":
			if val >= 0 {
				out.RespawnTime = val
			}
			consumed[key] = true
		case "token_atk":
			out.StatMods.ATKPct = val
			consumed[key] = true
		case "token_def":
			out.StatMods.DEFPct = val
			consumed[key] = true
		case "token_max_hp":
			out.StatMods.MaxHPPct = val
			consumed[key] = true
		case "token_block_cnt":
			out.StatMods.BlockDelta = int(math.RoundToEven(val))
			consumed[key] = true
		}
	}
	if out.InitialStock == 0 && out.MaxStock > 0 {
		out.InitialStock = out.MaxStock
	}
	if out.MaxStock == 0 && out.InitialStock > 0 {
		out.MaxStock = out.InitialStock
	}
	for k := range consumed {
		out.ConsumedKeys = append(out.ConsumedKeys, k)
	}
	sort.Strings(out.ConsumedKeys)
	return out
}

// MechSummonConfig defines the complete runtime behavior of an operator's summon pool.
type MechSummonConfig struct {
	TokenKey           string             `json:"token_key"`
	Elite              int                `json:"elite"`
	Level              int                `json:"level"`
	Resolved           *MechTokenResolved `json:"resolved,omitempty"` // optional pre-resolved record
	InitialStock       int                `json:"initial_stock"`
	MaxStock           int                `json:"max_stock"`
	InfiniteStock      bool               `json:"infinite_stock,omitempty"`
	MaxOnField         int                `json:"max_on_field"` // 0 = unlimited
	DeploySlots        int                `json:"deploy_slots"` // 0 = does not occupy squad deploy limit
	CostOverride       *int               `json:"cost_override,omitempty"`
	CostDelta          int                `json:"cost_delta,omitempty"`
	RespawnCooldown    float64            `json:"respawn_cooldown,omitempty"`
	Lifespan           float64            `json:"lifespan,omitempty"`            // > 0: auto-despawn after N sec
	AutoReviveSec      float64            `json:"auto_revive_sec,omitempty"`     // > 0: tactician-style revive on defeat
	StockRegenInterval float64            `json:"stock_regen_interval,omitempty"`
	RequiredPosition   string             `json:"required_position,omitempty"` // "MELEE", "RANGED", ""/"ALL"
	RefundStockOnRecall bool              `json:"refund_stock_on_recall,omitempty"`
	RefundCostRatio    float64            `json:"refund_cost_ratio,omitempty"`
	DismissOnOwnerExit bool               `json:"dismiss_on_owner_exit"`
	StatMods           MechSummonStatMods `json:"stat_mods,omitempty"`
	ConsumedKeys       []string           `json:"consumed_keys,omitempty"`
}

// ConsumerReady reports whether this summon config has a concrete token source
// ready to run in combat (zero-approximation gate).
func (c *MechSummonConfig) ConsumerReady() bool {
	if c == nil {
		return false
	}
	return strings.TrimSpace(c.TokenKey) != "" || c.Resolved != nil
}

// MechSummonFusionUpgrade describes upgrading a summon into a higher form
// (e.g. 融合成 / 高级形态).
type MechSummonFusionUpgrade struct {
	NameSuffix       string  `json:"name_suffix,omitempty"`
	ExtraDeploySlots int     `json:"extra_deploy_slots"`
	HPMult           float64 `json:"hp_mult"`
	ATKMult          float64 `json:"atk_mult"`
	DEFMult          float64 `json:"def_mult"`
	RESMult          float64 `json:"res_mult"`
	AtkIntervalMult  float64 `json:"atk_interval_mult"`
	BlockBonus       int     `json:"block_bonus"`
	HealToFull       bool    `json:"heal_to_full"`
	MaxFormLevel     int     `json:"max_form_level"` // default 2
}

// MechSummonInstance represents a single deployed summon entity managed by MechSummonPool.
type MechSummonInstance struct {
	ID          uint64
	TokenKey    string
	Cell        [2]int
	Direction   string
	DeployTime  float64
	ExpiresAt   float64 // <= 0 means no finite expiration
	DeploySlots int
	PaidCost    int
	FormLevel   int // 1 = base form, 2+ = fused/upgraded form
	Alive       bool
	Recalled    bool
	Unit        *operator
}

type mechPendingRevive struct {
	Cell        [2]int
	Direction   string
	DeploySlots int
	ReviveAt    float64
}

// MechSummonPool manages an operator's summon stock, deploy cooldown, field cap,
// active instances, finite-lifespan expiration, tactician revives, and fusions.
type MechSummonPool struct {
	Config          MechSummonConfig
	Resolved        MechTokenResolved
	ResolvedLoaded  bool
	Stock           int
	NextDeployAt    float64
	StockRegenTimer float64
	NextID          uint64
	Instances       []*MechSummonInstance
	PendingRevives  []mechPendingRevive
}

// NewMechSummonPool creates a summon pool runtime from config.
func NewMechSummonPool(cfg MechSummonConfig) (*MechSummonPool, error) {
	if !cfg.ConsumerReady() {
		return nil, fmt.Errorf("mech summon: config missing tokenKey and resolved record")
	}
	pool := &MechSummonPool{
		Config: cfg,
		Stock:  cfg.InitialStock,
		NextID: 1,
	}
	if cfg.Resolved != nil {
		pool.Resolved = *cfg.Resolved
		pool.ResolvedLoaded = true
	} else {
		res, err := ResolveMechTokenRecord(cfg.TokenKey, cfg.Elite, cfg.Level)
		if err != nil {
			return nil, err
		}
		pool.Resolved = res
		pool.ResolvedLoaded = true
	}
	if pool.Config.MaxOnField == 0 && pool.Resolved.MaxDeployCount > 0 {
		pool.Config.MaxOnField = pool.Resolved.MaxDeployCount
	}
	if pool.Config.RequiredPosition == "" && pool.Resolved.Position != "" {
		pool.Config.RequiredPosition = pool.Resolved.Position
	}
	if pool.Config.RespawnCooldown == 0 && pool.Resolved.RespawnTime > 0 {
		pool.Config.RespawnCooldown = pool.Resolved.RespawnTime
	}
	if pool.Config.MaxStock > 0 && pool.Stock > pool.Config.MaxStock {
		pool.Stock = pool.Config.MaxStock
	}
	return pool, nil
}

// ActiveInstances returns all currently alive summon instances in this pool.
func (p *MechSummonPool) ActiveInstances() []*MechSummonInstance {
	if p == nil {
		return nil
	}
	out := make([]*MechSummonInstance, 0, len(p.Instances))
	for _, inst := range p.Instances {
		if inst != nil && inst.Alive && inst.Unit != nil && inst.Unit.alive() {
			out = append(out, inst)
		}
	}
	return out
}

// ActiveCount returns the number of currently alive summons in this pool.
func (p *MechSummonPool) ActiveCount() int {
	return len(p.ActiveInstances())
}

// ActiveDeploySlots returns the total squad deployment slots occupied by active summons.
func (p *MechSummonPool) ActiveDeploySlots() int {
	total := 0
	for _, inst := range p.ActiveInstances() {
		total += inst.DeploySlots
	}
	return total
}

// AddStock replenishes summon stock (clamped to MaxStock when MaxStock > 0).
func (p *MechSummonPool) AddStock(delta int) {
	if p == nil || delta == 0 || p.Config.InfiniteStock {
		return
	}
	p.Stock += delta
	if p.Stock < 0 {
		p.Stock = 0
	}
	if p.Config.MaxStock > 0 && p.Stock > p.Config.MaxStock {
		p.Stock = p.Config.MaxStock
	}
}

// EffectiveDeployCost returns the DP cost to deploy one token from this pool.
func (p *MechSummonPool) EffectiveDeployCost(reqCost int) int {
	if reqCost > 0 {
		return reqCost
	}
	cost := p.Resolved.Cost
	if p.Config.CostOverride != nil {
		cost = *p.Config.CostOverride
	}
	cost += p.Config.CostDelta
	if cost < 0 {
		cost = 0
	}
	return cost
}

// BuildTokenOperatorSpec constructs a battle-ready OperatorSpec for a token entity.
func BuildTokenOperatorSpec(resolved MechTokenResolved, mods MechSummonStatMods, owner *operator, cell [2]int, direction string) (OperatorSpec, error) {
	maxHP := resolved.MaxHP*(1+mods.MaxHPPct) + mods.MaxHPFlat
	atk := resolved.ATK*(1+mods.ATKPct) + mods.ATKFlat
	def := resolved.DEF*(1+mods.DEFPct) + mods.DEFFlat
	res := resolved.RES + mods.RESFlat
	if owner != nil {
		if mods.OwnerHPRatio > 0 {
			maxHP = owner.maxHP() * mods.OwnerHPRatio
		}
		if mods.OwnerATKRatio > 0 {
			atk = owner.atk() * mods.OwnerATKRatio
		}
		if mods.OwnerDEFRatio > 0 {
			def = owner.defense() * mods.OwnerDEFRatio
		}
		if mods.OwnerRESRatio > 0 {
			res = owner.res() * mods.OwnerRESRatio
		}
	}
	if maxHP <= 0 {
		maxHP = 1
	}
	if atk < 0 {
		atk = 0
	}
	if def < 0 {
		def = 0
	}
	blockCnt := resolved.BlockCnt + mods.BlockDelta
	if blockCnt < 0 {
		blockCnt = 0
	}
	interval := resolved.AttackInterval
	if resolved.BaseAttackTime > 0 {
		aspd := resolved.ASPD
		if aspd <= 0 {
			aspd = 100
		}
		interval = resolved.BaseAttackTime * (100.0 / math.Max(aspdMin, aspd+mods.ASPDDelta))
	} else if interval > 0 && mods.ASPDDelta != 0 {
		interval *= 100.0 / math.Max(aspdMin, 100.0+mods.ASPDDelta)
	}
	dmgType := resolved.DamageType
	if dmgType == "" {
		dmgType = "PHYSICAL"
	}

	var rangeCells [][2]int
	if resolved.RangeID != "" {
		dir := direction
		if dir == "" {
			dir = "Right"
		}
		if tbl, err := LoadRangeTable(); err == nil {
			if rel, ok := tbl[resolved.RangeID]; ok {
				if fp, ferr := Footprint(rel, dir, cell[0], cell[1]); ferr == nil {
					rangeCells = make([][2]int, len(fp))
					for i, c := range fp {
						rangeCells[i] = [2]int{c[0], c[1]}
					}
				}
			}
		}
	}
	if len(rangeCells) == 0 {
		rangeCells = [][2]int{cell}
	}

	return OperatorSpec{
		CharID:         resolved.TokenKey,
		Name:           resolved.Name,
		Cell:           cell,
		MaxHP:          maxHP,
		ATK:            atk,
		DEF:            def,
		RES:            res,
		AttackInterval: interval,
		DamageType:     dmgType,
		BlockCnt:       blockCnt,
		DeployCost:     resolved.Cost,
		RedeployTime:   resolved.RespawnTime,
		Range:          rangeCells,
	}, nil
}

// TryDeploy validates all summon constraints (owner alive, cooldown, stock,
// field cap, squad deploy slots, tile position, DP cost) and spawns the token
// into the battle loop via ctx.SpawnSummon.
// Soft rule rejections (cooldown, stock, limit, cost, tile mismatch) are recorded
// on ctx.Verdict and return (nil, nil); structural errors return non-nil err.
func (p *MechSummonPool) TryDeploy(ctx *EntityDeployContext, owner *operator, req EntityDeploySpec, tileHighland *bool) (*MechSummonInstance, error) {
	if p == nil || ctx == nil {
		return nil, fmt.Errorf("mech summon: nil pool or deploy context")
	}
	who := p.Resolved.Name
	if who == "" {
		who = entityDisplayName(req)
	}
	if owner == nil || !owner.alive() {
		ctx.RecordRejection(who, "归属干员未在场")
		return nil, nil
	}
	// 1. Cooldown check
	if ctx.T+1e-9 < p.NextDeployAt {
		ctx.RecordRejection(who, fmt.Sprintf("召唤物再部署冷却中（就绪时刻 %.2fs）", p.NextDeployAt))
		return nil, nil
	}
	// 2. Stock check
	if !p.Config.InfiniteStock && p.Stock <= 0 {
		ctx.RecordRejection(who, "召唤物库存不足")
		return nil, nil
	}
	// 3. Field limit check
	if p.Config.MaxOnField > 0 && p.ActiveCount() >= p.Config.MaxOnField {
		ctx.RecordRejection(who, fmt.Sprintf("召唤物场上数量已达上限（%d）", p.Config.MaxOnField))
		return nil, nil
	}
	// 4. Tile elevation check (MELEE vs RANGED)
	if tileHighland != nil {
		switch strings.ToUpper(p.Config.RequiredPosition) {
		case "MELEE":
			if *tileHighland {
				ctx.RecordRejection(who, "近战召唤物不可部署于高台")
				return nil, nil
			}
		case "RANGED":
			if !*tileHighland {
				ctx.RecordRejection(who, "远程召唤物不可部署于地面")
				return nil, nil
			}
		}
	}
	// 5. Squad deployment slot check
	slots := p.Config.DeploySlots
	if req.DeploySlots > 0 {
		slots = req.DeploySlots
	}
	if slots < 0 {
		slots = 0
	}
	if !ctx.CanOccupySlots(slots) {
		ctx.RecordRejection(who, fmt.Sprintf("部署位已满（需要 %d）", slots))
		return nil, nil
	}
	// 6. DP cost check
	cost := p.EffectiveDeployCost(req.Cost)
	if cost > 0 && !ctx.SpendCost(cost) {
		ctx.RecordCostDenied(who, cost)
		return nil, nil
	}

	var spec OperatorSpec
	if req.Template != nil {
		spec = *req.Template
		spec.Cell = req.Position
		if spec.CharID == "" {
			spec.CharID = p.Resolved.TokenKey
		}
		if spec.Name == "" {
			spec.Name = who
		}
	} else {
		var err error
		spec, err = BuildTokenOperatorSpec(p.Resolved, p.Config.StatMods, owner, req.Position, req.Direction)
		if err != nil {
			return nil, err
		}
	}
	spec.DeployCost = cost

	summon, err := ctx.SpawnSummon(owner, spec, slots, cost)
	if err != nil {
		return nil, err
	}

	inst := &MechSummonInstance{
		ID:          p.NextID,
		TokenKey:    p.Resolved.TokenKey,
		Cell:        req.Position,
		Direction:   req.Direction,
		DeployTime:  ctx.T,
		DeploySlots: slots,
		PaidCost:    cost,
		FormLevel:   1,
		Alive:       true,
		Unit:        summon,
	}
	if p.Config.Lifespan > 0 {
		inst.ExpiresAt = ctx.T + p.Config.Lifespan
	}
	p.NextID++
	if !p.Config.InfiniteStock {
		p.Stock--
	}
	if p.Config.RespawnCooldown > 0 {
		p.NextDeployAt = ctx.T + p.Config.RespawnCooldown
	}
	p.Instances = append(p.Instances, inst)

	// Hook exit cleanup so combat death or retreat syncs pool state and optional auto-revive.
	prevOnExit := summon.onExit
	summon.onExit = func(op *operator, t float64, verdict *Verdict) {
		if prevOnExit != nil {
			prevOnExit(op, t, verdict)
		}
		wasAlive := inst.Alive
		inst.Alive = false
		// Tactician-style reinforcement: if defeated by enemy (not recalled/expired)
		// and owner is still alive, schedule auto-revive at the tactical point.
		if wasAlive && !inst.Recalled && !op.retreated && p.Config.AutoReviveSec > 0 && owner.alive() {
			p.PendingRevives = append(p.PendingRevives, mechPendingRevive{
				Cell:        inst.Cell,
				Direction:   inst.Direction,
				DeploySlots: inst.DeploySlots,
				ReviveAt:    t + p.Config.AutoReviveSec,
			})
		}
	}

	ctx.RecordEvent("entity_deploy", summon.spec.Name)
	return inst, nil
}

// Despawn cleanly removes a summon instance from the field (e.g. lifespan expiry,
// manual recall, or fusion consumption).
func (p *MechSummonPool) Despawn(inst *MechSummonInstance, t float64, cost *float64, maxCost float64, verdict *Verdict, eventKind string, isRecall bool) bool {
	if p == nil || inst == nil || !inst.Alive || inst.Unit == nil {
		return false
	}
	inst.Recalled = isRecall
	inst.Alive = false
	u := inst.Unit
	u.clearBlockingTargets()
	u.retreated = true
	u.hp = 0
	if u.leftAt < 0 {
		u.leftAt = t
	}
	u.removeSummonFromOnField()
	u.runExitCleanup(t, verdict)
	if isRecall {
		if p.Config.RefundStockOnRecall {
			p.AddStock(1)
		}
		if p.Config.RefundCostRatio > 0 && cost != nil && inst.PaidCost > 0 {
			refund := math.Floor(float64(inst.PaidCost) * p.Config.RefundCostRatio)
			*cost = math.Min(maxCost, *cost+refund)
		}
	}
	if verdict != nil && eventKind != "" {
		verdict.Events = append(verdict.Events, Event{T: t, Kind: eventKind, Who: u.spec.Name})
	}
	return true
}

// Tick advances summon lifespans, periodic stock replenishment, and pending
// tactician auto-revives.
func (p *MechSummonPool) Tick(ctx *EntityDeployContext, owner *operator, dt, t float64) error {
	if p == nil || owner == nil || !owner.alive() {
		return nil
	}
	var verdict *Verdict
	var cost *float64
	maxCost := 99.0
	if ctx != nil {
		verdict = ctx.Verdict
		cost = ctx.Cost
		if ctx.Spec != nil && ctx.Spec.CostMax > 0 {
			maxCost = ctx.Spec.CostMax
		}
	}

	// 1. Sync dead units & expire finite-lifespan summons.
	for _, inst := range p.Instances {
		if inst == nil || !inst.Alive {
			continue
		}
		if inst.Unit == nil || !inst.Unit.alive() {
			inst.Alive = false
			continue
		}
		if inst.ExpiresAt > 0 && t+1e-9 >= inst.ExpiresAt {
			p.Despawn(inst, t, cost, maxCost, verdict, "entity_expire", false)
		}
	}

	// 2. Periodic stock replenishment.
	if !p.Config.InfiniteStock && p.Config.StockRegenInterval > 0 && (p.Config.MaxStock == 0 || p.Stock < p.Config.MaxStock) {
		p.StockRegenTimer += dt
		for p.StockRegenTimer+1e-9 >= p.Config.StockRegenInterval {
			p.StockRegenTimer -= p.Config.StockRegenInterval
			p.AddStock(1)
			if p.Config.MaxStock > 0 && p.Stock >= p.Config.MaxStock {
				p.StockRegenTimer = 0
				break
			}
		}
	}

	// 3. Process tactician-style auto-revives at tactical point.
	if len(p.PendingRevives) > 0 && ctx != nil {
		remaining := p.PendingRevives[:0]
		for _, rev := range p.PendingRevives {
			if t+1e-9 < rev.ReviveAt {
				remaining = append(remaining, rev)
				continue
			}
			spec, err := BuildTokenOperatorSpec(p.Resolved, p.Config.StatMods, owner, rev.Cell, rev.Direction)
			if err != nil {
				return err
			}
			summon, err := ctx.SpawnSummon(owner, spec, rev.DeploySlots, 0)
			if err != nil {
				return err
			}
			inst := &MechSummonInstance{
				ID:          p.NextID,
				TokenKey:    p.Resolved.TokenKey,
				Cell:        rev.Cell,
				Direction:   rev.Direction,
				DeployTime:  t,
				DeploySlots: rev.DeploySlots,
				FormLevel:   1,
				Alive:       true,
				Unit:        summon,
			}
			if p.Config.Lifespan > 0 {
				inst.ExpiresAt = t + p.Config.Lifespan
			}
			p.NextID++
			p.Instances = append(p.Instances, inst)
			prevOnExit := summon.onExit
			summon.onExit = func(op *operator, exitT float64, v *Verdict) {
				if prevOnExit != nil {
					prevOnExit(op, exitT, v)
				}
				wasAlive := inst.Alive
				inst.Alive = false
				if wasAlive && !inst.Recalled && !op.retreated && p.Config.AutoReviveSec > 0 && owner.alive() {
					p.PendingRevives = append(p.PendingRevives, mechPendingRevive{
						Cell:        inst.Cell,
						Direction:   inst.Direction,
						DeploySlots: inst.DeploySlots,
						ReviveAt:    exitT + p.Config.AutoReviveSec,
					})
				}
			}
			ctx.RecordEvent("entity_revive", summon.spec.Name)
		}
		p.PendingRevives = remaining
	}
	return nil
}

// Fuse upgrades target into a higher form (融合成 / 高级形态), optionally consuming
// a second active summon instance and occupying ExtraDeploySlots additional squad slots.
func (p *MechSummonPool) Fuse(ctx *EntityDeployContext, target *MechSummonInstance, consumed *MechSummonInstance, upgrade MechSummonFusionUpgrade, t float64) error {
	if p == nil || ctx == nil || target == nil || !target.Alive || target.Unit == nil || !target.Unit.alive() {
		return fmt.Errorf("mech summon fusion: target is not alive")
	}
	maxLvl := upgrade.MaxFormLevel
	if maxLvl <= 0 {
		maxLvl = 2
	}
	if target.FormLevel >= maxLvl {
		ctx.RecordRejection(target.Unit.spec.Name, "已达最高融合形态")
		return nil
	}
	// Net additional squad deploy slots needed (accounting for freed slots if consumed is despawned).
	freedSlots := 0
	if consumed != nil && consumed.Alive {
		freedSlots = consumed.DeploySlots
	}
	netExtraSlots := upgrade.ExtraDeploySlots - freedSlots
	if netExtraSlots > 0 && !ctx.CanOccupySlots(netExtraSlots) {
		ctx.RecordRejection(target.Unit.spec.Name, fmt.Sprintf("融合所需额外部署位不足（需要 %d）", netExtraSlots))
		return nil
	}
	if consumed != nil && consumed.Alive {
		p.Despawn(consumed, t, ctx.Cost, 99, ctx.Verdict, "entity_fusion_consume", false)
	}

	u := target.Unit
	target.FormLevel++
	target.DeploySlots += upgrade.ExtraDeploySlots
	u.deploySlots = target.DeploySlots
	if upgrade.HPMult > 0 {
		u.spec.MaxHP *= upgrade.HPMult
	}
	if upgrade.ATKMult > 0 {
		u.spec.ATK *= upgrade.ATKMult
	}
	if upgrade.DEFMult > 0 {
		u.spec.DEF *= upgrade.DEFMult
	}
	if upgrade.RESMult > 0 {
		u.spec.RES *= upgrade.RESMult
	}
	if upgrade.AtkIntervalMult > 0 {
		u.spec.AttackInterval *= upgrade.AtkIntervalMult
	}
	u.spec.BlockCnt += upgrade.BlockBonus
	if upgrade.NameSuffix != "" && !strings.HasSuffix(u.spec.Name, upgrade.NameSuffix) {
		u.spec.Name += upgrade.NameSuffix
	}
	if upgrade.HealToFull {
		u.hp = u.maxHP()
	}
	ctx.RecordEvent("entity_fusion", u.spec.Name)
	return nil
}

// OnOwnerExit dismisses all active summons (when DismissOnOwnerExit is true)
// and clears pending auto-revives.
func (p *MechSummonPool) OnOwnerExit(t float64, verdict *Verdict) {
	if p == nil {
		return
	}
	p.PendingRevives = nil
	if !p.Config.DismissOnOwnerExit {
		return
	}
	for _, inst := range p.Instances {
		if inst != nil && inst.Alive && inst.Unit != nil && inst.Unit.alive() {
			p.Despawn(inst, t, nil, 0, verdict, "entity_exit", false)
		}
	}
}

// ============================================================================
// PART 2: form_switch (替身 / 形态切换 / 激活次数变体)
// ============================================================================

// MechSubstituteSpec configures Dollkeeper <替身> substitution behavior
// (e.g. 贝娜 char_369_bena, 双月 char_4124_iana, 归溟幽灵鲨 char_1023_ghost2).
type MechSubstituteSpec struct {
	Duration          float64  `json:"duration"`                      // default 20s from trait blackboard
	BlockCnt          int      `json:"block_cnt"`                     // default 0 (替身阻挡数为0)
	ATKPct            float64  `json:"atk_pct,omitempty"`             // additive ATK ratio while substitute
	MaxHPPct          float64  `json:"max_hp_pct,omitempty"`          // additive MaxHP ratio while substitute
	DEFPct            float64  `json:"def_pct,omitempty"`             // additive DEF ratio while substitute
	RESDelta          float64  `json:"res_delta,omitempty"`           // additive RES while substitute
	DamageType        string   `json:"damage_type,omitempty"`         // e.g. "MAGIC" for Bena talent
	DamageResistance  float64  `json:"damage_resistance,omitempty"`   // phys+arts damage reduction (0..1)
	SwitchOnSkill     bool     `json:"switch_on_skill,omitempty"`     // true if skill triggers <替身>
	ConsumedKeys      []string `json:"consumed_keys,omitempty"`
}

// MechStanceSpec configures toggleable stance / form switching
// (e.g. 山 S2 横扫架势 skchr_f12yin_2: 状态和初始状态间切换).
type MechStanceSpec struct {
	ATKPct                 float64  `json:"atk_pct,omitempty"`
	DEFPct                 float64  `json:"def_pct,omitempty"`
	MaxHPPct               float64  `json:"max_hp_pct,omitempty"`
	ASPDDelta              float64  `json:"aspd_delta,omitempty"`
	BlockCntDelta          int      `json:"block_cnt_delta,omitempty"`
	HPRecoveryPerSecRatio  float64  `json:"hp_recovery_per_sec_ratio,omitempty"` // e.g. 0.07 for Mountain S2
	AttacksAllBlocked      bool     `json:"attacks_all_blocked,omitempty"`
	DamageType             string   `json:"damage_type,omitempty"`
	RangeID                string   `json:"range_id,omitempty"`
	ConsumedKeys           []string `json:"consumed_keys,omitempty"`
}

// MechActivationVariantSpec configures second-and-subsequent activation variants
// (e.g. 棘刺 S3 至高之术 skchr_thorns_3, 提丰 S2 冰原秩序 skchr_typhon_2).
type MechActivationVariantSpec struct {
	Threshold         int      `json:"threshold"`                    // default 2 (第二次及以后使用)
	FirstDuration     float64  `json:"first_duration,omitempty"`     // finite duration on 1st use
	VariantDuration   float64  `json:"variant_duration,omitempty"`   // < 0 means infinite
	InfiniteOnVariant bool     `json:"infinite_on_variant,omitempty"`
	BaseATKPct        float64  `json:"base_atk_pct,omitempty"`       // 1st activation ATK bonus
	VariantATKPct     float64  `json:"variant_atk_pct,omitempty"`    // 2nd+ activation ATK bonus (replaces Base)
	BaseASPD          float64  `json:"base_aspd,omitempty"`          // 1st activation ASPD bonus
	VariantASPD       float64  `json:"variant_aspd,omitempty"`       // 2nd+ activation ASPD bonus (replaces Base)
	BaseDEFPct        float64  `json:"base_def_pct,omitempty"`
	VariantDEFPct     float64  `json:"variant_def_pct,omitempty"`
	VariantAtkScale   float64  `json:"variant_atk_scale,omitempty"`
	ConsumedKeys      []string `json:"consumed_keys,omitempty"`
}

// MechFormConfig aggregates all form-switch specs active on an operator.
type MechFormConfig struct {
	Substitute *MechSubstituteSpec        `json:"substitute,omitempty"`
	Stance     *MechStanceSpec            `json:"stance,omitempty"`
	Variant    *MechActivationVariantSpec `json:"variant,omitempty"`
}

// ConsumerReady reports whether at least one concrete form_switch sub-mechanism
// is configured.
func (c *MechFormConfig) ConsumerReady() bool {
	if c == nil {
		return false
	}
	return c.Substitute != nil || c.Stance != nil || c.Variant != nil
}

// ParseSubstituteFromTraitAndTalent parses real Dollkeeper <替身> trait and talent
// descriptions + blackboards into a MechSubstituteSpec.
func ParseSubstituteFromTraitAndTalent(traitDesc string, traitBB map[string]any, talentDesc string, talentBB map[string]any) (*MechSubstituteSpec, bool) {
	cleanTrait := mechanismText(traitDesc)
	cleanTalent := mechanismText(talentDesc)
	if !strings.Contains(cleanTrait, "<替身>") && !strings.Contains(cleanTalent, "<替身>") {
		return nil, false
	}
	spec := &MechSubstituteSpec{
		Duration: 20.0,
		BlockCnt: 0,
	}
	consumed := map[string]bool{}
	if v, ok := toFloat(traitBB["duration"]); ok && v > 0 {
		spec.Duration = v
		consumed["duration"] = true
	}
	if v, ok := toFloat(traitBB["atk"]); ok {
		spec.ATKPct = v
		consumed["atk"] = true
	}
	if v, ok := toFloat(traitBB["max_hp"]); ok {
		spec.MaxHPPct = v
		consumed["max_hp"] = true
	}
	if strings.Contains(cleanTalent, "<替身>") {
		if strings.Contains(cleanTalent, "法术伤害") {
			spec.DamageType = "MAGIC"
		}
		if v, ok := toFloat(talentBB["damage_resistance"]); ok && v > 0 {
			spec.DamageResistance = v
			consumed["damage_resistance"] = true
		}
		if v, ok := toFloat(talentBB["atk"]); ok && v != 0 {
			spec.ATKPct += v
			consumed["atk"] = true
		}
		if v, ok := toFloat(talentBB["def"]); ok && v != 0 {
			spec.DEFPct += v
			consumed["def"] = true
		}
	}
	for k := range consumed {
		spec.ConsumedKeys = append(spec.ConsumedKeys, k)
	}
	sort.Strings(spec.ConsumedKeys)
	return spec, true
}

// ParseStanceFromSkill parses toggleable stance/form-switch skills
// (e.g. skchr_f12yin_2: 可以在下列状态和初始状态间切换).
func ParseStanceFromSkill(desc string, bb map[string]any, rangeID string) (*MechStanceSpec, bool) {
	clean := mechanismText(desc)
	if !strings.Contains(clean, "状态和初始状态间切换") &&
		!strings.Contains(clean, "状态与初始状态间切换") &&
		!strings.Contains(clean, "切换成") &&
		!strings.Contains(clean, "切换为") {
		return nil, false
	}
	// Do not misclassify <替身> substitution as a toggleable stance.
	if strings.Contains(clean, "<替身>") {
		return nil, false
	}
	spec := &MechStanceSpec{
		RangeID:           rangeID,
		AttacksAllBlocked: strings.Contains(clean, "同时攻击阻挡的所有敌人"),
	}
	if strings.Contains(clean, "法术伤害") {
		spec.DamageType = "MAGIC"
	}
	consumed := map[string]bool{}
	for _, key := range mechanisms.Keys(bb) {
		val, ok := toFloat(bb[key])
		if !ok {
			continue
		}
		lower := strings.ToLower(strings.TrimPrefix(key, "$"))
		switch lower {
		case "atk":
			spec.ATKPct = val
			consumed[key] = true
		case "def":
			spec.DEFPct = val
			consumed[key] = true
		case "max_hp":
			spec.MaxHPPct = val
			consumed[key] = true
		case "attack_speed":
			spec.ASPDDelta = val
			consumed[key] = true
		case "block_cnt":
			spec.BlockCntDelta = int(math.RoundToEven(val))
			consumed[key] = true
		case "hp_recovery_per_sec_by_max_hp_ratio":
			spec.HPRecoveryPerSecRatio = val
			consumed[key] = true
		}
	}
	for k := range consumed {
		spec.ConsumedKeys = append(spec.ConsumedKeys, k)
	}
	sort.Strings(spec.ConsumedKeys)
	return spec, true
}

// ParseActivationVariantsFromSkill parses 第二次及以后使用 and bracketed
// variant blackboards (e.g. thorns_s_3[b].atk, thorns_s_3[b].attack_speed,
// thorns_s_3[b].duration, first_duration).
func ParseActivationVariantsFromSkill(desc string, bb map[string]any, baseDuration float64) (*MechActivationVariantSpec, bool) {
	clean := mechanismText(desc)
	hasSecondUse := strings.Contains(clean, "第二次及以后使用")
	hasBracketVariant := false
	for _, key := range mechanisms.Keys(bb) {
		plain := strings.TrimPrefix(key, "$")
		if strings.Contains(plain, "[") && strings.Contains(plain, "].") {
			hasBracketVariant = true
			break
		}
	}
	if !hasSecondUse && !hasBracketVariant {
		return nil, false
	}

	spec := &MechActivationVariantSpec{
		Threshold:         2,
		FirstDuration:     baseDuration,
		InfiniteOnVariant: hasSecondUse && strings.Contains(clean, "持续时间无限"),
	}
	consumed := map[string]bool{}
	if v, ok := toFloat(bb["atk"]); ok {
		spec.BaseATKPct = v
	}
	if v, ok := toFloat(bb["attack_speed"]); ok {
		spec.BaseASPD = v
	}
	if v, ok := toFloat(bb["def"]); ok {
		spec.BaseDEFPct = v
	}
	if v, ok := toFloat(bb["first_duration"]); ok && v > 0 {
		spec.FirstDuration = v
		consumed["first_duration"] = true
	}

	for _, key := range mechanisms.Keys(bb) {
		plain := strings.TrimPrefix(key, "$")
		dot := strings.Index(plain, "].")
		if !strings.Contains(plain, "[") || dot < 0 {
			continue
		}
		field := strings.ToLower(plain[dot+2:])
		val, ok := toFloat(bb[key])
		if !ok {
			continue
		}
		switch field {
		case "atk":
			spec.VariantATKPct = val
			consumed[key] = true
		case "attack_speed":
			spec.VariantASPD = val
			consumed[key] = true
		case "def":
			spec.VariantDEFPct = val
			consumed[key] = true
		case "duration":
			spec.VariantDuration = val
			if val < 0 {
				spec.InfiniteOnVariant = true
			}
			consumed[key] = true
		case "atk_scale":
			spec.VariantAtkScale = val
			consumed[key] = true
		}
	}
	for k := range consumed {
		spec.ConsumedKeys = append(spec.ConsumedKeys, k)
	}
	sort.Strings(spec.ConsumedKeys)
	return spec, true
}

// MechFormState holds the live per-operator form_switch runtime state.
type MechFormState struct {
	Config MechFormConfig

	// <替身> substitution runtime
	IsSubstitute        bool
	SubstituteRemaining float64
	SubstituteSwitches  int

	// Toggleable stance runtime
	StanceActive      bool
	StanceToggleCount int

	// Activation-count variant runtime
	ActivationCount int
	VariantActive   bool
}

// NewMechFormState creates a form-switch runtime state for an operator.
func NewMechFormState(cfg MechFormConfig) *MechFormState {
	return &MechFormState{Config: cfg}
}

// TryInterceptFatalDamage intercepts lethal damage for Dollkeeper <替身> operators.
// If currently in main form, prevents death, switches to <替身>, clears blocked
// targets, restores substitute HP, and starts the return countdown.
// If already in <替身>, returns false so the substitute dies and the operator retreats.
func (f *MechFormState) TryInterceptFatalDamage(op *operator, dealt, t float64, verdict *Verdict) bool {
	if f == nil || op == nil || f.Config.Substitute == nil {
		return false
	}
	if op.hp-dealt > 0 {
		return false
	}
	if f.IsSubstitute {
		// Substitute taking fatal damage causes actual retreat.
		return false
	}
	return f.enterSubstitute(op, t, verdict)
}

// ForceSwitchToSubstitute immediately transitions the operator into <替身> form
// (e.g. Iana's holographic phantom trigger or skill-triggered substitution).
func (f *MechFormState) ForceSwitchToSubstitute(op *operator, t float64, verdict *Verdict) bool {
	if f == nil || op == nil || f.Config.Substitute == nil || f.IsSubstitute || !op.alive() {
		return false
	}
	return f.enterSubstitute(op, t, verdict)
}

func (f *MechFormState) enterSubstitute(op *operator, t float64, verdict *Verdict) bool {
	sub := f.Config.Substitute
	if op.skillActive {
		deactivate(op)
	}
	f.IsSubstitute = true
	f.SubstituteRemaining = sub.Duration
	if f.SubstituteRemaining <= 0 {
		f.SubstituteRemaining = 20.0
	}
	f.SubstituteSwitches++
	if sub.BlockCnt <= 0 {
		op.clearBlockingTargets()
	}
	// Substitute enters with full substitute max HP.
	subMaxHP := f.ModifyMaxHP(op, op.spec.MaxHP)
	op.hp = subMaxHP
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{T: t, Kind: "form_switch_substitute", Who: op.spec.Name})
	}
	return true
}

// SwitchBackToMain transitions from <替身> back to the main body with full HP.
func (f *MechFormState) SwitchBackToMain(op *operator, t float64, verdict *Verdict) bool {
	if f == nil || op == nil || !f.IsSubstitute {
		return false
	}
	f.IsSubstitute = false
	f.SubstituteRemaining = 0
	op.hp = op.maxHP()
	if verdict != nil {
		verdict.Events = append(verdict.Events, Event{T: t, Kind: "form_switch_main", Who: op.spec.Name})
	}
	return true
}

// ToggleStance switches between initial state and alternate form (状态和初始状态间切换).
func (f *MechFormState) ToggleStance(op *operator, t float64, verdict *Verdict) bool {
	if f == nil || op == nil || f.Config.Stance == nil || !op.alive() {
		return false
	}
	st := f.Config.Stance
	f.StanceToggleCount++
	if !f.StanceActive {
		f.StanceActive = true
		op.skillActive = true
		op.skillTimer = math.Inf(1)
		if st.MaxHPPct > 0 {
			bonus := op.spec.MaxHP * st.MaxHPPct
			op.hp = math.Min(f.ModifyMaxHP(op, op.spec.MaxHP), op.hp+bonus)
		}
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "form_switch_enter", Who: op.spec.Name})
		}
	} else {
		f.StanceActive = false
		op.skillActive = false
		op.skillTimer = 0
		op.hp = math.Min(op.hp, op.spec.MaxHP)
		// Trim excess blocked enemies if leaving stance lowers block count.
		if st.BlockCntDelta > 0 && len(op.blocking) > op.spec.BlockCnt {
			for i := op.spec.BlockCnt; i < len(op.blocking); i++ {
				if e := op.blocking[i]; e != nil && e.blockedBy == op {
					e.blockedBy = nil
				}
			}
			op.blocking = op.blocking[:op.spec.BlockCnt]
		}
		if verdict != nil {
			verdict.Events = append(verdict.Events, Event{T: t, Kind: "form_switch_exit", Who: op.spec.Name})
		}
	}
	return true
}

// OnSkillActivate handles skill activation for stance toggles, skill-triggered
// <替身> switches, and second-and-subsequent activation variants.
func (f *MechFormState) OnSkillActivate(op *operator, t float64, verdict *Verdict) {
	if f == nil || op == nil || !op.alive() {
		return
	}
	f.ActivationCount++
	if f.Config.Substitute != nil && f.Config.Substitute.SwitchOnSkill && !f.IsSubstitute {
		f.ForceSwitchToSubstitute(op, t, verdict)
		return
	}
	if f.Config.Stance != nil {
		f.ToggleStance(op, t, verdict)
		return
	}
	if v := f.Config.Variant; v != nil {
		threshold := v.Threshold
		if threshold <= 0 {
			threshold = 2
		}
		if f.ActivationCount < threshold {
			f.VariantActive = false
			if v.FirstDuration > 0 && !math.IsInf(op.skillTimer, 1) {
				op.skillTimer = v.FirstDuration
			}
		} else {
			f.VariantActive = true
			if v.InfiniteOnVariant || v.VariantDuration < 0 {
				op.skillTimer = math.Inf(1)
			} else if v.VariantDuration > 0 {
				op.skillTimer = v.VariantDuration
			}
			if verdict != nil {
				verdict.Events = append(verdict.Events, Event{T: t, Kind: "form_variant_activate", Who: op.spec.Name})
			}
		}
	}
}

// OnSkillDeactivate resets active variant/stance state when a skill ends.
func (f *MechFormState) OnSkillDeactivate(op *operator, t float64, verdict *Verdict) {
	if f == nil || op == nil {
		return
	}
	f.VariantActive = false
	if f.StanceActive {
		f.ToggleStance(op, t, verdict)
	}
}

// Tick advances substitute return timer and stance per-second HP regeneration.
func (f *MechFormState) Tick(op *operator, dt, t float64, verdict *Verdict) {
	if f == nil || op == nil || !op.alive() {
		return
	}
	if f.IsSubstitute {
		f.SubstituteRemaining -= dt
		if f.SubstituteRemaining <= 1e-9 {
			f.SwitchBackToMain(op, t, verdict)
		}
	}
	if f.StanceActive && f.Config.Stance != nil && f.Config.Stance.HPRecoveryPerSecRatio > 0 {
		capHP := f.ModifyMaxHP(op, op.spec.MaxHP)
		healAmt := capHP * f.Config.Stance.HPRecoveryPerSecRatio * dt
		if healAmt > 0 && op.hp < capHP {
			op.hp = math.Min(capHP, op.hp+healAmt)
		}
	}
}

// ---- Stat & combat query modifiers for MechFormState ----

func (f *MechFormState) ModifyMaxHP(op *operator, cur float64) float64 {
	if f == nil || op == nil {
		return cur
	}
	if f.IsSubstitute && f.Config.Substitute != nil && f.Config.Substitute.MaxHPPct != 0 {
		cur += op.spec.MaxHP * f.Config.Substitute.MaxHPPct
	}
	if f.StanceActive && f.Config.Stance != nil && f.Config.Stance.MaxHPPct != 0 && (op.profile() == nil || op.profile().MaxHP == nil) {
		cur += op.spec.MaxHP * f.Config.Stance.MaxHPPct
	}
	return math.Max(1, cur)
}

func (f *MechFormState) ModifyATK(op *operator, cur float64) float64 {
	if f == nil || op == nil {
		return cur
	}
	if f.IsSubstitute && f.Config.Substitute != nil && f.Config.Substitute.ATKPct != 0 {
		cur += op.spec.ATK * f.Config.Substitute.ATKPct
	}
	if f.StanceActive && f.Config.Stance != nil && f.Config.Stance.ATKPct != 0 && op.profile() == nil {
		cur += op.spec.ATK * f.Config.Stance.ATKPct
	}
	if f.VariantActive && f.Config.Variant != nil && f.Config.Variant.VariantATKPct != f.Config.Variant.BaseATKPct {
		// Replace the 1st-use ATK bonus already baked into Profile with the 2nd+ variant delta.
		delta := f.Config.Variant.VariantATKPct - f.Config.Variant.BaseATKPct
		cur += op.spec.ATK * delta
	}
	return math.Max(0, cur)
}

func (f *MechFormState) ModifyDEF(op *operator, cur float64) float64 {
	if f == nil || op == nil {
		return cur
	}
	if f.IsSubstitute && f.Config.Substitute != nil && f.Config.Substitute.DEFPct != 0 {
		cur += op.spec.DEF * f.Config.Substitute.DEFPct
	}
	if f.StanceActive && f.Config.Stance != nil && f.Config.Stance.DEFPct != 0 && op.profile() == nil {
		cur += op.spec.DEF * f.Config.Stance.DEFPct
	}
	if f.VariantActive && f.Config.Variant != nil && f.Config.Variant.VariantDEFPct != f.Config.Variant.BaseDEFPct {
		delta := f.Config.Variant.VariantDEFPct - f.Config.Variant.BaseDEFPct
		cur += op.spec.DEF * delta
	}
	return math.Max(0, cur)
}

func (f *MechFormState) ModifyRES(op *operator, cur float64) float64 {
	if f == nil || op == nil {
		return cur
	}
	if f.IsSubstitute && f.Config.Substitute != nil && f.Config.Substitute.RESDelta != 0 {
		cur += f.Config.Substitute.RESDelta
	}
	return cur
}

func (f *MechFormState) ExtraASPD() float64 {
	return f.ExtraASPDFor(nil)
}

func (f *MechFormState) ExtraASPDFor(op *operator) float64 {
	if f == nil {
		return 0
	}
	var delta float64
	if f.StanceActive && f.Config.Stance != nil && (op == nil || op.profile() == nil) {
		delta += f.Config.Stance.ASPDDelta
	}
	if f.VariantActive && f.Config.Variant != nil && f.Config.Variant.VariantASPD != f.Config.Variant.BaseASPD {
		delta += f.Config.Variant.VariantASPD - f.Config.Variant.BaseASPD
	}
	return delta
}

func (f *MechFormState) ModifyBlockCount(cur int) int {
	if f == nil {
		return cur
	}
	if f.IsSubstitute && f.Config.Substitute != nil {
		return f.Config.Substitute.BlockCnt
	}
	if f.StanceActive && f.Config.Stance != nil {
		out := cur + f.Config.Stance.BlockCntDelta
		if out < 0 {
			out = 0
		}
		return out
	}
	return cur
}

func (f *MechFormState) OverrideDamageType() (string, bool) {
	if f == nil {
		return "", false
	}
	if f.IsSubstitute && f.Config.Substitute != nil && f.Config.Substitute.DamageType != "" {
		return f.Config.Substitute.DamageType, true
	}
	if f.StanceActive && f.Config.Stance != nil && f.Config.Stance.DamageType != "" {
		return f.Config.Stance.DamageType, true
	}
	return "", false
}

func (f *MechFormState) AttacksAllBlocked() bool {
	return f != nil && f.StanceActive && f.Config.Stance != nil && f.Config.Stance.AttacksAllBlocked
}

// ModifyIncomingDamage applies substitute physical/arts damage resistance.
func (f *MechFormState) ModifyIncomingDamage(amount float64, dmgType string) float64 {
	if f == nil || amount <= 0 || !f.IsSubstitute || f.Config.Substitute == nil {
		return amount
	}
	dr := f.Config.Substitute.DamageResistance
	if dr <= 0 {
		return amount
	}
	// Dollkeeper resistance applies to PHYSICAL and MAGIC damage, not TRUE/ELEMENTAL.
	if dmgType == "" || dmgType == "PHYSICAL" || dmgType == "MAGIC" {
		if dr >= 1 {
			return 0
		}
		return amount * (1 - dr)
	}
	return amount
}

// ============================================================================
// PART 3: Zero-Approximation Gap Claiming & CustomSources Helpers
// ============================================================================

// SummonFormGapCapabilities declares the active, battle-backed summon/form
// consumers attached to an operator so semantic gaps are claimed ONLY when
// backed by real runtime execution.
type SummonFormGapCapabilities struct {
	Summon *MechSummonConfig
	Form   *MechFormConfig
}

// FilterSummonFormConsumedGaps removes only those summon_entity, form_switch,
// and bracketed variant gaps that have a real, matching combat consumer in caps.
func FilterSummonFormConsumedGaps(gaps []mechanisms.Gap, caps SummonFormGapCapabilities) []mechanisms.Gap {
	if len(gaps) == 0 {
		return gaps
	}
	summonKeys := map[string]bool{}
	if caps.Summon != nil && caps.Summon.ConsumerReady() {
		for _, k := range caps.Summon.ConsumedKeys {
			summonKeys[k] = true
		}
	}
	variantKeys := map[string]bool{}
	if caps.Form != nil && caps.Form.Variant != nil {
		for _, k := range caps.Form.Variant.ConsumedKeys {
			variantKeys[k] = true
		}
	}

	out := make([]mechanisms.Gap, 0, len(gaps))
	for _, g := range gaps {
		if isSummonEntityGap(g) && caps.Summon != nil && caps.Summon.ConsumerReady() {
			// Claim tokenKey / overrideTokenKey when matching, description when pool is bound,
			// or blackboard keys explicitly parsed into ConsumedKeys.
			if g.Key == "tokenKey" || g.Key == "overrideTokenKey" {
				if rawTok, ok := g.RawValue.(string); ok && (rawTok == caps.Summon.TokenKey || (caps.Summon.Resolved != nil && rawTok == caps.Summon.Resolved.TokenKey)) {
					continue
				}
			} else if g.Key == "description" || summonKeys[g.Key] {
				continue
			}
		}
		if isFormSwitchGap(g) && caps.Form != nil && caps.Form.ConsumerReady() {
			clean := mechanismText(g.Description)
			if strings.Contains(clean, "<替身>") && caps.Form.Substitute != nil {
				continue
			}
			if (strings.Contains(clean, "状态和初始状态间切换") || strings.Contains(clean, "状态与初始状态间切换") || strings.Contains(clean, "切换成") || strings.Contains(clean, "切换为")) && !strings.Contains(clean, "<替身>") && caps.Form.Stance != nil {
				continue
			}
			if strings.Contains(clean, "第二次及以后使用") && caps.Form.Variant != nil {
				continue
			}
		}
		if isVariantGap(g) && variantKeys[g.Key] {
			continue
		}
		out = append(out, g)
	}
	return out
}

func isSummonEntityGap(g mechanisms.Gap) bool {
	return strings.HasSuffix(g.ID, ".summon_entity")
}

func isFormSwitchGap(g mechanisms.Gap) bool {
	return strings.HasSuffix(g.ID, ".form_switch")
}

func isVariantGap(g mechanisms.Gap) bool {
	return strings.HasSuffix(g.ID, ".variant")
}

// ParseOperatorSummonFormFromSpec extracts optional MechSummonPool and MechFormState
// from OperatorSpec.CustomSources (for zero-collision wiring into sim.go).
func ParseOperatorSummonFormFromSpec(spec OperatorSpec) (*MechSummonPool, *MechFormState, error) {
	var pool *MechSummonPool
	if cfg, ok, err := getOperatorSpecCustomSource[MechSummonConfig](spec, mechSummonCustomSourceKey); err != nil {
		return nil, nil, err
	} else if ok && cfg != nil && cfg.ConsumerReady() {
		p, err := NewMechSummonPool(*cfg)
		if err != nil {
			return nil, nil, err
		}
		pool = p
	}
	var form *MechFormState
	if fcfg, ok, err := getOperatorSpecCustomSource[MechFormConfig](spec, mechFormCustomSourceKey); err != nil {
		return nil, nil, err
	} else if ok && fcfg != nil && fcfg.ConsumerReady() {
		form = NewMechFormState(*fcfg)
	}
	return pool, form, nil
}
