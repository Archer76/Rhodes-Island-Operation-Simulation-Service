package core

// ActionTrace records the exact in-battle state snapshot on the frame an action
// takes effect. Downstream exporters (such as MAA Copilot compilation) use
// these state anchors (kills, cost, cost_delta, cooling_count) to emit
// drift-resistant action conditions instead of brittle wall-clock delays.
type ActionTrace struct {
	Kind         string  `json:"kind"`
	Operator     string  `json:"operator,omitempty"`
	Position     *[2]int `json:"position,omitempty"`
	Direction    string  `json:"direction,omitempty"`
	Slot         int     `json:"slot,omitempty"`
	OrderIndex   int     `json:"order_index,omitempty"`
	Frame        int     `json:"frame"`
	Time         float64 `json:"t"`
	Kills        int     `json:"kills"`
	Cost         int     `json:"cost"`
	CostDelta    int     `json:"cost_delta,omitempty"`
	CoolingCount int     `json:"cooling_count,omitempty"`
}
