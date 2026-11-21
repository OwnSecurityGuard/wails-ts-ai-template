package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Source 是策略来源。GitHub Releases / GitHub Pages / 未来自有服务器都只是
// 这个接口的不同实现；判定与 UI 不需要知道下载渠道。
type Source interface {
	Fetch(ctx context.Context) (Policy, error)
}

// HTTPSource 从一个静态 URL 拉策略 JSON。它同时吃得下 Wails Update Manifest
// 的 version 字段，所以 Pages 上可以让策略和 artifact 共用一份文件。
type HTTPSource struct {
	URL    string
	Client *http.Client
}

// NewHTTPSource 校验 URL，并给没注入 client 的调用方一个带超时的默认值。
func NewHTTPSource(rawURL string) (*HTTPSource, error) {
	rawURL = strings.TrimSpace(rawURL)
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return nil, fmt.Errorf("update: policy URL must be http(s): %q", rawURL)
	}
	return &HTTPSource{URL: rawURL, Client: &http.Client{Timeout: 8 * time.Second}}, nil
}

// Fetch 拉取并校验一份策略。非 2xx 一律当错误（包括 404），由调用方决定
// 是否回落到缓存——「没有策略文件」和「策略文件坏了」都不能被当作「无须更新」。
func (s *HTTPSource) Fetch(ctx context.Context) (Policy, error) {
	if s == nil || s.URL == "" {
		return Policy{}, fmt.Errorf("update: policy source has no URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return Policy{}, err
	}
	req.Header.Set("Accept", "application/json")
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return Policy{}, fmt.Errorf("update: fetch policy: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Policy{}, fmt.Errorf("update: policy HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return Policy{}, err
	}
	var p Policy
	if err := json.Unmarshal(body, &p); err != nil {
		return Policy{}, fmt.Errorf("update: decode policy: %w", err)
	}
	if err := p.Validate(); err != nil {
		return Policy{}, err
	}
	return p, nil
}

// Cache 保存最近一次「有效」策略。作用不是加速，而是断网时仍能执行已经
// 确认过的强制更新约束：缓存说必须更新，就继续拦；缓存说不用，就离线放行。
type Cache struct {
	Path string
}

type cachedPolicy struct {
	Policy
	FetchedAt time.Time `json:"fetchedAt"`
}

// Load 读缓存。任何解析/校验失败都按「没有缓存」处理——本地文件是可变的，
// 不能被它锁死主界面。
func (c Cache) Load() (Policy, time.Time, bool) {
	if c.Path == "" {
		return Policy{}, time.Time{}, false
	}
	body, err := os.ReadFile(c.Path)
	if err != nil {
		return Policy{}, time.Time{}, false
	}
	var saved cachedPolicy
	if err := json.Unmarshal(body, &saved); err != nil || saved.Validate() != nil {
		return Policy{}, time.Time{}, false
	}
	return saved.Policy, saved.FetchedAt, true
}

// Save 原子落盘，避免进程在写一半时退出留下半份 JSON。临时文件与缓存同目录，
// rename 才是原子的；权限 0600，因为策略内容可能带内部发布说明。
func (c Cache) Save(p Policy, at time.Time) error {
	if c.Path == "" {
		return nil
	}
	if err := p.Validate(); err != nil {
		return err
	}
	dir := filepath.Dir(c.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".update-policy-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	encErr := json.NewEncoder(tmp).Encode(cachedPolicy{Policy: p, FetchedAt: at})
	closeErr := tmp.Close()
	if encErr != nil {
		return encErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, c.Path)
}
