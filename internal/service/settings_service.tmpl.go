// Package service 是前端唯一能调用的一层。约定：
// 方法一律 (T, error)；错误只携带 apperr 码；不返回 map（bindgen 会类型退化）。
//
// 错误必须是 *apperr.Error 本体，不能 fmt.Errorf("...: %w", ...) 再包一层：
// Wails 把 error 经 json.Marshal 传给 JS，包裹后的动态类型是未导出的 wrapError，
// 序列化结果是 {}，码在边界上丢失（internal/apperr/apperr_test.go 钉住了这条）。
package service

import (
	"math"
	"strconv"
	"strings"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store"
	"{{.ModulePath}}/internal/store/model"
)

type SettingsService struct{ store *store.Store }

func NewSettingsService(s *store.Store) *SettingsService { return &SettingsService{store: s} }

// AIConfig 既是 AIConfig() 的返回值，也是 SetAIConfig() 的入参，只用这一个类型。
// 读写两侧字段集合本来就相同（四个键、同一份 JSON tag），拆成 Input/Output 两份
// 只会让 bindgen 生成两个一模一样的 TS 类，下一个人还得再合一次；
// 真要分开的时机是"读侧要加派生字段、写侧不接受"那天，现在没有这个约束。
type AIConfig struct {
	BaseURL     string  `json:"baseUrl"`
	Model       string  `json:"model"`
	Temperature float64 `json:"temperature"`
	ContextN    int     `json:"contextWindow"`
	// Timeout 单位是秒（不是 Duration）：前端 input 与 SQLite TEXT 都是秒，
	// Duration 过 Wails 绑定会变成一个没有单位的裸数字，谁读都得猜。
	Timeout int `json:"timeoutSeconds"`
}

// 支持的语言与前端 locales 目录一一对应。新增语言必须同步这里。
var supportedLangs = map[string]bool{"zh-CN": true, "en-US": true}

func (svc *SettingsService) Language() (string, error) {
	return svc.store.Settings.Get(model.KeyLanguage)
}

func (svc *SettingsService) SetLanguage(code string) error {
	if !supportedLangs[code] {
		return apperr.New(apperr.SettingsInvalid, "unsupported language: "+code)
	}
	return svc.store.Settings.Set(model.KeyLanguage, code)
}

// AIConfig 读回四个 AI 设置。temperature / contextWindow 的回落直接用 model 的数字形态
// （DefaultTempValue / DefaultContextValue），不在这里解析字符串形态：解析失败就得为
// "常量写错"决定一种下场，而同一个默认值常量不该有两套（旧做法在这里 panic、
// 在 repo_chat 返回 apperr）。两份形态的一致性由 internal/store/model/setting_test.go 守住。
func (svc *SettingsService) AIConfig() (AIConfig, error) {
	// BaseURL / Model 没有默认回落：留空就是留空，计划二的设置页要把它显示成"未配置"，
	// 悄悄塞一个 https://api.openai.com/v1 进去反而让用户以为改过了。
	base, err := svc.store.Settings.Get(model.KeyAIBaseURL)
	if err != nil {
		return AIConfig{}, err
	}
	modelName, err := svc.store.Settings.Get(model.KeyAIModel)
	if err != nil {
		return AIConfig{}, err
	}
	temp, err := svc.floatSetting(model.KeyAITemp, model.DefaultTempValue)
	if err != nil {
		return AIConfig{}, err
	}
	n, err := svc.intSetting(model.KeyAIContextN, model.DefaultContextValue)
	if err != nil {
		return AIConfig{}, err
	}
	timeout, err := svc.intSetting(model.KeyAITimeout, model.DefaultTimeoutValue)
	if err != nil {
		return AIConfig{}, err
	}
	return AIConfig{BaseURL: base, Model: modelName, Temperature: temp, ContextN: n, Timeout: timeout}, nil
}

