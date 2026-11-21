package service

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store"
	"{{.ModulePath}}/internal/store/model"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.New(filepath.Join(t.TempDir(), "svc.db"))
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("store.Close: %v", err)
		}
	})
	return s
}

// 服务层的错误只有两种下场：nil 或携带 apperr 码的 *apperr.Error 本体。
// 被 fmt.Errorf("%w") 包裹后动态类型是未导出的 wrapError，json.Marshal 得到 {}，
// 前端只能看到一个空对象（apperr_test.go 的 TestWireFormKeepsCodeOnlyForUnwrappedError 钉的就是这条）。
func assertWireCode(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("err = nil, want code %q", want)
	}
	if got := store.CodeOf(err); got != want {
		t.Fatalf("CodeOf(err) = %q, want %q", got, want)
	}
	body, mErr := json.Marshal(err)
	if mErr != nil {
		t.Fatalf("json.Marshal(err): %v", mErr)
	}
	if !strings.Contains(string(body), `"Code":"`+want+`"`) {
		t.Errorf("过 Wails 边界后错误体 = %s, want 含 \"Code\":%q", body, want)
	}
}

func TestSetLanguageValidatesCode(t *testing.T) {
	svc := NewSettingsService(newStore(t))

	if err := svc.SetLanguage("en-US"); err != nil {
		t.Fatalf("en-US 应通过: %v", err)
	}
	got, err := svc.Language()
	if err != nil {
		t.Fatalf("Language: %v", err)
	}
	if got != "en-US" {
		t.Errorf("Language = %q, want en-US", got)
	}
	// 前端 locales 目录只提供 zh-CN 与 en-US 两个语言包，其他值一律挡掉：
	// 传进去会让应用选中一个根本不存在的语言包。
	assertWireCode(t, svc.SetLanguage("fr-FR"), "settings.invalid_key")
}

// 校验用 TrimSpace、落库存原值会分叉：实测（改动前）SetAIConfig(BaseURL:"  https://x  ",
// Model:" m ") 能过校验，而 AIConfig() 读回 "  https://x  " / " m "。
// 前后带空格的 URL 是计划二发 HTTP 请求时的隐性失败点，所以校验什么就存什么。
func TestSetAIConfigStoresTrimmedValues(t *testing.T) {
	svc := NewSettingsService(newStore(t))
	in := AIConfig{BaseURL: "  https://x.test/v1  ", Model: "\tm\n", Temperature: 0.5, ContextN: 8, Timeout: 60}
	if err := svc.SetAIConfig(in); err != nil {
		t.Fatalf("SetAIConfig: %v", err)
	}
	got, err := svc.AIConfig()
	if err != nil {
		t.Fatalf("AIConfig: %v", err)
	}
	want := AIConfig{BaseURL: "https://x.test/v1", Model: "m", Temperature: 0.5, ContextN: 8, Timeout: 60}
	if got != want {
		t.Errorf("读回 = %q / %q, want 去空白后的 %q / %q", got.BaseURL, got.Model, want.BaseURL, want.Model)
	}
}

func TestAIConfigRoundTrip(t *testing.T) {
	svc := NewSettingsService(newStore(t))

	in := AIConfig{BaseURL: "https://x.test/v1", Model: "m", Temperature: 0.3, ContextN: 8, Timeout: 60}
	if err := svc.SetAIConfig(in); err != nil {
		t.Fatalf("SetAIConfig: %v", err)
	}
	cfg, err := svc.AIConfig()
	if err != nil {
		t.Fatalf("AIConfig: %v", err)
	}
	want := AIConfig{BaseURL: "https://x.test/v1", Model: "m", Temperature: 0.3, ContextN: 8, Timeout: 60}
	if cfg != want {
		t.Errorf("cfg = %+v, want %+v", cfg, want)
	}
}

