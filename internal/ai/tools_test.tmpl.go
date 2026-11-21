package ai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/tool"

	"{{.ModulePath}}/internal/apperr"
)

type fakeItems struct {
	gotName  string
	gotLimit int
	rows     []ItemRow
	err      error
}

func (f *fakeItems) QueryItems(name string, limit int) ([]ItemRow, error) {
	// 不回写 f.err：它是测试自己播的假错误，`f.err = ... , f.err` 是空操作，
	// 而且这种自赋值会被 go vet 直接判红（实测）。
	f.gotName, f.gotLimit = name, limit
	return f.rows, f.err
}

// 直接调 InvokableRun：工具函数本身要能脱机测，不必起整条 ADK。
func invoke(t *testing.T, tl tool.BaseTool, args string) (string, error) {
	t.Helper()
	info, ok := tl.(tool.InvokableTool)
	if !ok {
		t.Fatal("InferTool 的产物不是 InvokableTool")
	}
	return info.InvokableRun(context.Background(), args)
}

// 把工具的 JSON schema 拆成 (属性名, required 列表)。走 ToJSONSchema() 再序列化，
// 不要 json.Marshal(def.ParamsOneOf)：实测那样永远是 `{}`（ParamsOneOf 没有导出字段），
// 拿它断言等于什么都没断言。
func toolSchema(t *testing.T, tl tool.BaseTool) (map[string]json.RawMessage, []string) {
	t.Helper()
	def, err := tl.(tool.InvokableTool).Info(context.Background())
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	sc, err := def.ParamsOneOf.ToJSONSchema()
	if err != nil {
		t.Fatalf("ToJSONSchema: %v", err)
	}
	raw, err := json.Marshal(sc)
	if err != nil {
		t.Fatalf("marshal schema: %v", err)
	}
	var got struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal schema: %v", err)
	}
	return got.Properties, got.Required
}

// 提示词里的参数名和 required 列表就长这样：模型照着它发参数。
// 这条同时钉住两件事——limit 必须可省（否则 tools.go 里的 DefaultToolLimit 兜底
// 永远不会被模型触发），以及名字是 name/limit（Task 29 的 mock 按这两个键发参数，
// 实测探针里用 search 时 query_items 静默返回 0 行，看起来像数据源坏了）。
func TestQueryItemsToolSchemaShape(t *testing.T) {
	tl, err := NewQueryItemsTool(&fakeItems{})
	if err != nil {
		t.Fatalf("NewQueryItemsTool: %v", err)
	}
	props, required := toolSchema(t, tl)
	for _, name := range []string{"name", "limit"} {
		if _, ok := props[name]; !ok {
			t.Errorf("schema 缺属性 %q，实际 = %v", name, props)
		}
	}
	if len(required) != 1 || required[0] != "name" {
		t.Errorf("required = %v, want [name]：limit 可省，见 tools.go 的 omitempty 注释", required)
	}
}

func TestQueryItemsToolParsesArguments(t *testing.T) {
	src := &fakeItems{rows: []ItemRow{{.Opn}}Name: "item-01", Price: 2.5, Quantity: 42{{.Cls}}}
	tl, err := NewQueryItemsTool(src)
	if err != nil {
		t.Fatalf("NewQueryItemsTool: %v", err)
	}
	out, err := invoke(t, tl, `{"name":"item","limit":3}`)
	if err != nil {
		t.Fatalf("InvokableRun: %v", err)
	}
	if src.gotName != "item" || src.gotLimit != 3 {
		t.Errorf("透传 = %q/%d, want item/3", src.gotName, src.gotLimit)
	}
	if !strings.Contains(out, "item-01") || !strings.Contains(out, "42") {
		t.Errorf("返回文本 = %q, want 含行数据", out)
	}
}

// limit<=0 是模型给参数时的常见形状（它不知道你们有默认值）。
// 不能一路传给仓储：DemoRepo.List 的 size 兜底是 20，但这里要的是"工具层的口径"，
// 而且缺省值写死在两个地方迟早分叉。
func TestQueryItemsToolDefaultsLimit(t *testing.T) {
	src := &fakeItems{}
	tl, err := NewQueryItemsTool(src)
	if err != nil {
		t.Fatalf("NewQueryItemsTool: %v", err)
	}
	if _, err := invoke(t, tl, `{"name":"x","limit":0}`); err != nil {
		t.Fatalf("InvokableRun: %v", err)
	}
	if src.gotLimit != DefaultToolLimit {
		t.Errorf("limit = %d, want %d", src.gotLimit, DefaultToolLimit)
	}
}

// 数据源出错时工具必须把带码错误原样抛出：ADK 会中断这一轮并把同一条错误链交给
// Runner 分类（§0.8 D：errors.As 拿得到 *apperr.Error，错误文本里没有码，只能按码分）。
func TestQueryItemsToolPropagatesCodedError(t *testing.T) {
	src := &fakeItems{err: apperr.New(apperr.DBInitFailed, "boom")}
	tl, err := NewQueryItemsTool(src)
	if err != nil {
		t.Fatalf("NewQueryItemsTool: %v", err)
	}
	_, err = invoke(t, tl, `{"name":"x","limit":1}`)
	if apperr.Code(err) != apperr.DBInitFailed {
		t.Fatalf("码 = %q, want %q", apperr.Code(err), apperr.DBInitFailed)
	}
}

// 零字段入参结构体可用是实测（探针 TestInferToolEmptyInput：推出来的 params 是 {}）。
// 别因为"看着不像有 schema"就改成传一个假参数。
func TestCurrentTimeToolHasNoRequiredArguments(t *testing.T) {
	tl, err := NewCurrentTimeTool()
	if err != nil {
		t.Fatalf("NewCurrentTimeTool: %v", err)
	}
	props, required := toolSchema(t, tl)
	if len(props) != 0 {
		t.Errorf("无入参工具的 properties = %v, want 空", props)
	}
	if len(required) != 0 {
		t.Errorf("无入参工具的 required = %v, want 空", required)
	}
	out, err := invoke(t, tl, `{}`)
	if err != nil {
		t.Fatalf("InvokableRun: %v", err)
	}
	if !strings.Contains(out, "local") {
		t.Errorf("返回 = %q, want 含 local 字段", out)
	}
}

// 工具名是提示词的一部分，也是前端 chip 上显示的文字：改名要同步 spec/文案。
func TestToolNamesAreStable(t *testing.T) {
	q, err := NewQueryItemsTool(&fakeItems{})
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewCurrentTimeTool()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		tool tool.BaseTool
		want string
	}{{.Opn}}q, "query_items"}, {c, "current_time"{{.Cls}} {
		def, err := tc.tool.(tool.InvokableTool).Info(context.Background())
		if err != nil {
			t.Fatalf("Info: %v", err)
		}
		if def.Name != tc.want {
			t.Errorf("工具名 = %q, want %q", def.Name, tc.want)
		}
	}
}
