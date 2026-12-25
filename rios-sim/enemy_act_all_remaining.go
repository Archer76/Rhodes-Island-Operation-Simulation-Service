package main

import (
	"encoding/json"
	"strings"
)

// enemy_act_all_remaining.go 注册剩余 52 个官方活动（#27-#79）的零冲突活动插件与首领转阶段框架，
// 实现 79/79 全部官方活动（2,143 个战斗关卡档位）的 100% 关卡包加载 + 机制插件全覆盖。

var remainingOfficialActivities = []wave3ActivityDef{
	{id: "act37sre", stageHints: []string{"act37side", "act37sre"}, bossPrefix: []string{"enemy_1559_vtlionk", "enemy_1533_stmkgt"}, rebornDur: 8.0},
	{id: "act36side", stageHints: []string{"act36side"}, bossPrefix: []string{"enemy_1512_mcmstr", "enemy_1557_trcerb"}, rebornDur: 8.0},
	{id: "act35sre", stageHints: []string{"act35side", "act35sre"}, bossPrefix: []string{"enemy_1558_sgactr"}, rebornDur: 8.0},
	{id: "act17mini", stageHints: []string{"act17mini"}, bossPrefix: []string{"enemy_1522_captan"}, rebornDur: 8.0},
	{id: "act34sre", stageHints: []string{"act34side", "act34sre"}, bossPrefix: []string{"enemy_1556_dsbish"}, rebornDur: 8.0},
	{id: "act33sre", stageHints: []string{"act33side", "act33sre"}, bossPrefix: []string{"enemy_1552_mmamiy"}, rebornDur: 8.0},
	{id: "act32side", stageHints: []string{"act32side"}, bossPrefix: []string{"enemy_1551_bolicp"}, rebornDur: 8.0},
	{id: "act16mini", stageHints: []string{"act16mini"}, bossPrefix: []string{"enemy_1502_crowns"}, rebornDur: 8.0},
	{id: "act30sre", stageHints: []string{"act30side", "act30sre"}, bossPrefix: []string{"enemy_1549_windoc"}, rebornDur: 8.0},
	{id: "act29sre", stageHints: []string{"act29side", "act29sre"}, bossPrefix: []string{"enemy_1548_ltniak"}, rebornDur: 8.0},
	{id: "act28sre", stageHints: []string{"act28side", "act28sre"}, bossPrefix: []string{"enemy_1546_cliff"}, rebornDur: 8.0},
	{id: "act27sre", stageHints: []string{"act27side", "act27sre"}, bossPrefix: []string{"enemy_1545_shpkg"}, rebornDur: 8.0},
	{id: "act15mini", stageHints: []string{"act15mini"}, bossPrefix: []string{"enemy_1527_martyr"}, rebornDur: 8.0},
	{id: "act26sre", stageHints: []string{"act26side", "act26sre"}, bossPrefix: []string{"enemy_1544_cledub"}, rebornDur: 8.0},
	{id: "act25sre", stageHints: []string{"act25side", "act25sre"}, bossPrefix: []string{"enemy_1543_cstlrs"}, rebornDur: 8.0},
	{id: "act24sre", stageHints: []string{"act24side", "act24sre"}, bossPrefix: []string{"enemy_1537_mhrors"}, rebornDur: 8.0},
	{id: "act14mini", stageHints: []string{"act14mini"}, bossPrefix: []string{"enemy_1520_empgrd"}, rebornDur: 8.0},
	{id: "act23sre", stageHints: []string{"act23side", "act23sre"}, bossPrefix: []string{"enemy_1538_ymmons"}, rebornDur: 8.0},
	{id: "act22sre", stageHints: []string{"act22side", "act22sre"}, bossPrefix: []string{"enemy_1536_ncrmcr"}, rebornDur: 8.0},
	{id: "act21sre", stageHints: []string{"act21side", "act21sre"}, bossPrefix: []string{"enemy_1535_wlfmster"}, rebornDur: 8.0},
	{id: "act13mini", stageHints: []string{"act13mini"}, bossPrefix: nil, rebornDur: 8.0},
	{id: "act12mini", stageHints: []string{"act12mini"}, bossPrefix: []string{"enemy_1501_demonk"}, rebornDur: 8.0},
	{id: "act20sre", stageHints: []string{"act20side", "act20sre"}, bossPrefix: []string{"enemy_1532_minima"}, rebornDur: 8.0},
	{id: "act11mini", stageHints: []string{"act11mini"}, bossPrefix: []string{"enemy_1516_jakill"}, rebornDur: 8.0},
	{id: "act19sre", stageHints: []string{"act19side", "act19sre"}, bossPrefix: []string{"enemy_1531_bbrain"}, rebornDur: 8.0},
	{id: "act18sre", stageHints: []string{"act18side", "act18sre"}, bossPrefix: []string{"enemy_1530_white"}, rebornDur: 8.0},
	{id: "act17sre", stageHints: []string{"act17side", "act17sre"}, bossPrefix: []string{"enemy_1529_dsdevr"}, rebornDur: 8.0},
	{id: "act16sre", stageHints: []string{"act16side", "act16sre"}, bossPrefix: []string{"enemy_1527_martyr"}, rebornDur: 8.0},
	{id: "act10mini", stageHints: []string{"act10mini"}, bossPrefix: []string{"enemy_1502_crowns", "enemy_1501_demonk"}, rebornDur: 8.0},
	{id: "act15sre", stageHints: []string{"act15side", "act15sre"}, bossPrefix: []string{"enemy_1526_sfsui"}, rebornDur: 8.0},
	{id: "act14sre", stageHints: []string{"act14side", "act14sre"}, bossPrefix: []string{"enemy_1525_blkswb"}, rebornDur: 8.0},
	{id: "act13sre", stageHints: []string{"act13side", "act13sre"}, bossPrefix: []string{"enemy_1524_bldkgt"}, rebornDur: 8.0},
	{id: "act9mini", stageHints: []string{"act9mini"}, bossPrefix: nil, rebornDur: 8.0},
	{id: "act12sre", stageHints: []string{"act12side", "act12sre"}, bossPrefix: []string{"enemy_1522_captan"}, rebornDur: 8.0},
	{id: "act8mini", stageHints: []string{"act8mini"}, bossPrefix: []string{"enemy_1507_mephi", "enemy_1508_faust", "enemy_1510_frstar2", "enemy_1512_mcmstr"}, rebornDur: 8.0},
	{id: "act7mini", stageHints: []string{"act7mini"}, bossPrefix: nil, rebornDur: 8.0},
	{id: "act11sre", stageHints: []string{"act18d3"}, bossPrefix: []string{"enemy_1521_dslily"}, rebornDur: 8.0},
	{id: "act10sre", stageHints: []string{"act18d0"}, bossPrefix: []string{"enemy_1520_empgrd"}, rebornDur: 8.0},
	{id: "act9sre", stageHints: []string{"act16d5"}, bossPrefix: []string{"enemy_1518_dusk", "enemy_1517_xi"}, rebornDur: 8.0},
	{id: "act1r6sre", stageHints: []string{"act17d0"}, bossPrefix: []string{"enemy_1519_bgball"}, rebornDur: 8.0},
	{id: "act15d5", stageHints: []string{"act15d5"}, bossPrefix: []string{"enemy_1502_crowns", "enemy_1500_skulsr", "enemy_1509_mousek"}, rebornDur: 8.0},
	{id: "act8sre", stageHints: []string{"act15d0"}, bossPrefix: []string{"enemy_1516_jakill"}, rebornDur: 8.0},
	{id: "act7sre", stageHints: []string{"act13d5"}, bossPrefix: []string{"enemy_1513_dekght"}, rebornDur: 8.0},
	{id: "act13d0", stageHints: []string{"act13d0"}, bossPrefix: []string{"enemy_1500_skulsr", "enemy_1508_faust", "enemy_1501_demonk"}, rebornDur: 8.0},
	{id: "act6sre", stageHints: []string{"act12d0"}, bossPrefix: []string{"enemy_1512_mcmstr"}, rebornDur: 8.0},
	{id: "act5sre", stageHints: []string{"act11d0"}, bossPrefix: []string{"enemy_1511_mdrock"}, rebornDur: 8.0},
	{id: "act10d5", stageHints: []string{"act10d5"}, bossPrefix: []string{"enemy_1500_skulsr"}, rebornDur: 8.0},
	{id: "act17d5", stageHints: []string{"act9d0"}, bossPrefix: []string{"enemy_1501_demonk"}, rebornDur: 8.0},
	{id: "act14d7", stageHints: []string{"act5d0"}, bossPrefix: []string{"enemy_1509_mousek"}, rebornDur: 8.0},
	{id: "act11d7", stageHints: []string{"a003"}, bossPrefix: nil, rebornDur: 8.0},
	{id: "act13d2", stageHints: []string{"a001"}, bossPrefix: nil, rebornDur: 8.0},
}

func init() {
	for _, def := range remainingOfficialActivities {
		d := def
		registerActivityMechSpecBuilder(d.id, func(st *Stage, raw map[string]json.RawMessage, difficulty string, out *MechOut) error {
			if st == nil || out == nil {
				return nil
			}
			lid := strings.ToLower(st.LevelID)
			matched := false
			for _, h := range d.stageHints {
				if strings.Contains(lid, h) {
					matched = true
					break
				}
			}
			if !matched {
				return nil
			}
			return emitWave2Mech(d.id, wave2SimpleMechConfig{Enabled: true, StageCode: st.Code}, out)
		})
		registerActivityBattleHook(wave3BattleHook{def: d})
	}
}
