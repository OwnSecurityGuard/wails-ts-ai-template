package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"{{.ModulePath}}/internal/ai"
)

// runtimeLogName 固定文件名：与 startup-error.log 同目录，排查时不用猜路径。
// 追加写而不是覆盖：运行期错误可能有多条，最后一条不能把前面的现场冲掉。
const runtimeLogName = "runtime.log"

// runtimeLogger 是运行期错误的诊断落点。生产构建是 GUI 子系统，stderr 没人看；
// Wails 的 Logger 在非 debug 构建里也会丢弃，所以直接用标准库 slog 写一行一条的 JSON。
type runtimeLogger struct {
	log  *slog.Logger
	file *os.File
}

func newRuntimeLogger(dataDir string) *runtimeLogger {
	f, err := os.OpenFile(filepath.Join(dataDir, runtimeLogName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		// 与 failfast.go 同口径：诊断设施自己失败不该拖垮主流程。
		return &runtimeLogger{log: slog.New(slog.NewJSONHandler(io.Discard, nil))}
	}
	return &runtimeLogger{log: slog.New(slog.NewJSONHandler(f, nil)), file: f}
}

func (l *runtimeLogger) aiError(ee ai.ErrorEvent) {
	if l == nil || l.log == nil {
		return
	}
	// Msg 直接当 slog 的 message：默认 handler 把它写在 "msg" 键上，
	// 再塞一个同名 attr 会产生重复的 JSON 键。事件名和码走各自的字段。
	l.log.Info(ee.Msg, "event", ai.EventError, "code", ee.Code, "sessionId", ee.SessionID)
}

func (l *runtimeLogger) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	return l.file.Close()
}
