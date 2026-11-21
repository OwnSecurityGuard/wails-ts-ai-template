package service

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"{{.ModulePath}}/internal/apperr"
	"{{.ModulePath}}/internal/store"
	"{{.ModulePath}}/internal/store/model"
)

// WorkspaceService 是工作区（应用的顶层单位）在绑定层的唯一入口。
// 工作区名由用户输入，Go 不塞任何语言的默认文案——界面根据 id 自己决定怎么显示。
type WorkspaceService struct{ store *store.Store }

func NewWorkspaceService(s *store.Store) *WorkspaceService { return &WorkspaceService{store: s} }

func (svc *WorkspaceService) List() ([]*model.Workspace, error) { return svc.store.Workspace.List() }

func (svc *WorkspaceService) Current() (*model.Workspace, error) {
	return svc.store.Workspace.Current()
}

func (svc *WorkspaceService) SetCurrent(id int64) error { return svc.store.Workspace.SetCurrent(id) }

// PickDirectory 调 Wails 的原生文件夹选择器（系统弹窗），返回用户选中的绝对路径。
// 用户点取消时 Wails 返回空串——原样透传，由前端决定是否提交；这不是错误。
// 只有运行时拿不到应用实例（未启动/测试环境）才报 dialog.unavailable。
func (svc *WorkspaceService) PickDirectory() (string, error) {
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return "", apperr.New(apperr.DialogUnavailable, "application dialog is not available")
	}
	path, err := app.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		PromptForSingleSelection()
	if err != nil {
		return "", apperr.New(apperr.DialogUnavailable, err.Error())
	}
	return path, nil
}

// validateDir 统一工作区目录的准入条件：绝对路径、已存在、是目录。
// 选目录走系统原生弹窗，理论上是绝对路径且存在；这里仍校验，因为 bindings 的
// 入参来自前端函数，测试或被篡改的调用方可以直接构造任意字符串绕过弹窗。
func validateDir(dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return apperr.New(apperr.ValidationFailed, "workspace directory is required")
	}
	if !filepath.IsAbs(dir) {
		return apperr.New(apperr.ValidationFailed, "workspace directory must be an absolute path")
	}
	info, err := os.Stat(dir)
	if err != nil {
		return apperr.New(apperr.ValidationFailed, "workspace directory does not exist")
	}
	if !info.IsDir() {
		return apperr.New(apperr.ValidationFailed, "workspace directory must be a directory")
	}
	return nil
}

// Create 建一个工作区，dir 是用户为它选的文件根目录（workspace_files 工具的只读根）。
func (svc *WorkspaceService) Create(name, dir string) (*model.Workspace, error) {
	if err := validateDir(dir); err != nil {
		return nil, err
	}
	return svc.store.Workspace.Create(name, strings.TrimSpace(dir))
}

// SetDir 更新工作区的文件根目录。
func (svc *WorkspaceService) SetDir(id int64, dir string) error {
	if err := validateDir(dir); err != nil {
		return err
	}
	if _, err := svc.store.Workspace.Get(id); err != nil {
		return err
	}
	return svc.store.Workspace.SetDir(id, strings.TrimSpace(dir))
}

func (svc *WorkspaceService) Rename(id int64, name string) error {
	return svc.store.Workspace.Rename(id, name)
}

func (svc *WorkspaceService) Delete(id int64) error { return svc.store.Workspace.Delete(id) }

// Memory / SetMemory 是白盒记忆的读写：界面直接展示整段文本，用户能看见也能改。
func (svc *WorkspaceService) Memory(id int64) (string, error) { return svc.store.Workspace.Memory(id) }

func (svc *WorkspaceService) SetMemory(id int64, content string) error {
	if _, err := svc.store.Workspace.Get(id); err != nil {
		return err
	}
	return svc.store.Workspace.SetMemory(id, content)
}

func (svc *WorkspaceService) Skills(id int64) ([]*model.WorkspaceSkill, error) {
	if _, err := svc.store.Workspace.Get(id); err != nil {
		return nil, err
	}
	return svc.store.Workspace.Skills(id, false)
}

// SaveSkill 同时承担"改工具开关"与"新建技能说明"：绑定层只暴露一个方法，
// 前端不必先查再决定走哪个通道。
func (svc *WorkspaceService) SaveSkill(skill *model.WorkspaceSkill) (*model.WorkspaceSkill, error) {
	if skill == nil {
		return nil, apperr.New(apperr.ValidationFailed, "skill is required")
	}
	if _, err := svc.store.Workspace.Get(skill.WorkspaceID); err != nil {
		return nil, err
	}
	return svc.store.Workspace.SaveSkill(skill)
}

func (svc *WorkspaceService) DeleteSkill(id int64) error { return svc.store.Workspace.DeleteSkill(id) }

// Dir 返回工作区当前生效的目录（用户选的，或历史默认），给 UI 显示与复制路径用。
func (svc *WorkspaceService) Dir(id int64) (string, error) {
	return svc.store.Workspace.ResolveDir(id)
}
