package store

import (
	"path/filepath"
	"testing"
)

func TestNewCreatesAllTables(t *testing.T) {
	s := newTestStore(t)

	for _, table := range []string{"setting", "chat_session", "chat_message", "demo_item"} {
		ok, err := s.engine.IsTableExist(table)
		if err != nil {
			t.Fatalf("IsTableExist(%s): %v", table, err)
		}
		if !ok {
			t.Errorf("表 %s 未建出", table)
		}
	}
}

func TestNewActuallyAppliesPragmas(t *testing.T) {
	s := newTestStore(t)

	// 用 Query 不用 QueryInterface：engine.go:1199 的 QueryInterface 返回
	// []map[string]any，对 any 直接 string(v) 编译不过（Task 5 实测踩过）。
	// Query 返回 []map[string][]byte，string(v) 才是原始字节文本。
	//
	// journal_mode 之外还要点名 foreign_keys：dsn.go 里那条 pragma 是"必须显式开启
	// （sqlite 默认关）"写的，计划一的交付表也承诺"WAL/foreign_keys 真生效"。
	// dsn_test.go 只钉了连接串的文本形态，pragma 是否被驱动吃到只有这里能证明。
	for pragma, want := range map[string]string{"journal_mode": "wal", "foreign_keys": "1"} {
		rows, err := s.engine.Query("PRAGMA " + pragma)
		if err != nil {
			t.Fatalf("pragma %s: %v", pragma, err)
		}
		if len(rows) != 1 {
			t.Fatalf("PRAGMA %s 返回 %d 行，want 1 行", pragma, len(rows))
		}
		for _, v := range rows[0] {
			if got := string(v); got != want {
				t.Fatalf("%s = %q, want %q（DSN pragma 没生效）", pragma, got, want)
			}
		}
	}
}

func TestNewRejectsBadPath(t *testing.T) {
	// 指向一个不存在的父目录：建库必须失败并返回 apperr 码，而不是半死状态。
	// 不用盘符路径：POSIX 下反斜杠只是普通文件名字符，Linux 实测 SQLite 会在
	// cwd 建出名为 Z:\definitely\not\here\app.db 的库并返回成功，既断言不到
	// 失败又污染包源码目录。不存在的父目录在所有平台都必然打不开。
	_, err := New(filepath.Join(t.TempDir(), "no-such-dir", "app.db"))
	if err == nil {
		t.Fatal("期望建库失败")
	}
	if CodeOf(err) != "db.init_failed" {
		t.Errorf("CodeOf(err) = %q, want db.init_failed", CodeOf(err))
	}
}
