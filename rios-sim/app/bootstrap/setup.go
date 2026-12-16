package bootstrap

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"rios-sim/app/runtimeenv"
)

const (
	PythonTestedMinMajor = 3
	PythonTestedMinMinor = 11
)

// SetupStep 是初始化准备计划中的一步。
type SetupStep struct {
	Key  string `json:"key"`  // "python" | "data" | "derived"
	What string `json:"what"` // 步骤标题
	Why  string `json:"why"`  // 缺件原因
}

// LogEvent 是子进程执行过程中的单行实时日志或结构化进度事件。
type LogEvent struct {
	Step     string  `json:"step"`
	Stream   string  `json:"stream"` // "stdout" | "stderr" | "progress"
	Line     string  `json:"line"`
	Phase    string  `json:"phase,omitempty"`     // "download" | "rebuild"
	StageKey string  `json:"stage_key,omitempty"` // 例如 "gamedata 源表" / "akdb.sqlite"
	State    string  `json:"state,omitempty"`     // "run" | "tick" | "ok" | "skip" | "fail"
	Done     int     `json:"done,omitempty"`
	Total    int     `json:"total,omitempty"`
	Bytes    int64   `json:"bytes,omitempty"`
	SpeedBps float64 `json:"speed_bps,omitempty"`
}

// ParsePyVersion 解析主次版本号。
func ParsePyVersion(v string) (int, int, bool) {
	digits := func(s string) (int, bool) {
		t := strings.TrimFunc(s, func(r rune) bool { return r < '0' || r > '9' })
		if t == "" {
			return 0, false
		}
		n, err := strconv.Atoi(t)
		return n, err == nil
	}
	parts := strings.Split(strings.TrimSpace(v), ".")
	if len(parts) < 2 {
		return 0, 0, false
	}
	maj, ok1 := digits(parts[0])
	min, ok2 := digits(parts[1])
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	return maj, min, true
}

// PythonTooOld 判断版本是否低于实测基线（解析失败返回 false）。
func PythonTooOld(version string) bool {
	maj, min, ok := ParsePyVersion(version)
	if !ok {
		return false
	}
	if maj != PythonTestedMinMajor {
		return maj < PythonTestedMinMajor
	}
	return min < PythonTestedMinMinor
}

// SetupPlanFrom 为纯函数：根据三项就位状态生成初始化步骤清单。
func SetupPlanFrom(pythonOK, pythonOld, dataOK, derivedOK bool) []SetupStep {
	out := []SetupStep{}
	switch {
	case !pythonOK:
		out = append(out, SetupStep{Key: "python", What: "安装 Python 运行环境",
			Why: "未检测到可用的 Python 解释器（账号登录、名册同步与建库依赖该环境）"})
	case pythonOld:
		out = append(out, SetupStep{Key: "python", What: "升级 Python 版本",
			Why: fmt.Sprintf("当前版本低于推荐版本 %d.%d",
				PythonTestedMinMajor, PythonTestedMinMinor)})
	}
	if !dataOK {
		out = append(out, SetupStep{Key: "data", What: "获取游戏基础数据",
			Why: "缺少 data/gamedata/_level_index.json 或 enemy_database.json"})
	}
	if !derivedOK {
		out = append(out, SetupStep{Key: "derived", What: "构建本地数据库",
			Why: "未找到 data/akdb.sqlite"})
	}
	return out
}

// RequiredGamedataFiles 返回进入解算前必须就位的核心 gamedata 文件清单。
func RequiredGamedataFiles(ddir string) []string {
	if ddir == "" {
		return nil
	}
	return []string{
		filepath.Join(ddir, "gamedata", "_level_index.json"),
		filepath.Join(ddir, "gamedata", "map.ark-nights.com", "levels", "enemydata", "enemy_database.json"),
	}
}

// MissingGamedataFile 返回第一个缺失的核心 gamedata 文件完整路径；全部就位返回空串。
func MissingGamedataFile(ddir string) string {
	for _, p := range RequiredGamedataFiles(ddir) {
		if !FileExists(p) {
			return p
		}
	}
	return ""
}

// ProbeInterpreter 探测默认解释器路径及版本号。
func ProbeInterpreter() (string, string) {
	py := InterpreterName()
	if ver, _, err := ProbePython(py); err == nil {
		return py, ver
	}
	return "", ""
}

// EngRoot 返回工程侧 Python 根目录（桥脚本所在 tools/ 的上一层）。
func EngRoot() string {
	if script, _ := runtimeenv.FindBridgeScript(); script != "" {
		return filepath.Dir(filepath.Dir(script))
	}
	return ""
}

// RebuildScript 返回 tools/rebuild_data.py 的完整路径。
func RebuildScript() string {
	root := EngRoot()
	if root == "" {
		return ""
	}
	return filepath.Join(root, "tools", "rebuild_data.py")
}

