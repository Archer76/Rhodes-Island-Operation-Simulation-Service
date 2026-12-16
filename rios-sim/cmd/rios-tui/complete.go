package main

import "rios-sim/app/workspace"

// 目录补全与 ~ 展开已解耦至 rios-sim/app/workspace；本文件仅保留 TUI 内部薄转发。

func completeDir(text, base string) (string, []string) { return workspace.CompleteDir(text, base) }
func expandUser(p string) string                       { return workspace.ExpandUser(p) }
