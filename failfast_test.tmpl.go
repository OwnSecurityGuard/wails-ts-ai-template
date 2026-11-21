package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"{{.ModulePath}}/internal/apperr"
)

// 文本形状是实测锚点：注入一（app.db-wal 被占成目录）在当前 log.Fatalf 版本下
// 打出的就是 "database init failed (db.init_failed): unable to open database file (526)"。
// 改成 exitFail 以后这句必须一字不变，否则 README 的排查表就指错了。
func TestFormatStartupErrorWithCode(t *testing.T) {
	got := formatStartupError("database init failed", apperr.New(apperr.DBInitFailed, "boom"))
	want := "database init failed (db.init_failed): boom"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFormatStartupErrorWithoutCode(t *testing.T) {
	got := formatStartupError("config", errors.New("no such dir"))
	if got != "config: no such dir" {
		t.Fatalf("got %q, want %q", got, "config: no such dir")
	}
}

func TestWriteStartupLogLandsInDataDir(t *testing.T) {
	dir := t.TempDir()
	if err := writeStartupLog(dir, "boom (db.init_failed)"); err != nil {
		t.Fatalf("writeStartupLog: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "startup-error.log"))
	if err != nil {
		t.Fatalf("读不回日志: %v", err)
	}
	// 整文件比对而不是 Contains：写进去的就该只有这一句加一个换行。
	// Contains 会让"多写了一条"或"少了换行"这两种回归静默通过。
	if string(raw) != "boom (db.init_failed)\n" {
		t.Errorf("日志内容 = %q, want %q", raw, "boom (db.init_failed)\n")
	}
}

// config.Load() 自己失败时 DataDir 是空串（Config{} 零值）。这不是边缘情况：
// 注入二（$XDG/{{.BinaryName}} 是普通文件）就走这条路，实测退出码 1。
func TestWriteStartupLogSkipsEmptyDataDir(t *testing.T) {
	if err := writeStartupLog("", "boom"); err != nil {
		t.Fatalf("dataDir 为空应跳过写文件，得到 err = %v", err)
	}
}

// 日志写不下去只降级成"只有 stderr"，不能 panic、不能改退出码。
func TestWriteStartupLogReturnsErrorUnderRegularFile(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("准备阻断文件: %v", err)
	}
	if err := writeStartupLog(filepath.Join(blocker, "sub"), "boom"); err == nil {
		t.Fatal("父路径是普通文件时想要 error，得到 nil")
	}
}
