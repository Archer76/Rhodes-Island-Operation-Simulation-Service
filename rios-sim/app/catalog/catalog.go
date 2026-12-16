package catalog

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"rios-sim/app/runtimeenv"
	"rios-sim/data"
)

// StageEnsureResult 描述关卡 JSON 准备结果（本地离线包 / 缓存命中 / 本次联网拉取）。
type StageEnsureResult struct {
	LevelID string `json:"level_id"`
	Packed  bool   `json:"packed"`
	Fetched bool   `json:"fetched"`
	Bytes   int    `json:"bytes"`
}

// StagePreparation 汇总选定关卡后的资源就位与引擎 load 结果。
type StagePreparation struct {
	Ensure      StageEnsureResult      `json:"ensure"`
	Options     runtimeenv.LoadOptions `json:"options"`
	EnsureError string                 `json:"ensure_error,omitempty"`
	LoadError   string                 `json:"load_error,omitempty"`
}

// Service 提供章节、环境、关卡索引查询以及选关后的资源准备与引擎参数加载。
type Service struct{}

// NewService 返回默认 catalog 服务实例。
func NewService() *Service { return &Service{} }

// LoadIndex 从只读 akdb.sqlite 载入全部关卡与章节定义。
func (s *Service) LoadIndex() ([]data.StageRecord, []data.ZoneRecord, error) {
	return data.LoadStageTable()
}

// ListChapters 按标准口径列出章节分组。
func (s *Service) ListChapters(stages []data.StageRecord, zones []data.ZoneRecord) []data.Chapter {
	return data.ListChapters(stages, zones)
}

// ListEnvs 列出指定 zone 的环境分层及是否应向界面展示。
func (s *Service) ListEnvs(zoneID string, stages []data.StageRecord) ([]data.ZoneEnv, bool) {
	envs := data.ZoneEnvs(zoneID, stages)
	return envs, data.ZoneEnvsShown(envs)
}

// ListStages 按 zone 与 env 筛选关卡列表。
func (s *Service) ListStages(stages []data.StageRecord, zoneID, env string) []data.StageRecord {
	return data.ListStages(stages, data.StageFilter{ZoneID: zoneID, Env: env})
}

// IsPackStage 判断关卡是否已打包在本地离线活动包中。
func (s *Service) IsPackStage(levelID string) bool {
	dataDir := data.DataDBDir()
	for _, pack := range []string{"stages_act31side.sqlite", "stages_act55side.sqlite"} {
		p := filepath.Join(dataDir, pack)
		if _, err := os.Stat(p); err == nil {
			if strings.HasPrefix(levelID, "act31side_") || strings.HasPrefix(levelID, "act55side_") {
				return true
			}
		}
	}
	return false
}

// EnsureLevelFile 确保单个关卡 JSON 在本地就位（不在则经桥随用随取）。
func (s *Service) EnsureLevelFile(ctx context.Context, levelID string) (fetched bool, size int, err error) {
	b, err := runtimeenv.NewBridgeClient()
	if err != nil {
		return false, 0, err
	}
	resp, err := b.Call(ctx, "ensure_level", 1, map[string]any{"level": levelID}, 120*time.Second)
	if err != nil {
		return false, 0, err
	}
	return !resp.Cached, resp.Bytes, nil
}

// LoadStageOptions 通过引擎 load 命令查询关卡部署人数上限等参数。
func (s *Service) LoadStageOptions(ctx context.Context, levelID string) (runtimeenv.LoadOptions, error) {
	ec, err := runtimeenv.NewEngineClient()
	if err != nil {
		return runtimeenv.LoadOptions{}, err
	}
	return ec.CallLoad(ctx, levelID)
}

// PrepareStage 一步完成关卡文件就位检查与引擎参数加载，供 GUI/TUI 选关后统一调用。
func (s *Service) PrepareStage(ctx context.Context, levelID string) StagePreparation {
	prep := StagePreparation{
		Ensure: StageEnsureResult{LevelID: levelID},
	}
	if s.IsPackStage(levelID) {
		prep.Ensure.Packed = true
	} else {
		fetched, n, err := s.EnsureLevelFile(ctx, levelID)
		if err != nil {
			prep.EnsureError = err.Error()
		} else {
			prep.Ensure.Fetched = fetched
			prep.Ensure.Bytes = n
		}
	}
	opts, err := s.LoadStageOptions(ctx, levelID)
	if err != nil {
		prep.LoadError = err.Error()
	} else {
		prep.Options = opts
	}
	return prep
}