// SetupPlan 检测当前运行环境并返回待执行的初始化步骤。
func (s *Service) SetupPlan(_ context.Context) []SetupStep {
	py, ver := ProbeInterpreter()
	ddir, _ := runtimeenv.FindDataDir()
	dataOK := ddir != "" && MissingGamedataFile(ddir) == ""
	derivedOK := ddir != "" && FileExists(filepath.Join(ddir, "akdb.sqlite"))
	return SetupPlanFrom(py != "", py != "" && PythonTooOld(ver), dataOK, derivedOK)
}

// runtimeRebuildSteps 是桌面端运行时所需的数据重建步骤，跳过开发期专用脚本（如 prts-notes.sqlite）。
const runtimeRebuildSteps = "gamedata 源表,akdb.sqlite,stage 表,关卡文件,ranges.json"

// refreshableSourceFiles 是检测有更新时需要强制重拉的源表相对路径（相对 data/gamedata/）。
var refreshableSourceFiles = []string{
	filepath.Join("raw.githubusercontent.com", "excel", "character_table.json"),
	filepath.Join("raw.githubusercontent.com", "excel", "skill_table.json"),
	filepath.Join("raw.githubusercontent.com", "excel", "uniequip_table.json"),
	filepath.Join("raw.githubusercontent.com", "excel", "battle_equip_table.json"),
	filepath.Join("raw.githubusercontent.com", "excel", "range_table.json"),
	filepath.Join("raw.githubusercontent.com", "excel", "char_patch_table.json"),
	filepath.Join("raw.githubusercontent.com", "excel", "zone_table.json"),
	filepath.Join("raw.githubusercontent.com", "excel", "stage_table.json"),
	filepath.Join("raw.githubusercontent.com", "excel", "data_version.txt"),
	filepath.Join("raw.githubusercontent.com", "data_version.txt"),
	filepath.Join("map.ark-nights.com", "levels", "enemydata", "enemy_database.json"),
	"_level_index.json",
}

type stagedFile struct {
	orig   string
	backup string
}

func stageRefreshBackup(root string) (string, []stagedFile) {
	gdRoot := filepath.Join(root, "data", "gamedata")
	backupDir := filepath.Join(gdRoot, fmt.Sprintf(".refresh-backup-%d", time.Now().UnixNano()))
	var moved []stagedFile
	for _, rel := range refreshableSourceFiles {
		orig := filepath.Join(gdRoot, rel)
		if !FileExists(orig) {
			continue
		}
		dst := filepath.Join(backupDir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			continue
		}
		if err := os.Rename(orig, dst); err == nil {
			moved = append(moved, stagedFile{orig: orig, backup: dst})
		}
	}
	if len(moved) == 0 {
		_ = os.RemoveAll(backupDir)
		return "", nil
	}
	return backupDir, moved
}

func restoreRefreshBackup(backupDir string, moved []stagedFile) {
	for _, item := range moved {
		if !FileExists(item.orig) && FileExists(item.backup) {
			_ = os.MkdirAll(filepath.Dir(item.orig), 0o755)
			_ = os.Rename(item.backup, item.orig)
		}
	}
	if backupDir != "" {
		_ = os.RemoveAll(backupDir)
	}
}

func phaseForRebuildKey(key string) string {
	switch strings.TrimSpace(key) {
	case "gamedata 源表", "关卡文件":
		return "download"
	default:
		return "rebuild"
	}
}

type rebuildProgressRow struct {
	Ev    string  `json:"ev"`
	Key   string  `json:"key"`
	State string  `json:"state"`
	Done  int     `json:"done"`
	Total int     `json:"total"`
	Bytes int64   `json:"bytes"`
	T     float64 `json:"t"`
	Msg   string  `json:"msg"`
}

