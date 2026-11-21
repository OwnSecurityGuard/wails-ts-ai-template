package ai

import (
	"context"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"

	"{{.ModulePath}}/internal/apperr"
)

type workspaceFilesInput struct {
	Action string `json:"action" jsonschema_description:"list 列出文件，read 读取文本"`
	Path   string `json:"path,omitempty" jsonschema_description:"read 时的相对文件名；list 时留空"`
}

type workspaceFilesOutput struct {
	Files   []string `json:"files,omitempty"`
	Path    string   `json:"path,omitempty"`
	Content string   `json:"content,omitempty"`
}

const workspaceFileMaxBytes = 64 * 1024

// NewWorkspaceFilesTool 让模型看到当前工作区目录里的文件。读与列都是只读的：
// 工具没有写文件的入口，模型改不了用户放在工作区里的资料。
func NewWorkspaceFilesTool(src FileSource) (tool.BaseTool, error) {
	return utils.InferTool(ToolWorkspaceFiles, "列出或读取当前工作区目录里的文本文件",
		func(_ context.Context, in *workspaceFilesInput) (*workspaceFilesOutput, error) {
			if in.Action == "list" {
				names, err := src.ListFiles()
				if err != nil {
					return nil, err
				}
				return &workspaceFilesOutput{Files: names}, nil
			}
			if in.Action != "read" {
				return nil, apperr.New(apperr.ValidationFailed, "action must be list or read")
			}
			if in.Path == "" {
				return nil, apperr.New(apperr.ValidationFailed, "path is required for read")
			}
			content, err := src.ReadFile(in.Path)
			if err != nil {
				return nil, err
			}
			if len(content) > workspaceFileMaxBytes {
				content = content[:workspaceFileMaxBytes] + "\n[truncated]"
			}
			return &workspaceFilesOutput{Path: in.Path, Content: content}, nil
		})
}
