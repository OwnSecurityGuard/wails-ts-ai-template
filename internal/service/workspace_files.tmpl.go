package service

import (
	"os"
	"path/filepath"
	"strings"

	"{{.ModulePath}}/internal/ai"
	"{{.ModulePath}}/internal/apperr"
)

// workspaceFileSource 把工作区目录交给 ai 工具，同时把访问范围钉死在目录内。
// 只用相对路径、拒绝 .. 与绝对路径、解析符号链接后再核对一次——模型给的路径
// 属于不可信输入，别指望提示词能约束住它。
type workspaceFileSource struct{ dir string }

func (s *workspaceFileSource) ListFiles() ([]string, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, apperr.New(apperr.DBInitFailed, "list workspace files: "+err.Error())
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		out = append(out, e.Name())
	}
	return out, nil
}

func (s *workspaceFileSource) ReadFile(name string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || filepath.IsAbs(clean) || clean == ".." ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", apperr.New(apperr.ValidationFailed, "path must stay inside the workspace")
	}
	full := filepath.Join(s.dir, clean)
	root, err := filepath.EvalSymlinks(s.dir)
	if err != nil {
		return "", apperr.New(apperr.DBInitFailed, "resolve workspace dir: "+err.Error())
	}
	resolved, err := filepath.EvalSymlinks(full)
	if err != nil {
		return "", apperr.New(apperr.DBNotFound, "workspace file not found")
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", apperr.New(apperr.ValidationFailed, "path must stay inside the workspace")
	}
	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() {
		return "", apperr.New(apperr.ValidationFailed, "workspace file is not a regular file")
	}
	body, err := os.ReadFile(resolved)
	if err != nil {
		return "", apperr.New(apperr.DBInitFailed, "read workspace file: "+err.Error())
	}
	// ai 层还会按 rune 上限再截一次；这里按字节提前截断，别让一个巨大文件进内存。
	if len(body) > 128*1024 {
		body = body[:128*1024]
	}
	return string(body), nil
}

var _ ai.FileSource = (*workspaceFileSource)(nil)
