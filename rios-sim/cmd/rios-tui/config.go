package main

import "rios-sim/app/workspace"

// 配置与目录管理已解耦至 rios-sim/app/workspace；本文件仅保留 TUI 内部薄转发。

func configPath() string               { return workspace.DefaultConfigStore().Path() }
func loadConfig() map[string]any       { return workspace.DefaultConfigStore().Load() }
func saveConfig(key, val string) error { return workspace.DefaultConfigStore().Save(key, val) }
func defaultGuidesDir() string         { return workspace.DefaultConfigStore().DefaultGuidesDir() }
func guidesDir() string                { return workspace.DefaultConfigStore().GuidesDir() }
