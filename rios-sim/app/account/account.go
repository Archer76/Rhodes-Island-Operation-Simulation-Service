package account

import (
	"context"
	"sort"
	"time"

	"rios-sim/app/runtimeenv"
)

type RosterOperator = runtimeenv.RosterOperator
type AccountRow = runtimeenv.AccountRow

// RosterData 是一次名册同步的结果（含完整名册文件路径，供解算与导出使用）。
type RosterData struct {
	Source    string           `json:"source"`
	Complete  bool             `json:"complete"`
	Note      string           `json:"note"`
	Count     int              `json:"count"`
	Operators []RosterOperator `json:"operators"`
	Path      string           `json:"path"`
}

// PingInfo 是桥握手与凭据三态（cred / hgtoken / none）。
type PingInfo struct {
	Proto     int    `json:"proto"`
	Python    string `json:"python"`
	UID       string `json:"uid"`
	CredState string `json:"cred_state"`
}

// AccountsInfo 是本机已登录账号清单。
type AccountsInfo struct {
	Current string       `json:"current"`
	GameUID string       `json:"game_uid"`
	Rows    []AccountRow `json:"accounts"`
}

// FillResult 是联网补全账号游戏名与 UID 的结果。
type FillResult struct {
	Total   int      `json:"total"`
	Todo    int      `json:"todo"`
	Filled  int      `json:"filled"`
	Skipped int      `json:"skipped"`
	Lines   []string `json:"lines"`
}

// QRStartInfo 是发起扫码登录返回的二维码矩阵与状态。
type QRStartInfo struct {
	Phase    string   `json:"phase"`
	URL      string   `json:"url"`
	QRMatrix []string `json:"qr_matrix"`
	QRSize   int      `json:"qr_size"`
	QRNote   string   `json:"qr_note"`
	Text     string   `json:"text"`
}

// QRPollInfo 是轮询扫码进度的结果。
type QRPollInfo struct {
	Phase  string `json:"phase"`
	Status *int   `json:"status"`
	Text   string `json:"text"`
	URL    string `json:"url"`
}

// Service 提供森空岛登录态查询、账号切换、扫码登录与名册拉取。
type Service struct{}

// NewService 返回默认 account 服务实例。
func NewService() *Service { return &Service{} }

func (s *Service) Ping(ctx context.Context) (*PingInfo, error) {
	b, err := runtimeenv.NewBridgeClient()
	if err != nil {
		return nil, err
	}
	resp, err := b.Call(ctx, "ping", 1, nil, 20*time.Second)
	if err != nil {
		return nil, err
	}
	return &PingInfo{
		Proto:     resp.Proto,
		Python:    resp.Python,
		UID:       resp.UID,
		CredState: resp.CredState,
	}, nil
}

func (s *Service) ListAccounts(ctx context.Context) (*AccountsInfo, error) {
	b, err := runtimeenv.NewBridgeClient()
	if err != nil {
		return nil, err
	}
	resp, err := b.Call(ctx, "accounts", 1, nil, 30*time.Second)
	if err != nil {
		return nil, err
	}
	return &AccountsInfo{
		Current: resp.Current,
		GameUID: resp.GameUID,
		Rows:    resp.Accounts,
	}, nil
}

func (s *Service) Activate(ctx context.Context, uid string) error {
	b, err := runtimeenv.NewBridgeClient()
	if err != nil {
		return err
	}
	_, err = b.Call(ctx, "activate", 1, map[string]any{"uid": uid}, 30*time.Second)
	return err
}

func (s *Service) Logout(ctx context.Context) error {
	b, err := runtimeenv.NewBridgeClient()
	if err != nil {
		return err
	}
	_, err = b.Call(ctx, "logout", 1, nil, 30*time.Second)
	return err
}

func (s *Service) FillAccounts(ctx context.Context) (*FillResult, error) {
	b, err := runtimeenv.NewBridgeClient()
	if err != nil {
		return nil, err
	}
	resp, err := b.Call(ctx, "fill_accounts", 1, nil, 180*time.Second)
	if err != nil {
		return nil, err
	}
	return &FillResult{
		Total:   resp.Total,
		Todo:    resp.Todo,
		Filled:  resp.Filled,
		Skipped: resp.Skipped,
		Lines:   resp.Lines,
	}, nil
}

func (s *Service) FetchRoster(ctx context.Context) (*RosterData, error) {
	b, err := runtimeenv.NewBridgeClient()
	if err != nil {
		return nil, err
	}
	resp, err := b.Call(ctx, "roster", 1, nil, 60*time.Second)
	if err != nil {
		return nil, err
	}
	return &RosterData{
		Source:    resp.Source,
		Complete:  resp.Complete,
		Note:      resp.Note,
		Count:     resp.Count,
		Operators: resp.Operators,
		Path:      resp.Path,
	}, nil
}

func (s *Service) LoginStartOnce(ctx context.Context) (*QRStartInfo, error) {
	b, err := runtimeenv.NewBridgeClient()
	if err != nil {
		return nil, err
	}
	resp, err := b.Call(ctx, "login_start", 1, nil, 30*time.Second)
	if err != nil {
		return nil, err
	}
	return &QRStartInfo{
		Phase:    resp.Phase,
		URL:      resp.URL,
		QRMatrix: resp.QRMatrix,
		QRSize:   resp.QRSize,
		QRNote:   resp.QRNote,
		Text:     resp.Text,
	}, nil
}

func (s *Service) LoginPollOnce(ctx context.Context) (*QRPollInfo, error) {
	b, err := runtimeenv.NewBridgeClient()
	if err != nil {
		return nil, err
	}
	resp, err := b.Call(ctx, "login_poll", 1, nil, 30*time.Second)
	if err != nil {
		return nil, err
	}
	return &QRPollInfo{
		Phase:  resp.Phase,
		Status: resp.Status,
		Text:   resp.Text,
		URL:    resp.URL,
	}, nil
}

// SortByLevelDesc 按精英、等级降序（同级按 char_id 升序）稳定排序干员列表。
func SortByLevelDesc(ops []RosterOperator) {
	sort.SliceStable(ops, func(i, j int) bool {
		a, b := ops[i], ops[j]
		if a.Elite != b.Elite {
			return a.Elite > b.Elite
		}
		if a.Level != b.Level {
			return a.Level > b.Level
		}
		return a.CharID < b.CharID
	})
}