// SetAIConfig 四个校验分支各自至少钉一条，且区间分支要测到边界两侧的"接受"侧：
// 变异测试实测过——把 ContextN 或必填字段的整个 if 块删掉，原来的 8 条服务测试全绿，
// 只有 2.5 这一个温度值有人管。边界值成对测（0/200/201、-0.1/0/2/2.5），
// 这样 `> 200` 写成 `>= 200`、`< 0` 写成 `<= 0` 这类翻转才会被抓到。
// 通过的用例不只断言 err == nil：还要读回 AIConfig() 比整个结构体，
// 确认"校验通过"真的把这套值落库了。
func TestSetAIConfigValidatesBranches(t *testing.T) {
	tests := []struct {
		name string
		in   AIConfig
	}{
		{"必填字段缺失：baseUrl 为空", AIConfig{BaseURL: "", Model: "m", Temperature: 0.5, ContextN: 8, Timeout: 60}},
		{"必填字段缺失：model 只有空白", AIConfig{BaseURL: "https://x.test", Model: "   ", Temperature: 0.5, ContextN: 8, Timeout: 60}},
		{"温度低于下界", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: -0.1, ContextN: 8, Timeout: 60}},
		{"温度高于上界", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 2.5, ContextN: 8, Timeout: 60}},
		{"上下文窗口为 0", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 0.5, ContextN: 0}},
		{"上下文窗口为负", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 0.5, ContextN: -1}},
		{"上下文窗口越上界", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 0.5, ContextN: 201}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewSettingsService(newStore(t))
			// 注释里那句"拒绝必须一次都不落库"要真钉住：四次 Set 不原子，
			// 挡下之后库里一个字都没动，前端才不用猜这次究竟写进去几格。
			// 拿拒绝前的读数当期望值，是为了不把默认常量的字面量抄进测试。
			before, err := svc.AIConfig()
			if err != nil {
				t.Fatalf("AIConfig（拒绝前）: %v", err)
			}
			assertWireCode(t, svc.SetAIConfig(tc.in), "validation.failed")
			after, err := svc.AIConfig()
			if err != nil {
				t.Fatalf("AIConfig（拒绝后）: %v", err)
			}
			if after != before {
				t.Errorf("被拒绝的提交 %+v 仍改动了库里的配置：%+v -> %+v", tc.in, before, after)
			}
		})
	}
}

func TestSetAIConfigAcceptsBoundaryValues(t *testing.T) {
	tests := []struct {
		name string
		in   AIConfig
	}{
		{"温度下界 0", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 0, ContextN: 8, Timeout: 60}},
		{"温度上界 2", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 2, ContextN: 8, Timeout: 60}},
		{"上下文窗口上界 200", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 0.5, ContextN: 200, Timeout: 60}},
		{"上下文窗口下界 1", AIConfig{BaseURL: "https://x.test", Model: "m", Temperature: 0.5, ContextN: 1, Timeout: 60}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewSettingsService(newStore(t))
			if err := svc.SetAIConfig(tc.in); err != nil {
				t.Fatalf("SetAIConfig(%+v): %v", tc.in, err)
			}
			got, err := svc.AIConfig()
			if err != nil {
				t.Fatalf("AIConfig: %v", err)
			}
			if got != tc.in {
				t.Errorf("读回 = %+v, want %+v", got, tc.in)
			}
		})
	}
}

// 库里 ai.temperature / ai.context_window 是自由文本：计划二的设置页允许用户清空，
// Set(key, "") 真能落库（Task 7 修好了 xorm 跳零值的坑），手工改库更能写出任意字符。
// 解析失败必须回落到 model 里的默认常量，不能让 ContextN 变成 0——
// 0 会让 RecentMessages 的 limit 走到兜底分支，界面上表现为"上下文窗口设置无效"却查不出原因。
func TestAIConfigFallsBackOnClearedOrCorruptValues(t *testing.T) {
	s := newStore(t)
	svc := NewSettingsService(s)

	for _, bad := range []string{"", "abc"} {
		if err := s.Settings.Set(model.KeyAITemp, bad); err != nil {
			t.Fatalf("Set(%q) temperature: %v", bad, err)
		}
		if err := s.Settings.Set(model.KeyAIContextN, bad); err != nil {
			t.Fatalf("Set(%q) contextWindow: %v", bad, err)
		}
		cfg, err := svc.AIConfig()
		if err != nil {
			t.Fatalf("AIConfig(%q): %v", bad, err)
		}
		if cfg.Temperature != 0.7 || cfg.ContextN != 20 {
			t.Errorf("坏值 %q 回落 = %+v, want temperature 0.7 / contextWindow 20", bad, cfg)
		}
	}
}

