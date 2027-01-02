package runtimeenv

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"rios-sim/data"
)

const (
	EnvEngine = "RIOS_SIM_BIN"
	EngineExe = "rios-sim.exe"

	EnvPython    = "RIOS_PYTHON"
	EnvBridge    = "RIOS_BRIDGE"
	BridgeRel    = "tools/rios_bridge.py"
	BridgeRelEng = "eng/tools/rios_bridge.py"
)

// DataDirCandidates 依次返回程序目录下的 data、eng/data 和当前目录下的 data。
func DataDirCandidates() []string {
	out := []string{}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		out = append(out, filepath.Join(dir, "data"), filepath.Join(dir, "eng", "data"))
	}
	return append(out, "data")
}

// FindDataDir 优先检查 RIOS_DB 指定的文件所在目录或数据目录，未找到时返回空字符串和候选列表。
func FindDataDir() (string, []string) {
	tried := DataDirCandidates()
	if v := os.Getenv("RIOS_DB"); v != "" {
		tried = append([]string{data.DataDBDir()}, tried...)
	}
	for _, c := range tried {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return c, tried
		}
	}
	return "", tried
}

// ResolveDataDir 根据数据库位置设置 RIOS_DATA。显式指定的 RIOS_DB 保持不变。
func ResolveDataDir() error {
	if v := os.Getenv("RIOS_DB"); v != "" {
		root, err := filepath.Abs(data.DataDBDir())
		if err != nil {
			return err
		}
		return os.Setenv("RIOS_DATA", filepath.Join(root, "gamedata"))
	}
	tried := DataDirCandidates()
	for _, c := range tried {
		if st, err := os.Stat(filepath.Join(c, "akdb.sqlite")); err == nil && !st.IsDir() {
			if err := os.Setenv("RIOS_DB", c); err != nil {
				return err
			}
			return os.Setenv("RIOS_DATA", filepath.Join(c, "gamedata"))
		}
	}
	return fmt.Errorf("★ 找不到 akdb.sqlite，找过这两处：\n    %s\n"+
		"  它是**派生**库（数据源本身要另外取，见 docs/data-sources.md）：\n"+
		"    python -m ak_tactic db build        # 约 14 秒\n"+
		"  或显式指定：RIOS_DB=<akdb.sqlite 文件或所在目录>",
		strings.Join(tried, "\n    "))
}

// IsReleaseTree 判断目录是否为发布树形态（同级有 eng/ 或 rios-sim.exe）。
// 发布树严禁向上遍历，避免误借开发树中的工具或脚本。
func IsReleaseTree(dir string) bool {
	if st, err := os.Stat(filepath.Join(dir, "eng")); err == nil && st.IsDir() {
		return true
	}
	if st, err := os.Stat(filepath.Join(dir, EngineExe)); err == nil && !st.IsDir() {
		return true
	}
	return false
}

// FindEngineExe 优先检查 RIOS_SIM_BIN，显式路径无效时返回错误。未指定时依次检查程序目录、开发环境上级目录（最多三层）及当前目录。
func FindEngineExe() (string, []string, error) {
	tried := []string{}
	hit := func(cand string) bool {
		tried = append(tried, cand)
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return true
		}
		return false
	}
	if v := strings.TrimSpace(os.Getenv(EnvEngine)); v != "" {
		if hit(v) {
			return v, tried, nil
		}
		return "", tried, fmt.Errorf("★ %s 指到一个不存在的路径：%s\n"+
			"  既然显式指定了，就**不再回退**去找别的 exe —— 否则读数可能来自另一个仪器。\n"+
			"  要么把它改对，要么清掉这个环境变量让界面自己找", EnvEngine, v)
	}
	roots := []string{}
	if exe, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		roots = append(roots, wd)
	}
	for _, root := range roots {
		if hit(filepath.Join(root, EngineExe)) {
			return filepath.Join(root, EngineExe), tried, nil
		}
		if IsReleaseTree(root) {
			continue
		}
		dir := root
		for i := 0; i < 3; i++ {
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
			if hit(filepath.Join(dir, EngineExe)) {
				return filepath.Join(dir, EngineExe), tried, nil
			}
		}
	}
	return "", tried, nil
}

// FindBridgeScript 定位 tools/rios_bridge.py 或 eng/tools/rios_bridge.py。
func FindBridgeScript() (string, []string) {
	tried := []string{}
	hit := func(cand string) bool {
		tried = append(tried, cand)
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return true
		}
		return false
	}
	if v := strings.TrimSpace(os.Getenv(EnvBridge)); v != "" {
		if hit(v) {
			return v, tried
		}
	}
	roots := []string{}
	if exe, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		roots = append(roots, wd)
	}
	for _, root := range roots {
		if IsReleaseTree(root) {
			for _, rel := range []string{BridgeRel, BridgeRelEng} {
				cand := filepath.Join(root, filepath.FromSlash(rel))
				if hit(cand) {
					return cand, tried
				}
			}
			continue
		}
		dir := root
		for i := 0; i < 5; i++ {
			for _, rel := range []string{BridgeRel, BridgeRelEng} {
				cand := filepath.Join(dir, filepath.FromSlash(rel))
				if hit(cand) {
					return cand, tried
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "", tried
}

// EngineWorkDir 返回启动引擎子进程时应使用的工作目录。
func EngineWorkDir() string {
	d := data.DataDBDir()
	if !filepath.IsAbs(d) {
		return ""
	}
	return filepath.Dir(d)
}

// EngineDataRoot 返回应传给引擎 RIOS_DATA 的 gamedata 绝对路径（相对路径时返回空）。
func EngineDataRoot() string {
	d := data.DataDBDir()
	if !filepath.IsAbs(d) {
		return ""
	}
	return filepath.Join(d, "gamedata")
}

// PythonEnv 拼装所有 Python 子进程共用的环境变量（UTF-8、禁止 __pycache__ 及数据目录锚定）。
func PythonEnv() []string {
	env := append(os.Environ(),
		"PYTHONIOENCODING=utf-8",
		"PYTHONUTF8=1",
		"PYTHONDONTWRITEBYTECODE=1",
	)
	if ddir, _ := FindDataDir(); ddir != "" {
		if abs, err := filepath.Abs(ddir); err == nil {
			env = append(env,
				"SKLAND_HOME="+filepath.Join(abs, "skland_home"),
				"AK_OPERBOX="+filepath.Join(abs, "operbox", "Arknights_OperBox_Export.json"),
			)
		}
	}
	return env
}

// DisplayRelPath 将文件路径转为相对程序目录（或当前工作目录）的友好相对路径，用于界面与错误提示展示。
func DisplayRelPath(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	absTarget, err := filepath.Abs(trimmed)
	if err != nil {
		return filepath.ToSlash(trimmed)
	}
	bases := []string{}
	if exe, err := os.Executable(); err == nil && exe != "" {
		bases = append(bases, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		bases = append(bases, wd)
	}
	for _, base := range bases {
		absBase, err := filepath.Abs(base)
		if err != nil {
			continue
		}
		if rel, err := filepath.Rel(absBase, absTarget); err == nil && rel != "" {
			slashed := filepath.ToSlash(rel)
			if !strings.HasPrefix(slashed, "../../../") {
				return slashed
			}
		}
	}
	return filepath.ToSlash(trimmed)
}

// DisplayRelPaths 批量转换并去重路径列表，用于面向用户的路径提示。
func DisplayRelPaths(ps []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		r := DisplayRelPath(p)
		if r == "" || seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}
