package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const configFileName = "tui.json"

// ConfigStore 管理 ~/.rios/tui.json（或 RIOS_TUI_CONFIG 指定路径）的读写与作业目录解析。
// 无任何 UI 依赖，可供 TUI、GUI 及单元测试直接复用。
type ConfigStore struct {
	ConfigPathOverride string
}

// DefaultConfigStore 返回默认配置存储实例。
func DefaultConfigStore() *ConfigStore {
	return &ConfigStore{}
}

// Path 返回配置文件的生效路径；优先 ConfigPathOverride，其次 RIOS_TUI_CONFIG，最后 ~/.rios/tui.json。
func (s *ConfigStore) Path() string {
	if s != nil && strings.TrimSpace(s.ConfigPathOverride) != "" {
		return s.ConfigPathOverride
	}
	if v := os.Getenv("RIOS_TUI_CONFIG"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".rios", configFileName)
	}
	return filepath.Join(home, ".rios", configFileName)
}

// Load 读取配置字典；文件不存在、读取失败或顶层非 JSON 对象时返回空字典。
func (s *ConfigStore) Load() map[string]any {
	raw, err := os.ReadFile(s.Path())
	if err != nil {
		return map[string]any{}
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg == nil {
		return map[string]any{}
	}
	return cfg
}

// Save 合并写入单个配置项（保留其余既有键），写失败时具名返回错误。
func (s *ConfigStore) Save(key, val string) error {
	p := s.Path()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("建配置目录失败：%w", err)
	}
	cfg := s.Load()
	cfg[key] = val
	out, err := json.MarshalIndent(cfg, "", " ")
	if err != nil {
		return fmt.Errorf("序列化配置失败：%w", err)
	}
	if err := os.WriteFile(p, append(out, '\n'), 0o644); err != nil {
		return fmt.Errorf("写 %s 失败：%w", p, err)
	}
	return nil
}

// DefaultGuidesDir 返回 MAA 作业默认输出根目录（工具根目录下的 Guides/）。
func (s *ConfigStore) DefaultGuidesDir() string {
	if dir := os.Getenv("RIOS_DB"); dir != "" {
		return filepath.Join(filepath.Dir(dir), "Guides")
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "Guides")
	}
	return "Guides"
}

// GuidesDir 返回当前生效的作业输出根目录（优先配置项 guides_dir，支持 ~ 展开）。
func (s *ConfigStore) GuidesDir() string {
	raw, _ := s.Load()["guides_dir"].(string)
	if trimmed := strings.TrimSpace(raw); trimmed != "" {
		return ExpandUser(trimmed)
	}
	return s.DefaultGuidesDir()
}

// SetGuidesDir 保存新的作业输出目录并返回展开后的路径。
func (s *ConfigStore) SetGuidesDir(rawPath string) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return "", fmt.Errorf("作业输出目录不能为空")
	}
	resolved := ExpandUser(trimmed)
	if err := s.Save("guides_dir", resolved); err != nil {
		return "", err
	}
	return resolved, nil
}
