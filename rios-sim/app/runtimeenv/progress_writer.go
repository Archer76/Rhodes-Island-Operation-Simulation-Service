package runtimeenv

import (
	"bytes"
	"encoding/json"
	"io"
	"sync"

	"rios-sim/progress"
)

// ProgressWriter 解析引擎 stderr 上的 solve_progress 事件流，并保留有界诊断尾部。
type ProgressWriter struct {
	mu        sync.Mutex
	pending   []byte
	tail      []byte
	requestID int
	emit      func(progress.Snapshot)
}

// NewProgressWriter 创建绑定指定 requestID 的流式进度解析器。
func NewProgressWriter(requestID int, emit func(progress.Snapshot)) *ProgressWriter {
	return &ProgressWriter{requestID: requestID, emit: emit}
}

func (w *ProgressWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pending = append(w.pending, p...)
	for {
		i := bytes.IndexByte(w.pending, '\n')
		if i < 0 {
			break
		}
		line := w.pending[:i]
		var event struct {
			Type     string            `json:"type"`
			Progress progress.Snapshot `json:"progress"`
		}
		if json.Unmarshal(line, &event) == nil && event.Type == "solve_progress" {
			if event.Progress.RequestID == w.requestID && w.emit != nil {
				w.emit(event.Progress)
			}
		} else {
			w.tail = append(w.tail, line...)
			w.tail = append(w.tail, '\n')
		}
		w.pending = w.pending[i+1:]
	}
	if len(w.pending) > 1<<20 {
		w.tail = append(w.tail, w.pending...)
		w.pending = nil
	}
	if len(w.tail) > 8192 {
		w.tail = append([]byte(nil), w.tail[len(w.tail)-8192:]...)
	}
	return len(p), nil
}

// Diagnostic 返回非进度诊断日志的尾部文本。
func (w *ProgressWriter) Diagnostic() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return string(append(append([]byte(nil), w.tail...), w.pending...))
}

var _ io.Writer = (*ProgressWriter)(nil)
