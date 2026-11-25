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
	resolved, err := s.resolve(name, false)
	if err != nil {
		return "", err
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

// WriteFile 只允许写工作区内的普通文件。路径校验与读共用 resolve，
// 但不能直接复用 read 的"目标必须存在"规则：写工具要能创建新文件。
func (s *workspaceFileSource) WriteFile(name, content string) error {
	target, err := s.resolve(name, true)
	if err != nil {
		return err
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		return apperr.New(apperr.DBInitFailed, "write workspace file: "+err.Error())
	}
	return nil
}

// resolve 把模型给的相对路径钉在根目录里。forWrite 为目标不存在的情况留一条路：
// 解析父目录而不是目标，随后再核对父目录仍在根内——符号链接逃逸照样被挡住。
func (s *workspaceFileSource) resolve(name string, forWrite bool) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || filepath.IsAbs(clean) || clean == ".." ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", apperr.New(apperr.ValidationFailed, "path must stay inside the workspace")
	}
	root, err := filepath.EvalSymlinks(s.dir)
	if err != nil {
		return "", apperr.New(apperr.DBInitFailed, "resolve workspace dir: "+err.Error())
	}
	full := filepath.Join(root, clean)
	if !forWrite {
		resolved, err := filepath.EvalSymlinks(full)
		if err != nil {
			return "", apperr.New(apperr.DBNotFound, "workspace file not found")
		}
		return s.inside(root, resolved)
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(full))
	if err != nil {
		return "", apperr.New(apperr.DBNotFound, "workspace directory not found")
	}
	parent, err = s.inside(root, parent)
	if err != nil {
		return "", err
	}
	target := filepath.Join(parent, filepath.Base(full))
	if _, err := os.Lstat(target); err == nil {
		// 目标已存在（可能是软链）：按真实路径再校验一次。
		resolved, err := filepath.EvalSymlinks(target)
		if err != nil {
			return "", apperr.New(apperr.DBNotFound, "workspace file not found")
		}
		return s.inside(root, resolved)
	}
	return target, nil
}

func (s *workspaceFileSource) inside(root, candidate string) (string, error) {
	rel, err := filepath.Rel(root, candidate)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", apperr.New(apperr.ValidationFailed, "path must stay inside the workspace")
	}
	return candidate, nil
}

var (
	_ ai.FileSource = (*workspaceFileSource)(nil)
	_ ai.FileWriter = (*workspaceFileSource)(nil)
)
