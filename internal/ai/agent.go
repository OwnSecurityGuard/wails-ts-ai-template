package ai

import (
	"context"
	"strings"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
)

// Instruction 是模板的固定系统提示词。写死它是有意的：模板要展示的是"工具怎么接、
// 流怎么转译"，不是一个提示词工程 playground。
// 提示词里点名了两个工具能干什么，模型才会去调——改名（Task 17 的名字断言）要同步这里。
const Instruction = "你是这个 Wails 模板应用的助手。" +
	"你可以用 query_items 查询演示商品的价格与库存，用 current_time 获取当前时间。" +
	"回答用用户所用的语言。"

// MaxIterations 一轮对话里模型-工具往返的上限。4 够用且可预期；
// 它必须显式设置：默认值由 ADK 决定，不写就等于把行为押在一个库的默认上。
const MaxIterations = 4

// NewAgent 组装 ChatModelAgent。模型、工具与系统提示词都由参数进来（见本包边界）。
// instruction 为空时回落固定提示词——工作区拼出来的附加指令由 service 层负责。
func NewAgent(ctx context.Context, cm model.ToolCallingChatModel, tools []tool.BaseTool, instruction string) (*adk.ChatModelAgent, error) {
	if strings.TrimSpace(instruction) == "" {
		instruction = Instruction
	}
	return adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name:          "assistant",
		Instruction:   instruction,
		Model:         cm,
		MaxIterations: MaxIterations,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{Tools: tools},
		},
	})
}