// floatSetting / intSetting：读不到、是空串、解析不了或解析出的数没法进 JSON 都回落到默认常量。
// 空串是真实场景而不是假设——计划二的设置页允许清空输入框，而 SettingsRepo.Set(key, "")
// 真能把空串落库（Task 7 用 Cols("value") 修掉了 xorm 跳零值的坑）。
// 丢弃解析错误换成 0 是不可接受的：RecentMessages 拿到 limit=0 会走自己的兜底分支，
// 界面上表现为"上下文窗口设置改了没反应"，而服务层没有任何线索。
// NaN/±Inf 也走同一条回落，理由更硬：encoding/json  marshal 不了它们（实测
// "json: unsupported value: NaN"），库里留一个 "NaN" 就让整个 AIConfig 绑定调用报错，
// 比回落成 0 坏得多；而 strconv.ParseFloat 是照收的，"解析成功"不等于"能用"。
func (svc *SettingsService) floatSetting(key string, def float64) (float64, error) {
	raw, err := svc.store.Settings.Get(key)
	if err != nil {
		return 0, err
	}
	v, perr := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if perr != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return def, nil
	}
	return v, nil
}

func (svc *SettingsService) intSetting(key string, def int) (int, error) {
	raw, err := svc.store.Settings.Get(key)
	if err != nil {
		return 0, err
	}
	v, perr := strconv.Atoi(strings.TrimSpace(raw))
	if perr != nil {
		return def, nil
	}
	return v, nil
}

// SetAIConfig 一次写四个键，落库走 SettingsRepo.SetAll：一笔事务，要么四个都改，
// 要么一个都不改（回滚由 TestSetAIConfigRejectionLeavesConfigUnchanged 与
// store 层的 TestSetAllRollsBackOnUnknownKey 钉着）。
// 校验先于事务：非法输入根本不开事务。
func (svc *SettingsService) SetAIConfig(in AIConfig) error {
	// 先把首尾空白去掉再校验，校验的和存的就是同一个值。
	// 之前是"校验 TrimSpace、落库存原值"，实测 SetAIConfig(BaseURL:"  https://x  ")
	// 能过校验并把带空格的 URL 存进库——计划二拿它去发 HTTP 请求才炸，
	// 而炸点离写入点隔了一个功能，排查成本全落在下一个人身上。
	// strings.TrimSpace 去的不止空格，还有 \t \n（bindgen 送来的字符串没人保证干净）。
	in.BaseURL = strings.TrimSpace(in.BaseURL)
	in.Model = strings.TrimSpace(in.Model)
	if in.BaseURL == "" || in.Model == "" {
		return apperr.New(apperr.ValidationFailed, "baseUrl and model are required")
	}
	// 区间判断不列 NaN：JS 侧 JSON.stringify(NaN) 和 JSON.stringify(Infinity) 都得到 null
	// （实测），非有限数进不了这个方法；±Inf 真到了也被 <0 / >2 挡掉。
	// 非有限值的兜底在读路径 floatSetting——库里手工写脏成 "NaN" 由它回落。
	if in.Temperature < 0 || in.Temperature > 2 {
		return apperr.New(apperr.ValidationFailed, "temperature must be within [0,2]")
	}
	if in.ContextN <= 0 || in.ContextN > 200 {
		return apperr.New(apperr.ValidationFailed, "contextWindow must be within (0,200]")
	}
	// 0 表示"没填"，回落到默认 60s（与读路径 intSetting 的口径一致）。
	// 这样老调用方构造 AIConfig 时不用被迫知道新字段，也不会把 0 秒写进库。
	if in.Timeout < 0 || in.Timeout > 300 {
		return apperr.New(apperr.ValidationFailed, "timeout must be within [0,300]")
	}
	if in.Timeout == 0 {
		in.Timeout = model.DefaultTimeoutValue
	}
	return svc.store.Settings.SetAll(map[string]string{
		model.KeyAIBaseURL:  in.BaseURL,
		model.KeyAIModel:    in.Model,
		model.KeyAITemp:     strconv.FormatFloat(in.Temperature, 'f', -1, 64),
		model.KeyAIContextN: strconv.Itoa(in.ContextN),
		model.KeyAITimeout:  strconv.Itoa(in.Timeout),
	})
}

// All 供设置页一次性载入。刻意不包含凭据：它只在内存/环境变量里（spec §6）。
// 措辞是安全门的一部分：bindgen 把 Go 的文档注释原样抄进生成的 .ts，所以被绑定的
// 服务与类型上不能出现凭据的英文字面量——守卫 grep 连注释一起抓（§0.9 E23）。
func (svc *SettingsService) All() ([]*model.Setting, error) {
	return svc.store.Settings.All()
}
