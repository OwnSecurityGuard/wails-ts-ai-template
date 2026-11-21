package store

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDSNShape(t *testing.T) {
	got := dsn(filepath.Join(t.TempDir(), "app.db"))
	if !strings.HasPrefix(got, "file:") {
		t.Errorf("dsn = %q, want file: prefix", got)
	}
	// 断言带分隔符的组合形式：只查 "busy_timeout(5000)" 这类裸子串时，把 "?" 删掉
	// 也能全绿，而 pragma 会整批失效（pragma 段会被当成路径的一部分）。
	for _, want := range []string{
		"?_pragma=busy_timeout(5000)",
		"&_pragma=journal_mode(WAL)",
		"&_pragma=foreign_keys(1)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("dsn = %q, missing %q", got, want)
		}
	}
	if strings.Contains(got, "\\") {
		t.Errorf("dsn = %q, 反斜杠未转正斜线", got)
	}
}

// TestDSNEscapesURISigils 钉住 URI 转义：% ? # 都必须变成百分号编码，且整条串只剩
// 一个 "?"（pragma 分隔符）——多出来的 "?" 意味着路径被 SQLite 提前截断。
func TestDSNEscapesURISigils(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"percent", filepath.FromSlash("/tmp/w%41x/app.db"), "w%2541x/app.db"},
		{"hash", filepath.FromSlash("/tmp/da#ta/app.db"), "da%23ta/app.db"},
		{"question", filepath.FromSlash("/tmp/what?/app.db"), "what%3F/app.db"},
	} {
		got := dsn(tc.in)
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s: dsn(%q) = %q, want to contain %q", tc.name, tc.in, got, tc.want)
		}
		if strings.Count(got, "?") != 1 {
			t.Errorf("%s: dsn(%q) = %q, 应只有一个 ?（分隔符）", tc.name, tc.in, got)
		}
	}
}
