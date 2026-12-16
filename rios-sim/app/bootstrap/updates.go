package bootstrap

import (
	"context"
	"time"

	"rios-sim/app/runtimeenv"
)

// UpdateInfo 是 check_updates 命令的结构化结果。
type UpdateInfo struct {
	Checked    bool     `json:"checked"`
	Note       string   `json:"note"`
	DataUpdate bool     `json:"data_update"`
	DataLocal  string   `json:"data_local"`
	DataRemote string   `json:"data_remote"`
	PackLocal  string   `json:"pack_local"`
	PackLatest string   `json:"pack_latest"`
	PackUpdate bool     `json:"pack_update"`
	Actions    []string `json:"actions,omitempty"`
}

// UpdateActions 是纯函数：将检查结果映射为待执行动作序列（顺序即执行顺序）。
func UpdateActions(u *UpdateInfo) []string {
	if u == nil || !u.Checked {
		return nil
	}
	out := []string{}
	if u.DataUpdate {
		out = append(out, "rebuild")
	}
	if u.PackUpdate {
		out = append(out, "pack")
	}
	return out
}

// CheckUpdates 通过 Python 桥查询上游数据与离线数据包是否有更新。
func (s *Service) CheckUpdates(ctx context.Context) (*UpdateInfo, error) {
	b, err := runtimeenv.NewBridgeClient()
	if err != nil {
		return nil, err
	}
	resp, err := b.Call(ctx, "check_updates", 1, nil, 60*time.Second)
	if err != nil {
		return nil, err
	}
	info := &UpdateInfo{
		Checked:    resp.Checked,
		Note:       resp.Note,
		DataUpdate: resp.DataUpdate,
		DataLocal:  resp.DataLocal,
		DataRemote: resp.DataRemote,
		PackLocal:  resp.PackLocal,
		PackLatest: resp.PackLatest,
		PackUpdate: resp.PackUpdate,
	}
	info.Actions = UpdateActions(info)
	return info, nil
}
