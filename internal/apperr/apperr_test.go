package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestCodeUnwrapsWrappedError(t *testing.T) {
	err := fmt.Errorf("opening db: %w", New(DBInitFailed, "permission denied"))
	if got := Code(err); got != DBInitFailed {
		t.Fatalf("Code() = %q, want %q", got, DBInitFailed)
	}
}

// 错误跨边界靠序列化，而 Code() 是 Go 侧解包——两者结论可以相反。
// json.Marshal 只看导出字段：*Error 本体会带上 Code/Msg，被 fmt.Errorf("%w") 包裹后
// 动态类型是未导出的 *fmt.wrapError（零导出字段），序列化成 {}。
// 于是 Go 测试全绿、Code(err) 照样解得出码，前端却只收到空对象——服务层"不许用 %w 包裹"
// 这条约定全靠这里兜住。
func TestWireFormKeepsCodeOnlyForUnwrappedError(t *testing.T) {
	direct, err := json.Marshal(New(DBNotFound, "item not found"))
	if err != nil {
		t.Fatalf("Marshal(*Error): %v", err)
	}
	if !strings.Contains(string(direct), `"Code":"db.not_found"`) {
		t.Errorf("*Error 序列化 = %s, want 含 \"Code\":\"db.not_found\"", direct)
	}

	wrapped, err := json.Marshal(fmt.Errorf("demo: %w", New(DBNotFound, "item not found")))
	if err != nil {
		t.Fatalf("Marshal(wrapped): %v", err)
	}
	if Code(fmt.Errorf("x: %w", New(DBNotFound, ""))) != DBNotFound {
		t.Fatal("前提不成立：Go 侧解包应当仍然拿得到码")
	}
	if string(wrapped) != "{}" {
		t.Errorf("%%w 包裹后序列化 = %s, want {}（本条就是在钉这个反直觉的丢失）", wrapped)
	}
}

func TestCodeOnPlainErrorIsEmpty(t *testing.T) {
	if got := Code(errors.New("boom")); got != "" {
		t.Fatalf("Code() on plain error = %q, want empty", got)
	}
}

func TestCodesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range AllCodes() {
		if seen[c] {
			t.Fatalf("duplicate code %q", c)
		}
		seen[c] = true
	}
}

// codeContract 是测试文件内唯一的码表来源：key 为跨语言边界的契约字面量，value 为对应常量。
// 下面的字面量钉桩测试与 AllCodes 完整性测试都复用它，避免同一张表被重复第三遍。
func codeContract() map[string]string {
	return map[string]string{
		"db.init_failed":       DBInitFailed,
		"db.not_found":         DBNotFound,
		"settings.invalid_key": SettingsInvalid,
		"validation.failed":    ValidationFailed,
		"ai.key_missing":       AIKeyMissing,
		"ai.model_call_failed": AIModelCall,
		"ai.run_cancelled":     AICancelled,
		"ai.tool_failed":       AIToolFailed,
		"dialog.unavailable":   DialogUnavailable,
	}
}

// 字面量即契约：前端 locales 的 errors:<code> 按这些精确字符串取文案，改名会同时破坏 Plan 2 与 Tasks 4-10。
func TestCodeLiteralsAreTheWireContract(t *testing.T) {
	want := codeContract()
	for literal, code := range want {
		if code != literal {
			t.Errorf("constant = %q, want literal %q", code, literal)
		}
	}
	if len(want) != len(AllCodes()) {
		t.Fatalf("AllCodes() has %d entries, contract table has %d", len(AllCodes()), len(want))
	}
}

// AllCodes() 手工维护，新增常量可能被漏掉导致前端无对应 key；用契约表双向校验集合相等。
func TestAllCodesMatchesContractExactly(t *testing.T) {
	want := codeContract()

	wantSet := make(map[string]bool, len(want))
	for _, code := range want {
		wantSet[code] = true
	}

	got := AllCodes()
	gotSet := make(map[string]bool, len(got))
	for _, c := range got {
		gotSet[c] = true
	}

	// 正向：契约里每个常量都必须出现在 AllCodes() 中。
	for code := range wantSet {
		if !gotSet[code] {
			t.Errorf("AllCodes() 缺少契约码 %q", code)
		}
	}
	// 反向：AllCodes() 里每个码都必须在契约表中，防止多写或写错。
	for _, c := range got {
		if !wantSet[c] {
			t.Errorf("AllCodes() 多出非契约码 %q", c)
		}
	}
	// 大小一致 + 双向包含即集合相等；配合 TestCodesAreUnique 排除重复项。
	if len(wantSet) != len(gotSet) {
		t.Fatalf("AllCodes() 去重后 %d 项，契约表去重后 %d 项", len(gotSet), len(wantSet))
	}
}
