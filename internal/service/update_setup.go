package service

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/endpoint"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

// UpdateChannels 是构建/部署时注入的下载渠道。两个渠道可以同时配置：
// Updater 按顺序尝试，GitHub Releases 不可达时回落到 endpoint。
//
// 这是包级函数的参数而不是 Wails 服务方法参数 —— 里面带 token 和公钥，
// 一旦出现在绑定方法签名里就会被生成到前端。
type UpdateChannels struct {
	Repository    string // "owner/repo" → 官方 github provider（Releases）
	ManifestURL   string // Wails Update Manifest URL → 官方 endpoint provider（Pages/自有服务器）
	Token         string // GitHub PAT 或更新服务器的 Bearer token
	PublicKeyB64  string // base64 验签公钥；配了就要求 release 必须签名
	ChecksumAsset string // Releases 里的 SHA256SUMS 同名资产
}

// SetupUpdater 配置 app.Updater 并挂到 UpdateService 上。
//
// WindowNone 是刻意的：默认更新窗口带 Skip / Remind / Cancel，而强制更新
// 不允许绕过。Updater 在 WindowNone 下仍监听 user:install / user:restart，
// 但这里由服务方法直接驱动，自定义 UI 只订阅 wails:updater:* 进度事件。
func SetupUpdater(svc *UpdateService, u *updater.Updater, version string, c UpdateChannels) error {
	providers := make([]updater.Provider, 0, 2)
	if repo := strings.TrimSpace(c.Repository); repo != "" {
		gh, err := github.New(github.Config{
			Repository:    repo,
			Token:         c.Token,
			ChecksumAsset: strings.TrimSpace(c.ChecksumAsset),
		})
		if err != nil {
			return fmt.Errorf("update: github provider: %w", err)
		}
		providers = append(providers, gh)
	}
	if raw := strings.TrimSpace(c.ManifestURL); raw != "" {
		cfg := endpoint.Config{URL: raw}
		if c.Token != "" {
			cfg.Headers = map[string]string{"Authorization": "Bearer " + c.Token}
		}
		ep, err := endpoint.New(cfg)
		if err != nil {
			return fmt.Errorf("update: endpoint provider: %w", err)
		}
		providers = append(providers, ep)
	}
	if len(providers) == 0 {
		// 没配下载渠道时只做策略提示，不 Init Updater —— 避免后续 Install 报
		// ErrNotConfigured 这种对前端没意义的底层错误。
		return nil
	}

	var publicKey []byte
	if c.PublicKeyB64 != "" {
		key, err := base64.StdEncoding.DecodeString(c.PublicKeyB64)
		if err != nil {
			return fmt.Errorf("update: public key is not valid base64: %w", err)
		}
		publicKey = key
	}
	if err := u.Init(updater.Config{
		CurrentVersion: version,
		Providers:      providers,
		PublicKey:      publicKey,
		Window:         updater.WindowNone,
	}); err != nil {
		return fmt.Errorf("update: init updater: %w", err)
	}
	svc.attachUpdater(u)
	return nil
}
