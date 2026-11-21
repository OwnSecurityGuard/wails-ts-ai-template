package store

import (
	"regexp"
	"sort"
	"testing"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store/model"
)

func TestSeedDefaultsIsIdempotent(t *testing.T) {
	s := newTestStore(t)

	first, err := s.Settings.All()
	if err != nil {
		t.Fatalf("All(): %v", err)
	}
	if len(first) != len(defaults) {
		t.Errorf("默认键 = %d 个, want %d", len(first), len(defaults))
	}
	// 再建一次（同一库）不应覆盖用户改过的值。
	if err := s.Settings.Set(model.KeyLanguage, "en-US"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := s.Settings.SeedDefaults(); err != nil {
		t.Fatalf("二次 SeedDefaults: %v", err)
	}
	got, err := s.Settings.Get(model.KeyLanguage)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != "en-US" {
		t.Errorf("二次 seed 后 language = %q, want en-US（seed 把用户设置冲回了默认值）", got)
	}
	untouched, err := s.Settings.Get(model.KeyAIModel)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if untouched != model.DefaultModel {
		t.Errorf("没被改过的键 = %q, want %q", untouched, model.DefaultModel)
	}
}

func TestSetOverwritesAndGetMissingIsEmpty(t *testing.T) {
	s := newTestStore(t)

	if err := s.Settings.Set(model.KeyLanguage, "en-US"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, err := s.Settings.Get(model.KeyLanguage)
	if err != nil || got != "en-US" {
		t.Fatalf("Get = %q,%v; want en-US", got, err)
	}

	missing, err := s.Settings.Get("no.such.key")
	if err != nil {
		t.Fatalf("读不存在的键不该报错: %v", err)
	}
	if missing != "" {
		t.Errorf("missing = %q, want empty", missing)
	}
}

func TestSetRejectsUnknownKey(t *testing.T) {
	s := newTestStore(t)

	err := s.Settings.Set("evil.key", "x")
	if err == nil || CodeOf(err) != "settings.invalid_key" {
		t.Fatalf("Set(未知键) err = %v, want settings.invalid_key", err)
	}
}

func TestSetEmptyValueActuallyClears(t *testing.T) {
	s := newTestStore(t)

	if err := s.Settings.Set(model.KeyAIModel, ""); err != nil {
		t.Fatalf("Set(空值): %v", err)
	}
	got, err := s.Settings.Get(model.KeyAIModel)
	if err != nil || got != "" {
		t.Errorf("清空后 Get = %q,%v; want 空字符串", got, err)
	}
}

func TestAllIsSortedByKey(t *testing.T) {
	s := newTestStore(t)

	rows, err := s.Settings.All()
	if err != nil {
		t.Fatalf("All(): %v", err)
	}
	var keys []string
	for _, row := range rows {
		keys = append(keys, row.Key)
	}
	if !sort.StringsAreSorted(keys) {
		t.Errorf("All() 行序 = %v，未按 key 排序（map 插入顺序会让前端设置页每次启动随机排序）", keys)
	}
}

// defaults 就是"密钥永不入库"那条线：Set 只认它，所以它一旦出现密钥类键名，
// 模板用户就会被教成把 secret 明文写进 SQLite。
func TestDefaultsWhitelistCarriesNoSecretKeys(t *testing.T) {
	secretish := regexp.MustCompile(`(?i)api.?key|secret|token|password|credential`)
	for key := range defaults {
		if secretish.MatchString(key) {
			t.Errorf("defaults 含疑似密钥键名 %q：AI 密钥只能来自 WAILS_AI_API_KEY 环境变量", key)
		}
	}
}

// 事务的回滚要能用"另一笔写真的失败了"来证明。这里用白名单拒绝当失败源：
// 三个键里最后一个非法，前两个已经在事务里写过了——如果 SetAll 不是事务，
// 它们会留在库里。非法键排在最后是 sort 保证的（"ui.languageX" > 两个 "ai.*"），
// 别依赖 map 迭代顺序，那是随机的。
//
// 这条测的是"有没有 Begin"，不是"有没有写 Rollback"：实测把 SetAll 里三处显式
// session.Rollback() 全删掉，这条照样绿——xorm 的 Session.Close() 会对没提交的事务
// 补一次回滚（session.go:158-163）。显式 Rollback 留着是为了读的人一眼看见失败出口，
// 别把这条测试当成"显式回滚被覆盖了"的证据。
func TestSetAllRollsBackOnUnknownKey(t *testing.T) {
	s := newTestStore(t)
	before, err := s.Settings.Get(model.KeyAIBaseURL)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if before != model.DefaultBaseURL {
		t.Fatalf("前置条件坏了：默认值 = %q, want %q", before, model.DefaultBaseURL)
	}
	err = s.Settings.SetAll(map[string]string{
		model.KeyAIBaseURL: "https://rolled-back",
		model.KeyAIModel:   "also-rolled-back",
		"ui.languageX":     "zh-CN",
	})
	if apperr.Code(err) != apperr.SettingsInvalid {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.SettingsInvalid)
	}
	for k, want := range map[string]string{model.KeyAIBaseURL: model.DefaultBaseURL, model.KeyAIModel: model.DefaultModel} {
		got, gerr := s.Settings.Get(k)
		if gerr != nil {
			t.Fatalf("Get(%s): %v", k, gerr)
		}
		if got != want {
			t.Errorf("%s = %q, want %q（事务没回滚）", k, got, want)
		}
	}
}

func TestSetAllWritesEveryKey(t *testing.T) {
	s := newTestStore(t)
	if err := s.Settings.SetAll(map[string]string{
		model.KeyAIBaseURL: "https://x", model.KeyAIModel: "m", model.KeyAITemp: "0.1", model.KeyAIContextN: "5",
	}); err != nil {
		t.Fatalf("SetAll: %v", err)
	}
	for k, want := range map[string]string{
		model.KeyAIBaseURL: "https://x", model.KeyAIModel: "m", model.KeyAITemp: "0.1", model.KeyAIContextN: "5",
	} {
		got, err := s.Settings.Get(k)
		if err != nil || got != want {
			t.Errorf("Get(%s) = %q,%v, want %q", k, got, err, want)
		}
	}
}

// 库里那行被手工删掉时 SetAll 要能补插（Set 的 insert-if-missing 语义得跟着继承过来）。
func TestSetAllInsertsMissingRow(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.engine.Where("`key` = ?", model.KeyAIModel).Delete(new(model.Setting)); err != nil {
		t.Fatalf("准备：删行失败 %v", err)
	}
	if err := s.Settings.SetAll(map[string]string{model.KeyAIModel: "fresh"}); err != nil {
		t.Fatalf("SetAll: %v", err)
	}
	got, err := s.Settings.Get(model.KeyAIModel)
	if err != nil || got != "fresh" {
		t.Fatalf("Get = %q,%v, want \"fresh\"", got, err)
	}
}

func TestSetAllEmptyMapIsNoOp(t *testing.T) {
	s := newTestStore(t)
	if err := s.Settings.SetAll(map[string]string{}); err != nil {
		t.Fatalf("空 map 想要 nil，得到 %v", err)
	}
}