// strconv.ParseFloat 认 "NaN" / "+Inf" 这类字面量，但"解析成功"不等于"能用"：
// encoding/json 序列化不了非有限浮点数（实测报 json: unsupported value: NaN），
// 库里留一个这种值，AIConfig 这个绑定方法每次调用都失败——比回落成 0 坏得多。
func TestAIConfigFallsBackOnNonFiniteStoredValues(t *testing.T) {
	s := newStore(t)
	svc := NewSettingsService(s)

	for _, bad := range []string{"NaN", "nan", "+Inf", "-Inf"} {
		if err := s.Settings.Set(model.KeyAITemp, bad); err != nil {
			t.Fatalf("Set temperature %q: %v", bad, err)
		}
		cfg, err := svc.AIConfig()
		if err != nil {
			t.Fatalf("AIConfig 读到 %q: %v", bad, err)
		}
		if cfg.Temperature != 0.7 {
			t.Errorf("存 %q 后 Temperature = %v, want 回落 0.7", bad, cfg.Temperature)
		}
		if _, mErr := json.Marshal(cfg); mErr != nil {
			t.Errorf("AIConfig(%q) 的结果过不了序列化边界: %v", bad, mErr)
		}
	}
}

// 服务层是前端唯一能调的一层，设置全量导出是它最容易泄密口的一个方法：
// API Key 只允许待在环境变量/进程内存里（spec §6），一次 All() 就漏光了。
func TestSettingsDumpCarriesNoCredentials(t *testing.T) {
	s := newStore(t)
	svc := NewSettingsService(s)

	if err := svc.SetLanguage("en-US"); err != nil {
		t.Fatalf("SetLanguage: %v", err)
	}
	if err := svc.SetAIConfig(AIConfig{BaseURL: "https://x.test/v1", Model: "m", Temperature: 0.5, ContextN: 12}); err != nil {
		t.Fatalf("SetAIConfig: %v", err)
	}

	rows, err := svc.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("All() 返回空列表：SeedDefaults 没生效？")
	}
	secretish := regexp.MustCompile(`(?i)api.?key|secret|token|password|credential`)
	for _, row := range rows {
		if secretish.MatchString(row.Key) {
			t.Errorf("设置导出含疑似凭据键 %q（值 %q），API Key 不允许经 All() 到前端", row.Key, row.Value)
		}
	}
}

