package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"{{.ModulePath}}/internal/apperr"
)

// locales 目录相对包目录（internal/service）向上两级到仓库根。
// 这条路径本身就是契约：前端资源树挪位置，这个测试会立刻红，
// 而不是等到用户在界面上看到 "errors:db.not_found" 这种裸键。
const localesDir = "../../frontend/src/i18n/locales"

func readFlatLocale(t *testing.T, lang, ns string) map[string]string {
	t.Helper()
	path := filepath.Join(localesDir, lang, ns+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s 失败（前端资源树路径变了吗？）：%v", path, err)
	}
	// keySeparator 在前端被关掉了（Task 24 的 i18n/index.ts），
	// 所以资源文件一律扁平；这里必须解成 map[string]string，
	// 一旦有人嵌套，解 "db" 会拿到对象而不是字符串，当场失败。
	var out map[string]string
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s 不是扁平的字符串表：%v", path, err)
	}
	return out
}

func TestEveryErrorCodeHasLocaleText(t *testing.T) {
	codes := apperr.AllCodes()
	for _, lang := range []string{"zh-CN", "en-US"} {
		table := readFlatLocale(t, lang, "errors")
		for _, code := range codes {
			if table[code] == "" {
				t.Errorf("%s 缺错误码文案：%s", lang, code)
			}
		}
		// 反向也要比：留着的死键会让人以为"这个码还在用"。
		for key := range table {
			if !contains(codes, key) {
				t.Errorf("%s 的 errors.json 有不在码表里的键：%s", lang, key)
			}
		}
		if len(table) != len(codes) {
			t.Errorf("%s errors.json 有 %d 键，码表有 %d 个", lang, len(table), len(codes))
		}
	}
}

// 语言目录必须与 supportedLangs 一一对应：多一个目录 = 前端能切到一个 Go 不认的语言，
// 少一个目录 = Go 允许 SetLanguage 到一个没有资源的前端。两种都是白屏级故障。
func TestLocaleDirsMatchSupportedLangs(t *testing.T) {
	entries, err := os.ReadDir(localesDir)
	if err != nil {
		t.Fatalf("读 %s 失败：%v", localesDir, err)
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	sort.Strings(dirs)

	var want []string
	for lang := range supportedLangs {
		want = append(want, lang)
	}
	sort.Strings(want)

	if len(dirs) != len(want) {
		t.Fatalf("locales 目录 %v 与 supportedLangs %v 数量不一致", dirs, want)
	}
	for i := range dirs {
		if dirs[i] != want[i] {
			t.Errorf("第 %d 个不匹配：目录 %q，Go %q", i, dirs[i], want[i])
		}
	}
}

func contains(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}
	return false
}
