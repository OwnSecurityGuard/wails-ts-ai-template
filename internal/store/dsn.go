package store

import (
	"path/filepath"
	"strings"
)

// file: 打头的串会被 modernc 整条交给 sqlite3_open_v2 当 URI 解析
// （conn.go 以首个 ? 切分、driver.go 说明 file: 名原样透传），SQLite 会对路径做
// 百分号解码并把 # 当片段截断。实测：路径含 "%41" 会静默打开 wAx.db，含 "#"
// 会静默打开被截断的 "da"。所以这三个字符必须先转义，否则用户目录名里带它们
// 就会出现无人察觉的分库。
var uriPathEscaper = strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23")

// dsn 组装 sqlite 连接串。WAL 让读不阻塞写，busy_timeout 避免并发下直接报错，
// foreign_keys 必须显式开启（sqlite 默认关）。
//
// 实测结论（Task 5，探针已验证并删除）：Windows 绝对路径自带盘符冒号，与 URI 的
// scheme 分隔符同形，存在歧义。在当前 go.mod 锁定的版本下，裸路径
// file:<盘符>/<路径>?_pragma=（bare）与三斜线 file:///<盘符>/<路径>?_pragma=（uri）
// 两种写法都能连库，且三个 pragma 全部生效：PRAGMA journal_mode 返回 "wal"、
// PRAGMA foreign_keys 返回 "1"（两者在各自独立库文件上分别实测通过）。
// 模板选用更短的 bare；uri 是可用的备选形式。
func dsn(path string) string {
	const pragmas = "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	return "file:" + uriPathEscaper.Replace(filepath.ToSlash(path)) + "?" + pragmas
}
