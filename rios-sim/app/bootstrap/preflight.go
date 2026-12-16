package bootstrap

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"rios-sim/app/runtimeenv"
)

const RepoURL = "https://github.com/Archer76/Rhodes-Island-Operation-Simulation-Service"

// CheckItem 是启动前自检的一项结构化结果。
type CheckItem struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Fatal  bool   `json:"fatal"`
	Blocks bool   `json:"blocks"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

// Service 提供启动预检、初始化规划、更新检查与数据包操作（无终端输出）。
type Service struct{}

// NewService 返回默认 bootstrap 服务实例。
func NewService() *Service { return &Service{} }

// Preflight 逐项检查运行环境，按严重程度排序（致命缺件在前）。
func (s *Service) Preflight(ctx context.Context) []CheckItem {
	if ctx == nil {
		ctx = context.Background()
	}
	items := []CheckItem{}

	// 1. 推演引擎（致命）
	epath, etried, eerr := runtimeenv.FindEngineExe()
	switch {
	case eerr != nil:
		items = append(items, CheckItem{Name: "推演引擎（rios-sim.exe）", Fatal: true, Detail: eerr.Error()})
	case epath == "":
		items = append(items, CheckItem{
			Name:   "推演引擎（rios-sim.exe）",
			Fatal:  true,
			Detail: "未找到推演引擎。已检查路径：\n" + strings.Join(runtimeenv.DisplayRelPaths(etried), "\n"),
			Fix:    "请将 rios-sim.exe 置于主程序同级目录，或通过环境变量 RIOS_SIM_BIN 指定路径。",
		})
	default:
		items = append(items, CheckItem{Name: "推演引擎（rios-sim.exe）", OK: true, Detail: runtimeenv.DisplayRelPath(epath)})
	}

	// 2. 辅助脚本模块（致命）
	script, btried := runtimeenv.FindBridgeScript()
	if script == "" {
		items = append(items, CheckItem{
			Name:   "辅助脚本模块（eng/）",
			Fatal:  true,
			Detail: "未找到桥接脚本 tools/rios_bridge.py。已检查路径：\n" + strings.Join(runtimeenv.DisplayRelPaths(btried), "\n"),
			Fix:    "请确认程序目录完整（需包含 eng/tools/rios_bridge.py 与 eng/ak_tactic/），或通过环境变量 RIOS_BRIDGE 指定脚本路径。",
		})
	} else {
		items = append(items, CheckItem{Name: "辅助脚本模块（eng/）", OK: true, Detail: runtimeenv.DisplayRelPath(script)})
	}

	// 3. Python 运行环境 + qrcode（待办）
	py := InterpreterName()
	pv, hasQR, perr := ProbePython(py)
	switch {
	case perr != nil:
		items = append(items, CheckItem{
			Name:   "Python 运行环境",
			Detail: "无法启动 Python（" + py + "）：" + perr.Error(),
			Fix:    "请安装 Python 3.11 或更高版本，或通过环境变量 RIOS_PYTHON 指定 python.exe 路径。未配置时将无法使用账号登录、名册同步与建库功能。",
		})
	case PythonTooOld(pv):
		items = append(items, CheckItem{
			Name:   "Python 运行环境",
			Detail: fmt.Sprintf("Python %s（低于推荐版本 %d.%d）", pv, PythonTestedMinMajor, PythonTestedMinMinor),
			Fix:    fmt.Sprintf("建议升级至 Python %d.%d 或更高版本以获得最佳兼容性。", PythonTestedMinMajor, PythonTestedMinMinor),
		})
	case !hasQR:
		items = append(items, CheckItem{
			Name:   "Python 运行环境",
			Detail: "Python " + pv + "（未安装 qrcode 依赖）",
			Fix:    "如需使用扫码登录功能，请运行 pip install qrcode 安装二维码生成依赖。",
		})
	default:
		items = append(items, CheckItem{Name: "Python 运行环境", OK: true, Detail: "Python " + pv + "（qrcode 已安装）"})
	}

	// 4. 数据桥接服务（待办）
	if perr == nil && script != "" {
		if bc, err := runtimeenv.NewBridgeClient(); err != nil {
			items = append(items, CheckItem{Name: "数据桥接服务", Detail: FirstStarLine(err.Error())})
		} else if resp, err := bc.Call(ctx, "ping", 1, nil, 20*time.Second); err != nil {
			items = append(items, CheckItem{
				Name:   "数据桥接服务",
				Detail: FirstStarLine(err.Error()),
				Fix:    "无法加载 ak_tactic 模块，请检查 eng/ak_tactic/ 与 eng/tools/rios_bridge.py 是否完整。",
			})
		} else {
			items = append(items, CheckItem{
				Name:   "数据桥接服务",
				OK:     true,
				Detail: fmt.Sprintf("协议 v%d · Python %s · %s", resp.Proto, resp.Python, CredWord(resp.CredState)),
			})
		}
	}

	// 5. 游戏基础数据（待办）
	ddir, dtried := runtimeenv.FindDataDir()
	gd := ""
	missGD := ""
	if ddir != "" {
		gd = filepath.Join(ddir, "gamedata", "_level_index.json")
		missGD = MissingGamedataFile(ddir)
	}
	if ddir == "" || missGD != "" {
		items = append(items, CheckItem{
			Name:   "游戏基础数据（data/gamedata/）",
			Detail: DataMissDetail(ddir, dtried, missGD),
			Fix:    "请下载游戏基础数据包（约 156 MB）并解压至 eng/data/gamedata/（开发目录为 data/gamedata/）。下载说明见 docs/data-sources.md。",
		})
	} else {
		items = append(items, CheckItem{Name: "游戏基础数据（data/gamedata/）", OK: true, Detail: runtimeenv.DisplayRelPath(gd)})
	}

	// 6. 本地数据库（阻塞）
	db := ""
	if ddir != "" {
		db = filepath.Join(ddir, "akdb.sqlite")
	}
	if ddir == "" || !FileExists(db) {
		items = append(items, CheckItem{
			Name:   "本地数据库（data/akdb.sqlite）",
			Blocks: true,
			Detail: "未找到干员与关卡数据库 akdb.sqlite",
			Fix:    "请先确保游戏基础数据就位，然后点击「重建派生库」或运行 python eng/tools/rebuild_data.py 生成本地数据库。",
		})
	} else {
		items = append(items, CheckItem{Name: "本地数据库（data/akdb.sqlite）", OK: true, Detail: runtimeenv.DisplayRelPath(db)})
	}

	return items
}

// InterpreterName 返回 Python 解释器名（RIOS_PYTHON 优先，缺省 python）。
func InterpreterName() string {
	if v := strings.TrimSpace(os.Getenv(runtimeenv.EnvPython)); v != "" {
		return v
	}
	return "python"
}

// ProbePython 探测 Python 版本及 qrcode 是否可用。
func ProbePython(py string) (version string, hasQR bool, err error) {
	code := strings.Join([]string{
		"import sys, json",
		"try:",
		"    import qrcode",
		"    qr = True",
		"except Exception:",
		"    qr = False",
		"print(json.dumps({'v': sys.version.split()[0], 'qrcode': qr}))",
	}, "\n")
	cmd := exec.Command(py, "-c", code)
	runtimeenv.HideConsoleWindow(cmd)
	cmd.Env = runtimeenv.PythonEnv()
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			tail := strings.TrimSpace(string(ee.Stderr))
			if tail != "" {
				return "", false, fmt.Errorf("这条命令没跑成：%s", FirstNonEmptyLine(tail))
			}
		}
		return "", false, fmt.Errorf("起不来（%v）", err)
	}
	s := strings.TrimSpace(string(out))
	v, qr := ParseProbeJSON(s)
	if v == "" {
		return "", false, fmt.Errorf("应答看不懂：%s", runtimeenv.CutText(s, 120))
	}
	return v, qr, nil
}

// ParseProbeJSON 解析 ProbePython 的单行 JSON 输出。
func ParseProbeJSON(s string) (version string, qrcode bool) {
	for _, f := range strings.Split(strings.Trim(s, "{}"), ",") {
		kv := strings.SplitN(f, ":", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.Trim(strings.TrimSpace(kv[0]), `"`)
		val := strings.Trim(strings.TrimSpace(kv[1]), `"`)
		switch key {
		case "v":
			version = val
		case "qrcode":
			qrcode = val == "true"
		}
	}
	return version, qrcode
}

