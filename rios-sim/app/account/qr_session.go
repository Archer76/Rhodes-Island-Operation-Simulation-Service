package account

import (
	"time"

	"rios-sim/app/runtimeenv"
)

// QRLoginSession 封装常驻桥进程，确保 login_start 与多次 login_poll 落在同一后台会话中。
type QRLoginSession struct {
	inner *runtimeenv.BridgeSession
}

// NewQRLoginSession 启动一条独立的扫码登录常驻会话。
func (s *Service) NewQRLoginSession() (*QRLoginSession, error) {
	sess, err := runtimeenv.NewBridgeSession()
	if err != nil {
		return nil, err
	}
	return &QRLoginSession{inner: sess}, nil
}

// Start 在常驻会话内发起扫码，返回二维码矩阵。
func (q *QRLoginSession) Start(timeout time.Duration) (*QRStartInfo, error) {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	resp, err := q.inner.Call("login_start", nil, timeout)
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

// Poll 在同一常驻会话内轮询扫码进度。
func (q *QRLoginSession) Poll(timeout time.Duration) (*QRPollInfo, error) {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	resp, err := q.inner.Call("login_poll", nil, timeout)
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

// Close 关闭常驻会话并回收子进程。
func (q *QRLoginSession) Close() error {
	if q == nil || q.inner == nil {
		return nil
	}
	return q.inner.Close()
}
