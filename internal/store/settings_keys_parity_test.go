package store

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 前端 src/lib/settings-keys.ts 里的键串必须与 defaults 白名单逐条对上。
// 少一条：设置页存进去被 SettingsRepo.Set 挡成 settings.invalid_key（运行期才看得见）；
// 多一条：前端持有一个库根本不认的键，哪天白名单放宽就静默写错地方。
// 这条比前端测试便宜，是因为 defaults 是包内私有变量——只有 package store 的自己看得见。
func TestFrontendSettingKeysMatchWhitelist(t *testing.T) {
	const path = "../../frontend/src/lib/settings-keys.ts"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s 失败（前端文件改名或挪走了？）：%v", path, err)
	}
	text := string(raw)

	start := strings.Index(text, "export const SettingKeys")
	if start < 0 {
		t.Fatalf("%s 里找不到 export const SettingKeys —— 常量名或组织方式变了要同步改这个测试", path)
	}
	// 只看 SettingKeys 这一块：SettingDefaults 放的是默认值不是键，扫进来会把
	// "https://api.openai.com/v1" 里的点当键名分隔符误判。
	end := strings.Index(text[start:], "export const SettingDefaults")
	if end < 0 {
		t.Fatalf("%s 里 SettingKeys 之后找不到 SettingDefaults，截取范围失败", path)
	}
	block := text[start : start+end]

	for key := range defaults {
		if !strings.Contains(block, `"`+key+`"`) {
			t.Errorf("前端 settings-keys.ts 缺设置键：%s", key)
		}
	}

	// 反方向：TS 里出现的每个 "xxx.yyy" 形状都得在白名单里。
	pattern := regexp.MustCompile(`"([a-z_]+\.[a-z_]+)"`)
	found := map[string]bool{}
	for _, m := range pattern.FindAllStringSubmatch(block, -1) {
		found[m[1]] = true
		if _, known := defaults[m[1]]; !known {
			t.Errorf("前端 settings-keys.ts 有库里不存在的键：%s", m[1])
		}
	}

	// 数量相等才算对上：上面两个循环各自能漏（重复键、或者少一个又被正则吞掉）。
	var keys []string
	for k := range found {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) != len(defaults) {
		t.Errorf("前端有 %d 个键 %v，库里白名单有 %d 个", len(keys), keys, len(defaults))
	}
}