// DataMissDetail 描述数据目录或关键文件缺失的详情。
func DataMissDetail(ddir string, tried []string, gd string) string {
	if ddir != "" {
		return "在 " + runtimeenv.DisplayRelPath(ddir) + " 中未找到 " + filepath.Base(gd)
	}
	return "未找到 data 数据目录。已检查路径：\n" + strings.Join(runtimeenv.DisplayRelPaths(tried), "\n")
}

// CredWord 将凭据三态转为中文说明。
func CredWord(s string) string {
	switch s {
	case "cred":
		return "已登录"
	case "hgtoken":
		return "凭据待刷新"
	default:
		return "未登录"
	}
}

// FileExists 判断文件存在且非目录。
func FileExists(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// Dedupe 去重并保持原顺序。
func Dedupe(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// FirstNonEmptyLine 返回第一行非空文本。
func FirstNonEmptyLine(s string) string {
	for _, ln := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			return t
		}
	}
	return ""
}

// FirstStarLine 取包含 ★ 的第一行，否则返回第一行非空文本。
func FirstStarLine(s string) string {
	first := ""
	for _, ln := range strings.Split(s, "\n") {
		t := strings.TrimSpace(ln)
		if first == "" && t != "" {
			first = t
		}
		if strings.Contains(ln, "★") {
			return t
		}
	}
	return first
}