func TestStatsOverviewCounts(t *testing.T) {
	s := newStore(t)
	sessID, err := s.Chat.CreateSessionIn("s", "m", model.DefaultWorkspaceID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	// 第二个参数是消息 role，不是语言码。
	if _, err := s.Chat.AppendMessage(sessID, "user", "hi", ""); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if _, err := s.Chat.CreateSessionIn("s2", "m", model.DefaultWorkspaceID); err != nil {
		t.Fatalf("CreateSession#2: %v", err)
	}
	if err := s.Demo.CreateIn(&model.DemoItem{Name: "a", Price: 2, Quantity: 3}, model.DefaultWorkspaceID); err != nil {
		t.Fatalf("Create: %v", err)
	}

	dataDir := t.TempDir()
	svc := NewStatsService(s, dataDir)
	ov, err := svc.Overview(model.DefaultWorkspaceID)
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if ov.Sessions != 2 || ov.Messages != 1 || ov.ItemCount != 1 {
		t.Errorf("overview = %+v, want 2/1/1", ov)
	}
	if ov.ItemValue != 6 {
		t.Errorf("ItemValue = %v, want 6（单价×数量，spec 的库存口径）", ov.ItemValue)
	}
	if ov.DBDir != dataDir {
		t.Errorf("DBDir = %q, want %q", ov.DBDir, dataDir)
	}
}

// DemoService 是纯转发，但转发也要钉住两件事：
// 一是包在 service 层的错误仍然带码（repo 已经返回 *apperr.Error 本体，这里不能加一层 %w），
// 二是 Get 可达——spec §5 承诺 repo_demo 有 Get，前端编辑弹窗要用它取库里的当前值。
func TestDemoServicePassesThroughWithCodes(t *testing.T) {
	svc := NewDemoService(newStore(t))

	if err := svc.Create(&model.DemoItem{Name: "widget", Price: 1.5, Quantity: 2}, model.DefaultWorkspaceID); err != nil {
		t.Fatalf("Create: %v", err)
	}

	res, err := svc.List(store.ListQuery{Page: 1, Size: 10}, model.DefaultWorkspaceID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if res.Total != 1 || len(res.Items) != 1 {
		t.Fatalf("List = %+v, want 1 行", res)
	}
	id := res.Items[0].ID

	got, err := svc.Get(id, model.DefaultWorkspaceID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "widget" || got.Price != 1.5 {
		t.Errorf("Get = %+v", got)
	}
	_, err = svc.Get(4242, model.DefaultWorkspaceID)
	assertWireCode(t, err, "db.not_found")

	got.Quantity = 5
	if err := svc.Update(got, model.DefaultWorkspaceID); err != nil {
		t.Fatalf("Update: %v", err)
	}
	sum, err := svc.Summary(model.DefaultWorkspaceID)
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if sum.Count != 1 || sum.TotalQuantity != 5 || sum.TotalValue != 7.5 {
		t.Errorf("Summary = %+v, want count 1 / qty 5 / value 7.5", sum)
	}

	// 排序字段走不了占位参数，repo 靠白名单挡注入——码不能在这一层丢。
	if _, err := svc.List(store.ListQuery{Page: 1, Size: 10, Sort: "name; drop table"}, model.DefaultWorkspaceID); err == nil {
		t.Fatal("非法排序字段应被拒绝")
	} else {
		assertWireCode(t, err, "validation.failed")
	}

	n, err := svc.BatchDelete([]int64{id, 4242}, model.DefaultWorkspaceID)
	if err != nil {
		t.Fatalf("BatchDelete: %v", err)
	}
	if n != 1 {
		t.Errorf("BatchDelete = %d, want 1（不存在的 id 不计数也不报错）", n)
	}
	assertWireCode(t, svc.Delete(id, model.DefaultWorkspaceID), "db.not_found")
}

// bindgen 把 `*model.DemoItem` 的入参生成为 `Create(item: model$0.DemoItem | null)`
// （wails3 generate bindings 的实际产物），所以 null 是类型上合法的前端输入，不是假设。
// 没有守卫时它一路走到 repo 解引用 item.Name 并 panic，而 panic 过 Wails 边界只剩一条没码的错误。
func TestDemoServiceRejectsNilItem(t *testing.T) {
	svc := NewDemoService(newStore(t))
	assertWireCode(t, svc.Create(nil, model.DefaultWorkspaceID), "validation.failed")
	assertWireCode(t, svc.Update(nil, model.DefaultWorkspaceID), "validation.failed")
}

// 拒绝即不落库要在调用方看得见的地方钉一次：非法输入被校验挡下后，
// 四个键一个都不许变（Task 8 评审时期只有 store 层的"拒绝"断言，服务层没有）。
// AIConfig 可比较是因为它全是可比字段（string/float64/int）——加字段时记得这条还成立。
func TestSetAIConfigRejectionLeavesConfigUnchanged(t *testing.T) {
	s := newStore(t)
	svc := NewSettingsService(s)
	before, err := svc.AIConfig()
	if err != nil {
		t.Fatalf("AIConfig: %v", err)
	}
	err = svc.SetAIConfig(AIConfig{BaseURL: "https://no-write", Model: "", Temperature: 0.5, ContextN: 8, Timeout: 60})
	assertWireCode(t, err, apperr.ValidationFailed)
	after, err := svc.AIConfig()
	if err != nil {
		t.Fatalf("AIConfig#2: %v", err)
	}
	if after != before {
		t.Errorf("拒绝后配置变了： %+v -> %+v", before, after)
	}
}
