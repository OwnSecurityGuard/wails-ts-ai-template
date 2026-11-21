package model

import (
	"strconv"
	"testing"
)

// 默认值的字符串形态（落库、前端 parity 的依据）与数字形态（Go 读回落）必须一致。
// 只改一处不会有报错：前端显示 0.7、AI 实际用的是另一个数，分叉发生在运行期没人看的地方。
//
// 这条守卫取代旧的"消费方自己解析字符串、解析失败就 panic"的做法——那次 panic 在
// 包加载时执行，把一次手误放大成整个 service 包全灭（开机即崩），而正常运行路径
// 根本触发不了它；store 层的 repo_chat 却对同一个常量返回 apperr.DBInitFailed。
// 现在 Go 侧不解析这两个默认值：两套运行期失败策略，收成这条跑 go test 就抓得到的断言。
func TestDefaultValueFormsAgree(t *testing.T) {
	if got := strconv.FormatFloat(DefaultTempValue, 'f', -1, 64); got != DefaultTemp {
		t.Errorf("改了默认值必须同时改两处：DefaultTempValue 的字符串形态是 %q，DefaultTemp 是 %q",
			got, DefaultTemp)
	}
	if got := strconv.Itoa(DefaultContextValue); got != DefaultContext {
		t.Errorf("改了默认值必须同时改两处：DefaultContextValue 的字符串形态是 %q，DefaultContext 是 %q",
			got, DefaultContext)
	}
	if got := strconv.Itoa(DefaultTimeoutValue); got != DefaultTimeout {
		t.Errorf("改了默认值必须同时改两处：DefaultTimeoutValue 的字符串形态是 %q，DefaultTimeout 是 %q",
			got, DefaultTimeout)
	}
}
