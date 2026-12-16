package main

import (
	"context"
	"strings"
	"sync"

	"rios-sim/app/catalog"
	"rios-sim/data"
)

// ChapterPartDTO 是前端展示用的章节分部结构。
type ChapterPartDTO struct {
	ZoneID string `json:"zone_id"`
	Title  string `json:"title"`
	Levels int    `json:"levels"`
}

// ChapterDTO 是前端展示用的章节条目。
type ChapterDTO struct {
	Key      string           `json:"key"`
	Title    string           `json:"title"`
	Subtitle string           `json:"subtitle"`
	Levels   int              `json:"levels"`
	SortType string           `json:"sort_type"`
	Parts    []ChapterPartDTO `json:"parts"`
}

// ZoneEnvDTO 是前端展示用的环境分层。
type ZoneEnvDTO struct {
	Env    string `json:"env"`
	Label  string `json:"label"`
	Levels int    `json:"levels"`
}

// EnvsResponse 封装环境分层及是否需要展示该层。
type EnvsResponse struct {
	Shown bool         `json:"shown"`
	Envs  []ZoneEnvDTO `json:"envs"`
}

// StageDTO 是前端展示用的关卡条目。
type StageDTO struct {
	LevelID     string `json:"level_id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Difficulty  string `json:"difficulty"`
	ZoneID      string `json:"zone_id"`
	DiffGroup   string `json:"diff_group"`
	HardLevelID string `json:"hard_level_id,omitempty"`
	Packed      bool   `json:"packed"`
}

// CatalogSummary 汇总章节列表与总关卡数。
type CatalogSummary struct {
	TotalStages int          `json:"total_stages"`
	Chapters    []ChapterDTO `json:"chapters"`
}

// CatalogAPI 是关卡目录查询与关卡资源准备的 Wails 薄绑定层。
type CatalogAPI struct {
	ctx    context.Context
	svc    *catalog.Service
	mu     sync.RWMutex
	stages []data.StageRecord
	zones  []data.ZoneRecord
	loaded bool
}

func NewCatalogAPI() *CatalogAPI {
	return &CatalogAPI{svc: catalog.NewService()}
}

func (a *CatalogAPI) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *CatalogAPI) ensureLoaded(force bool) error {
	a.mu.RLock()
	if a.loaded && !force {
		a.mu.RUnlock()
		return nil
	}
	a.mu.RUnlock()

	stages, zones, err := a.svc.LoadIndex()
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.stages = stages
	a.zones = zones
	a.loaded = true
	a.mu.Unlock()
	return nil
}

func (a *CatalogAPI) LoadCatalog(forceRefresh bool) (*CatalogSummary, error) {
	if err := a.ensureLoaded(forceRefresh); err != nil {
		return nil, err
	}
	a.mu.RLock()
	stages := a.stages
	zones := a.zones
	a.mu.RUnlock()

	chs := a.svc.ListChapters(stages, zones)
	// 为剿灭作战提取每个分部对应的国家名（来自该 zone 下关卡的 code 字段）
	zoneCountry := map[string]string{}
	for _, st := range stages {
		if st.ZoneID != "" && st.Code != "" {
			if _, exists := zoneCountry[st.ZoneID]; !exists {
				zoneCountry[st.ZoneID] = st.Code
			}
		}
	}

	out := make([]ChapterDTO, 0, len(chs))
	for _, ch := range chs {
		parts := make([]ChapterPartDTO, 0, len(ch.Parts))
		for _, p := range ch.Parts {
			title := p.Title
			if ch.SortType == "CAMPAIGN" {
				if country := strings.TrimSpace(zoneCountry[p.ZoneID]); country != "" {
					title = country
				}
			}
			parts = append(parts, ChapterPartDTO{
				ZoneID: p.ZoneID,
				Title:  title,
				Levels: p.Levels,
			})
		}
		out = append(out, ChapterDTO{
			Key:      ch.Key,
			Title:    ch.Title,
			Subtitle: ch.Subtitle,
			Levels:   ch.Levels,
			SortType: ch.SortType,
			Parts:    parts,
		})
	}
	return &CatalogSummary{
		TotalStages: len(stages),
		Chapters:    out,
	}, nil
}

func (a *CatalogAPI) ListEnvs(zoneID string) (*EnvsResponse, error) {
	if err := a.ensureLoaded(false); err != nil {
		return nil, err
	}
	a.mu.RLock()
	stages := a.stages
	a.mu.RUnlock()

	envs, shown := a.svc.ListEnvs(zoneID, stages)
	out := make([]ZoneEnvDTO, 0, len(envs))
	for _, e := range envs {
		out = append(out, ZoneEnvDTO{
			Env:    e.Env,
			Label:  e.Label,
			Levels: e.Levels,
		})
	}
	return &EnvsResponse{Shown: shown, Envs: out}, nil
}

func (a *CatalogAPI) ListStages(zoneID, env, keyword string) ([]StageDTO, error) {
	if err := a.ensureLoaded(false); err != nil {
		return nil, err
	}
	a.mu.RLock()
	stages := a.stages
	a.mu.RUnlock()

	var rows []data.StageRecord
	if strings.TrimSpace(zoneID) != "" {
		rows = a.svc.ListStages(stages, zoneID, env)
	} else {
		rows = data.ListStages(stages, data.StageFilter{Keyword: keyword})
	}

	kw := strings.ToUpper(strings.TrimSpace(keyword))
	out := make([]StageDTO, 0, len(rows))
	for _, r := range rows {
		if kw != "" && strings.TrimSpace(zoneID) != "" {
			if !strings.Contains(strings.ToUpper(r.LevelID), kw) &&
				!strings.Contains(strings.ToUpper(r.Code), kw) &&
				!strings.Contains(strings.ToUpper(r.ZoneID), kw) &&
				!strings.Contains(strings.ToUpper(r.Name), kw) {
				continue
			}
		}
		out = append(out, StageDTO{
			LevelID:     r.LevelID,
			Code:        r.Code,
			Name:        r.Name,
			Difficulty:  r.Difficulty,
			ZoneID:      r.ZoneID,
			DiffGroup:   r.DiffGroup,
			HardLevelID: r.HardLevelID,
			Packed:      a.svc.IsPackStage(r.LevelID),
		})
	}
	return out, nil
}

func (a *CatalogAPI) PrepareStage(levelID string) catalog.StagePreparation {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.svc.PrepareStage(ctx, levelID)
}
