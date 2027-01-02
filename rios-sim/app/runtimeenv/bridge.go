package runtimeenv

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// RosterOperator 是桥上返回的名册干员基础字段。
type RosterOperator struct {
	CharID        string `json:"char_id"`
	Name          string `json:"name"`
	Profession    string `json:"profession"`
	SubProfession string `json:"sub_profession"`
	Elite         int    `json:"elite"`
	Level         int    `json:"level"`
}

// AccountRow 是 accounts 命令里的一条账号记录。
type AccountRow struct {
	UID     string `json:"uid"`
	GameUID string `json:"game_uid"`
	Nick    string `json:"nick"`
	Known   bool   `json:"known"`
	Current bool   `json:"current"`
	Line    string `json:"line"`
}

// BridgeResp 是 Python 桥协议的联合应答结构。
type BridgeResp struct {
	ID        int              `json:"id"`
	OK        bool             `json:"ok"`
	Error     string           `json:"error"`
	Source    string           `json:"source"`
	Complete  bool             `json:"complete"`
	Note      string           `json:"note"`
	Count     int              `json:"count"`
	Operators []RosterOperator `json:"operators"`
	Path      string           `json:"path"`

	Level    string `json:"level"`
	DataPath string `json:"data_path"`
	Cached   bool   `json:"cached"`
	Bytes    int    `json:"bytes"`

	Checked    bool   `json:"checked"`
	DataUpdate bool   `json:"data_update"`
	DataLocal  string `json:"data_local"`
	DataRemote string `json:"data_remote"`
	PackLocal  string `json:"pack_local"`
	PackLatest string `json:"pack_latest"`
	PackUpdate bool   `json:"pack_update"`

	Phase    string   `json:"phase"`
	URL      string   `json:"url"`
	QRMatrix []string `json:"qr_matrix"`
	QRSize   int      `json:"qr_size"`
	QRNote   string   `json:"qr_note"`
	Text     string   `json:"text"`

	Proto     int    `json:"proto"`
	Python    string `json:"python"`
	UID       string `json:"uid"`
	CredState string `json:"cred_state"`

	Current  string       `json:"current"`
	GameUID  string       `json:"game_uid"`
	Accounts []AccountRow `json:"accounts"`
	Status   *int         `json:"status"`

	Total   int      `json:"total"`
	Todo    int      `json:"todo"`
	Filled  int      `json:"filled"`
	Skipped int      `json:"skipped"`
	Lines   []string `json:"lines"`
}

// BridgeClient 封装一次性 Python 桥调用。
type BridgeClient struct {
	Python string
	Script string
}

// NewBridgeClient 解析解释器与桥脚本位置，缺失时具名失败。
func NewBridgeClient() (*BridgeClient, error) {
	py := strings.TrimSpace(os.Getenv(EnvPython))
	if py == "" {
		py = "python"
	}
	script, tried := FindBridgeScript()
	if script == "" {
		return nil, fmt.Errorf("未找到辅助桥接脚本 %s。请确认程序目录完整，或通过环境变量 %s 指定脚本路径。\n已检查路径：%s",
			BridgeRel, EnvBridge, strings.Join(DisplayRelPaths(tried), "、"))
	}
	return &BridgeClient{Python: py, Script: script}, nil
}

// Call 起一次子进程、发一行 JSON 请求、读一行 JSON 应答。
func (b *BridgeClient) Call(ctx context.Context, cmd string, id int, extra map[string]any, timeout time.Duration) (*BridgeResp, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	c := exec.CommandContext(callCtx, b.Python, b.Script)
	HideConsoleWindow(c)
	c.Env = PythonEnv()

	stdin, err := c.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("★ 桥的 stdin 拿不到：%v", err)
	}
	var out, errBuf bytes.Buffer
	c.Stdout, c.Stderr = &out, &errBuf

	if err := c.Start(); err != nil {
		return nil, bridgeStartError(b, err)
	}
	payload := map[string]any{"id": id, "cmd": cmd}
	for k, v := range extra {
		payload[k] = v
	}
	req, err := json.Marshal(payload)
	if err != nil {
		_ = c.Process.Kill()
		_ = c.Wait()
		return nil, fmt.Errorf("★ 请求序列化失败：%v", err)
	}
	if _, err := stdin.Write(append(req, '\n')); err != nil {
		_ = c.Process.Kill()
		_ = c.Wait()
		return nil, fmt.Errorf("★ 给桥写请求失败：%v", err)
	}
	_ = stdin.Close()
	_ = c.Wait()

	line := FirstJSONLine(out.String())
	if line == "" {
		if callCtx.Err() != nil {
			return nil, fmt.Errorf("数据服务响应超时（%s），请稍后重试。", timeout)
		}
		return nil, fmt.Errorf("数据服务未返回有效数据：%s", TailLines(errBuf.String(), 6))
	}
	var resp BridgeResp
	if err := json.Unmarshal([]byte(line), &resp); err != nil {
		return nil, fmt.Errorf("数据服务响应格式异常：%v", err)
	}
	if resp.ID != id {
		return nil, fmt.Errorf("数据服务响应序号不匹配（期望 %d，实际 %d）", id, resp.ID)
	}
	if !resp.OK {
		return nil, fmt.Errorf("数据服务返回错误：%s", resp.Error)
	}
	return &resp, nil
}

func bridgeStartError(b *BridgeClient, err error) error {
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("无法找到 Python 解释器 %q，无法启动脚本 %s。请确认已安装 Python 并加入系统 PATH，或通过环境变量 %s 指定 python.exe 路径。",
			b.Python, DisplayRelPath(b.Script), EnvPython)
	}
	return fmt.Errorf("启动数据服务失败：%v（脚本 %s）", err, DisplayRelPath(b.Script))
}

// FirstJSONLine 取第一个非空行。
func FirstJSONLine(s string) string {
	for _, ln := range strings.Split(s, "\n") {
		if strings.TrimSpace(ln) != "" {
			return strings.TrimSpace(ln)
		}
	}
	return ""
}

// TailLines 取文本最后 n 行并用 " / " 拼成单行诊断摘要。
func TailLines(s string, n int) string {
	ls := strings.Split(strings.TrimRight(s, "\r\n"), "\n")
	if len(ls) > n {
		ls = ls[len(ls)-n:]
	}
	if len(ls) == 1 && ls[0] == "" {
		return "（空）"
	}
	return strings.Join(ls, " / ")
}

// CutText 按 rune 截断文本，供报错原文摘录用，不引入终端宽度依赖。
func CutText(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}
