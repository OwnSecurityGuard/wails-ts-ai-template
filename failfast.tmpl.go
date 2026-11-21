package main

import (
	"fmt"
	"os"
	"path/filepath"

	"{{.ModulePath}}/internal/apperr"
)

// startupLogName 固定文件名：模板用户的库可能被占、目录可能没权限，
// 排查表要能指着这一个名字说"去看它"。
const startupLogName = "startup-error.log"

// formatStartupError 让 stderr 与日志文件拿到同一句文本，
// 有 apperr 码就附在标签后面（保持 log.Fatalf 时期的形状）。
func formatStartupError(label string, err error) string {
	if code := apperr.Code(err); code != "" {
		return fmt.Sprintf("%s (%s): %v", label, code, err)
	}
	return fmt.Sprintf("%s: %v", label, err)
}

// writeStartupLog 尽力而为。dataDir 为空（config 阶段就失败，还不知道往哪写）时返回 nil 跳过。
// 覆盖而不是追加：文件名固定，读的人要一眼看到"最后一次启动为什么失败"，
// 而不是在一堆历史里挑最近那条。
func writeStartupLog(dataDir, msg string) error {
	if dataDir == "" {
		return nil
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dataDir, startupLogName), []byte(msg+"\n"), 0o600)
}

// exitFail 是启动路径上唯一的失败出口：stderr + 日志文件 + 退出码 1。
// 写日志失败不改变退出码——启动失败的现场不该因为附带的日志再崩一次。
func exitFail(dataDir, label string, err error) {
	msg := formatStartupError(label, err)
	fmt.Fprintln(os.Stderr, msg)
	_ = writeStartupLog(dataDir, msg)
	os.Exit(1)
}
