package ai

import (
	"context"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"

	"{{.ModulePath}}/internal/apperr"
)

// 内置工具名同时是 workspace_skill 表里 kind="tool" 的 name。改名要连迁移默认值一起改。
const (
	ToolQueryItems     = "query_items"
	ToolCurrentTime    = "current_time"
	ToolWorkspaceFiles = "workspace_files"
)

// FileSource 是工作区目录对工具的全部要求：列文件名、按名读文本。
// 路径校验在 service 实现里做（它知道根目录），ai 层不碰文件系统。
type FileSource interface {
	ListFiles() ([]string, error)
	ReadFile(name string) (string, error)
}

// ItemRow 是工具看得见的商品形状。为什么不在这里用 model.DemoItem：
// 工具输出会进提示词，字段越少越稳；模板用户接自己的表时实现 ItemSource 即可。
type ItemRow struct {
	Name     string  `json:"name"`
	Price    float64 `json:"price"`
	Quantity int     `json:"quantity"`
}

// ItemSource 是工具对世界的全部要求。service.ChatService 用 store.DemoRepo 实现它。
type ItemSource interface {
	QueryItems(name string, limit int) ([]ItemRow, error)
}

// DefaultToolLimit：模型省略 limit 时的口径。20 与 DemoRepo.List 的默认页大小一致，
// 少一处的话"工具里的默认"和"表格里看到的默认"会分叉。
const DefaultToolLimit = 20

// queryItemsInput 的 schema 由 json tag 决定，不是 jsonschema tag——实测：
// eino 的反射把"没带 omitempty 的字段"一律列进 required（eino-contrib/jsonschema
// reflect.go:112），所以 `jsonschema:"required"` 是空操作、`jsonschema:"optional"`
// 不起作用（两种写法都实测过，required 列表纹丝不动）。limit 想用"缺省 20"的语义
// 就必须带 omitempty，否则提示词告诉模型"limit 必填"，而 DefaultToolLimit 那段
// 兜底代码永远不会被模型触发。
type queryItemsInput struct {
	Name  string `json:"name" jsonschema_description:"要搜索的商品名称片段，子串匹配"`
	Limit int    `json:"limit,omitempty" jsonschema_description:"返回条数上限，缺省 20"`
}

type queryItemsOutput struct {
	Matched int       `json:"matched"`
	Items   []ItemRow `json:"items"`
}

// NewQueryItemsTool 把商品查询包成工具。入参就叫 name / limit：提示词里的 schema、
// 前端芯片、Task 29 的 mock 服务器三方按同一对名字对齐，改名要三处一起改。
func NewQueryItemsTool(src ItemSource) (tool.BaseTool, error) {
	return utils.InferTool(ToolQueryItems, "按名称片段查询演示商品的价格与库存",
		func(_ context.Context, in *queryItemsInput) (*queryItemsOutput, error) {
			limit := in.Limit
			if limit <= 0 {
				limit = DefaultToolLimit
			}
			rows, err := src.QueryItems(in.Name, limit)
			if err != nil {
				// 原样抛出：ADK 中断本轮，Runner 按码分类（不要在这里换成文本）。
				return nil, err
			}
			return &queryItemsOutput{Matched: len(rows), Items: rows}, nil
		})
}

type currentTimeInput struct{}

type currentTimeOutput struct {
	Local string `json:"local"`
	UTC   string `json:"utc"`
}

// NewCurrentTimeTool 无入参——空字段结构体经 utils.InferTool 推出 {} 是实测过的。
func NewCurrentTimeTool() (tool.BaseTool, error) {
	return utils.InferTool(ToolCurrentTime, "返回当前时间（本地与 UTC，RFC3339）",
		func(_ context.Context, _ *currentTimeInput) (*currentTimeOutput, error) {
			now := time.Now()
			return &currentTimeOutput{Local: now.Format(time.RFC3339), UTC: now.UTC().Format(time.RFC3339)}, nil
		})
}

// Tools 构造模板自带的工具全集，给不需要工作区配置的旧调用与测试用。
func Tools(src ItemSource) ([]tool.BaseTool, error) { return ToolsFor(src, nil, nil) }

// ToolsFor 按工作区的开关挑工具。enabled 为 nil 时全都挂上（测试口径）；
// 非 nil 时只有 enabled[name] 为真的才挂——这就是"工作区级工具集"的落点。
// files 为 nil 时不挂 workspace_files，避免没有目录的工作区拿到一个必然报错的工具。
func ToolsFor(src ItemSource, files FileSource, enabled map[string]bool) ([]tool.BaseTool, error) {
	on := func(name string) bool { return enabled == nil || enabled[name] }
	out := make([]tool.BaseTool, 0, 3)
	if on(ToolQueryItems) {
		q, err := NewQueryItemsTool(src)
		if err != nil {
			return nil, apperr.New(apperr.DBInitFailed, "build query_items: "+err.Error())
		}
		out = append(out, q)
	}
	if on(ToolCurrentTime) {
		c, err := NewCurrentTimeTool()
		if err != nil {
			return nil, apperr.New(apperr.DBInitFailed, "build current_time: "+err.Error())
		}
		out = append(out, c)
	}
	if on(ToolWorkspaceFiles) && files != nil {
		f, err := NewWorkspaceFilesTool(files)
		if err != nil {
			return nil, apperr.New(apperr.DBInitFailed, "build workspace_files: "+err.Error())
		}
		out = append(out, f)
	}
	return out, nil
}
