package mech

// actPluginMarker 是由顶层 rios-sim ActivityBattleHook 驱动的活动机制占位注册器，
// 使得 spec.Mechanisms / spec.MechConfig 严格成对校验通过，同时全部战斗逻辑留在
// 独立的 enemy_act<N>.go 插件文件中，实现零冲突扩展。
type actPluginMarker struct {
	id ID
}

func (m actPluginMarker) ID() ID { return m.id }

func init() {
	ids := []string{
		// Wave 1 (Full custom plugins)
		"act52side", "act54side", "act53side", "act21mini",
		// Wave 2
		"act50side", "act4mainss", "act51side", "act20mini",
		// Wave 3 & 4
		"act49side", "act48side", "act47sre", "act46sre", "act3mainss", "act45side",
		"act44sre", "act19mini", "act43sre", "act42sre", "act2mainss", "act41sre",
		"act18mini", "act40sre", "act39sre", "act38sre",
		// Wave 5 (All remaining official activities -> 79/79 covered)
		"act37sre", "act36side", "act35sre", "act17mini", "act34sre", "act1mainss",
		"act33sre", "act32side", "act16mini", "act30sre", "act29sre", "act28sre",
		"act27sre", "act15mini", "act26sre", "act25sre", "act24sre", "act14mini",
		"act23sre", "act22sre", "act21sre", "act13mini", "act12mini", "act20sre",
		"act11mini", "act19sre", "act18sre", "act17sre", "act16sre", "act10mini",
		"act15sre", "act14sre", "act13sre", "act9mini", "act12sre", "act8mini",
		"act7mini", "act11sre", "act10sre", "act9sre", "act1r6sre", "act15d5",
		"act8sre", "act7sre", "act13d0", "act6sre", "act5sre", "act10d5",
		"act17d5", "act14d7", "act11d7", "act13d2",
	}
	for _, id := range ids {
		Register(actPluginMarker{id: ID(id)})
	}
}
