package store

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 前端 features/database/columns.ts 里 SORT_KEYS 的右值，必须逐个落在 sortable 白名单里。
// 为什么要这条门：ListQuery.sort 走的是 ORDER BY，收的是**库列名（snake_case）**，
// 而 JSON 字段名是驼峰（createdAt）。前端传错一个字母的后果是运行期一条
// validation.failed——点列头时才看得见，编译期与 vitest 都不会响。
// 这条比前端测试便宜，也因为 sortable 是包内私有变量，只有 package store 的自己读得到。
func TestFrontendSortKeysMatchSortableWhitelist(t *testing.T) {
	const path = "../../frontend/src/features/database/columns.ts"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s 失败（前端文件改名或挪走了？）：%v", path, err)
	}
	text := string(raw)

	start := strings.Index(text, "export const SORT_KEYS")
	if start < 0 {
		t.Fatalf("%s 里找不到 export const SORT_KEYS —— 常量名或组织方式变了要同步改这个测试", path)
	}
	end := strings.Index(text[start:], "} as const")
	if end < 0 {
		t.Fatalf("%s 里 SORT_KEYS 之后找不到 `} as const`，截取范围失败", path)
	}
	block := text[start : start+end]

	// 只取冒号右边的值：左边的键（createdAt）是驼峰，本来就不该进 ORDER BY。
	pattern := regexp.MustCompile(`:\s*"([a-z_]+)"`)
	found := map[string]bool{}
	for _, m := range pattern.FindAllStringSubmatch(block, -1) {
		found[m[1]] = true
		if !sortable[m[1]] {
			t.Errorf("前端 SORT_KEYS 有库里不许排的列：%s", m[1])
		}
	}
	for key := range sortable {
		if !found[key] {
			t.Errorf("前端 SORT_KEYS 缺库里的可排序列：%s", key)
		}
	}

	// 数量相等才算对上：上面两个循环各自能漏（重复值、或白名单多一列又被前端漏掉）。
	keys := make([]string, 0, len(found))
	for k := range found {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) != len(sortable) {
		t.Errorf("前端有 %d 个排序键 %v，库里白名单有 %d 个", len(keys), keys, len(sortable))
	}
}
