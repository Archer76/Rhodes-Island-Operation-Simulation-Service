package solver

import (
	"encoding/json"
	"fmt"
	"strings"

	"rios-sim/mechanisms"
)

const MechanismIncompleteMessage = "机制未完成，未产生战斗判决"

// CheckMechanismGaps 判定选定解算结果是否存在阻断导出的机制缺口。
// 仅选定结果自身的缺口才阻断导出；完整结果上排除候选的占位不阻断导出。
func CheckMechanismGaps(status string, placeholders []mechanisms.Gap, verdictRaw, planRaw json.RawMessage) (bool, []mechanisms.Gap) {
	var v struct {
		Status       string           `json:"status"`
		Placeholders []mechanisms.Gap `json:"mechanism_placeholders"`
	}
	var p struct {
		Placeholders []mechanisms.Gap `json:"mechanism_placeholders"`
	}
	_ = json.Unmarshal(verdictRaw, &v)
	_ = json.Unmarshal(planRaw, &p)
	blocked := status == "incomplete" || v.Status == "incomplete" || len(v.Placeholders) > 0 || len(p.Placeholders) > 0
	gaps := append([]mechanisms.Gap(nil), v.Placeholders...)
	gaps = append(gaps, p.Placeholders...)
	if status == "incomplete" {
		gaps = append(append([]mechanisms.Gap(nil), placeholders...), gaps...)
	}
	return blocked, gaps
}

// FormatMechanismGaps 将机制缺口列表格式化为多行可读文本。
func FormatMechanismGaps(gaps []mechanisms.Gap) string {
	var b strings.Builder
	for _, g := range gaps {
		identity := []string{"id=" + g.ID, "status=" + g.Status, "source=" + g.Source}
		for _, part := range []struct{ name, value string }{
			{"operator", g.Operator}, {"char_id", g.CharID}, {"source_id", g.SourceID}, {"source_name", g.SourceName},
		} {
			if part.value != "" {
				identity = append(identity, part.name+"="+part.value)
			}
		}
		identity = append(identity, fmt.Sprintf("instance=%d", g.Instance))
		if g.Slot != 0 {
			identity = append(identity, fmt.Sprintf("slot=%d", g.Slot))
		}
		if g.Level != 0 {
			identity = append(identity, fmt.Sprintf("level=%d", g.Level))
		}
		fmt.Fprintf(&b, "  %s\n    key=%s；reason=%s\n", strings.Join(identity, " / "), g.Key, g.Reason)
		if g.Description != "" {
			fmt.Fprintf(&b, "    %s\n", g.Description)
		}
	}
	return b.String()
}