func startProgressTailer(path string, emit func(LogEvent)) func() {
	if path == "" || emit == nil {
		return func() {}
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	var offset int64
	var rem string
	prevBytes := map[string]int64{}
	prevTime := map[string]float64{}

	drain := func() {
		f, err := os.Open(path)
		if err != nil {
			return
		}
		defer f.Close()
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return
		}
		chunk, err := io.ReadAll(f)
		if err != nil || len(chunk) == 0 {
			return
		}
		offset += int64(len(chunk))
		text := rem + string(chunk)
		lines := strings.Split(text, "\n")
		rem = lines[len(lines)-1]
		for _, raw := range lines[:len(lines)-1] {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				continue
			}
			var row rebuildProgressRow
			if json.Unmarshal([]byte(raw), &row) != nil {
				continue
			}
			phase := phaseForRebuildKey(row.Key)
			switch row.Ev {
			case "step":
				line := row.Key
				if row.Msg != "" {
					line += "：" + row.Msg
				}
				emit(LogEvent{
					Step:     "rebuild",
					Stream:   "progress",
					Line:     line,
					Phase:    phase,
					StageKey: row.Key,
					State:    row.State,
				})
			case "tick":
				var speed float64
				if pt, ok := prevTime[row.Key]; ok && row.T > pt && row.Bytes > prevBytes[row.Key] {
					speed = float64(row.Bytes-prevBytes[row.Key]) / (row.T - pt)
				}
				if row.T > 0 && row.Bytes > 0 {
					prevBytes[row.Key] = row.Bytes
					prevTime[row.Key] = row.T
				}
				line := fmt.Sprintf("%s %d/%d", row.Key, row.Done, row.Total)
				if row.Bytes > 0 {
					line += fmt.Sprintf(" (%.1f MB)", float64(row.Bytes)/1048576.0)
				}
				emit(LogEvent{
					Step:     "rebuild",
					Stream:   "progress",
					Line:     line,
					Phase:    phase,
					StageKey: row.Key,
					State:    "tick",
					Done:     row.Done,
					Total:    row.Total,
					Bytes:    row.Bytes,
					SpeedBps: speed,
				})
			}
		}
	}

	go func() {
		defer close(done)
		tk := time.NewTicker(150 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-stop:
				drain()
				return
			case <-tk.C:
				drain()
			}
		}
	}()

	return func() {
		close(stop)
		<-done
	}
}

// RunRebuildData 执行 rebuild_data.py（仅运行时必需步骤，并刷新源表缓存），将输出与真实进度实时转发给 emit。
func (s *Service) RunRebuildData(ctx context.Context, py string, emit func(LogEvent)) error {
	script := RebuildScript()
	if script == "" || !FileExists(script) {
		return fmt.Errorf("未找到数据重建脚本 tools/rebuild_data.py")
	}
	if strings.TrimSpace(py) == "" {
		py = InterpreterName()
	}
	root := EngRoot()
	backupDir, moved := stageRefreshBackup(root)
	if len(moved) > 0 && emit != nil {
		emit(LogEvent{
			Step:   "rebuild",
			Stream: "stdout",
			Line:   fmt.Sprintf("已暂存 %d 个旧源表缓存，准备拉取最新版本...", len(moved)),
		})
	}

	args := []string{script, "--only", runtimeRebuildSteps}
	var progressPath string
	if pf, perr := os.CreateTemp("", "rios-rebuild-progress-*.jsonl"); perr == nil {
		progressPath = pf.Name()
		_ = pf.Close()
		defer os.Remove(progressPath)
		args = append(args, "--progress-file", progressPath)
	}
	stopTail := startProgressTailer(progressPath, emit)
	err := streamCommand(ctx, "rebuild", py, args, root, emit)
	stopTail()
	if err != nil {
		restoreRefreshBackup(backupDir, moved)
		return err
	}
	if backupDir != "" {
		_ = os.RemoveAll(backupDir)
	}
	return nil
}

// InstallDatapack 装入离线数据包，并将输出逐行转发给 emit。
func (s *Service) InstallDatapack(ctx context.Context, py, packPath string, emit func(LogEvent)) error {
	root := EngRoot()
	if root == "" {
		return fmt.Errorf("未找到辅助脚本目录 eng/")
	}
	if strings.TrimSpace(py) == "" {
		py = InterpreterName()
	}
	return streamCommand(ctx, "datapack", py, []string{"-m", "ak_tactic", "datapack", "install", packPath}, root, emit)
}

// FetchLatestDatapack 从数据仓自动拉取并装入最新数据包，并将输出逐行转发给 emit。
func (s *Service) FetchLatestDatapack(ctx context.Context, py string, emit func(LogEvent)) error {
	root := EngRoot()
	if root == "" {
		return fmt.Errorf("未找到辅助脚本目录 eng/")
	}
	if strings.TrimSpace(py) == "" {
		py = InterpreterName()
	}
	return streamCommand(ctx, "datapack", py, []string{"-m", "ak_tactic", "datapack", "--fetch-latest"}, root, emit)
}

func streamCommand(ctx context.Context, step, exe string, args []string, dir string, emit func(LogEvent)) error {
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	runtimeenv.HideConsoleWindow(cmd)
	cmd.Dir = dir
	cmd.Env = append(runtimeenv.PythonEnv(), "PYTHONUNBUFFERED=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var wg sync.WaitGroup
	pump := func(r io.Reader, stream string) {
		defer wg.Done()
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 4096), 1<<20)
		for sc.Scan() {
			if emit != nil {
				emit(LogEvent{Step: step, Stream: stream, Line: sc.Text()})
			}
		}
	}
	wg.Add(2)
	go pump(stdout, "stdout")
	go pump(stderr, "stderr")
	wg.Wait()
	return cmd.Wait()
}
