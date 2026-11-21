package service

import (
	"context"
	"errors"
	"log"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"{{.ModulePath}}/internal/update"
)

var (
	// ErrUpdatesDisabled 表示构建时没注入任何更新渠道：策略检查可以离线降级，
	// 但「安装」这件事不能假装成功。
	ErrUpdatesDisabled = errors.New("update: no source configured")
	// ErrUpToDate 对应 provider 返回 (nil, nil)，不是失败。
	ErrUpToDate = errors.New("update: already up to date")
)

// UpdateStatus 是前端唯一需要认识的更新状态快照。
// 刻意不含任何 token / 公钥 / 内部服务器凭据；渠道配置只活在 main 的组合根里。
type UpdateStatus struct {
	CurrentVersion          string `json:"currentVersion"`
	LatestVersion           string `json:"latestVersion,omitempty"`
	MinimumSupportedVersion string `json:"minimumSupportedVersion,omitempty"`
	// Level 是 "none" / "optional" / "required" / "offline"。
	Level     string `json:"level"`
	Message   string `json:"message,omitempty"`
	Notes     string `json:"notes,omitempty"`
	Source    string `json:"source"` // remote / cache / offline / disabled
	CheckedAt string `json:"checkedAt,omitempty"`
	LastError string `json:"lastError,omitempty"`
	// InstallEnabled 要求同时有有效渠道和「确实有可装的更新」。
	InstallEnabled bool `json:"installEnabled"`
	// ReadyToRestart 来自 Updater 的 StateReady：包已暂存，只差重启替换。
	ReadyToRestart bool `json:"readyToRestart"`
}

// UpdateService 只暴露策略判定与 Updater 的驱动入口。
// Wails 的下载/校验/替换 EXE/重启不是这里重写的——全部委托 app.Updater。
type UpdateService struct {
	mu      sync.RWMutex
	version string
	source  update.Source
	cache   update.Cache
	updater *updater.Updater
	status  UpdateStatus
}

// NewUpdateService 在应用创建前构造，启动时先读缓存：离线用户如果此前已被
// 有效策略判定为 required，这里就能立刻给出拦截结果，不用等网络超时。
func NewUpdateService(version, dataDir, policyURL string) *UpdateService {
	s := &UpdateService{
		version: version,
		cache:   update.Cache{Path: filepath.Join(dataDir, "update-policy.json")},
		status: UpdateStatus{
			CurrentVersion: version,
			Level:          string(update.LevelOffline),
			Source:         "offline",
		},
	}
	if p, at, ok := s.cache.Load(); ok {
		s.status = s.decide(p, "cache", at, "")
	}
	if policyURL == "" {
		// 不能整块覆盖 status：缓存里可能有一条已确认的 required，
		// 「已通过有效策略确认必须更新」在断网/未配新源时仍然要拦。
		// 只有完全没有缓存时才把来源标成 disabled，方便 UI 区分「没配」和「拉不到」。
		if s.status.Source == "offline" {
			s.status.Source = "disabled"
		}
		return s
	}
	if src, err := update.NewHTTPSource(policyURL); err != nil {
		log.Printf("update: invalid policy URL: %v", err)
		s.status.LastError = err.Error()
	} else {
		s.source = src
	}
	return s
}

// Status 返回当前快照，不触发网络请求。启动门禁与页面初次渲染都走它。
func (s *UpdateService) Status() UpdateStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st := s.status
	st.ReadyToRestart = s.updater != nil && s.updater.State() == updater.StateReady
	return st
}

// Check 同步拉取一次策略。失败时优先回落到上一次有效缓存：网络故障
// 绝不能被解释成「必须更新」，但已经被缓存策略确认的强制约束继续生效。
func (s *UpdateService) Check() UpdateStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.source == nil {
		return s.status
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	p, err := s.source.Fetch(ctx)
	if err != nil {
		if cached, at, ok := s.cache.Load(); ok {
			s.status = s.decide(cached, "cache", at, err.Error())
		} else {
			s.status = UpdateStatus{
				CurrentVersion: s.version,
				Level:          string(update.LevelOffline),
				Source:         "offline",
				LastError:      err.Error(),
			}
		}
		return s.status
	}
	now := time.Now()
	if err := s.cache.Save(p, now); err != nil {
		// 缓存写失败只记日志：本次判定有效，不能因此把用户踢回 offline。
		log.Printf("update: cache policy: %v", err)
	}
	s.status = s.decide(p, "remote", now, "")
	return s.status
}

// Install 让 Updater 走完整的 Check → 下载 → 校验 → 暂存流程。
// 进度/错误通过 Wails 内置的 wails:updater:* 事件推给前端，这里只返回终态错误。
func (s *UpdateService) Install() error {
	s.mu.RLock()
	u := s.updater
	s.mu.RUnlock()
	if u == nil {
		return ErrUpdatesDisabled
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	rel, err := u.Check(ctx)
	if err != nil {
		return err
	}
	if rel == nil {
		return ErrUpToDate
	}
	return u.DownloadAndInstall(ctx)
}

// Restart 把已暂存的更新交给 Updater 的 swap helper，然后走应用正常退出。
// 只有 ReadyToRestart 为真时才该调用；提前调用会得到 updater 的 ErrNotReady。
func (s *UpdateService) Restart() error {
	s.mu.RLock()
	u := s.updater
	s.mu.RUnlock()
	if u == nil {
		return ErrUpdatesDisabled
	}
	return u.Restart(context.Background())
}

// Enabled 报告是否配置了下载渠道。策略 source 单独存在时也可以只做强制更新提示。
func (s *UpdateService) Enabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.updater != nil
}

// attachUpdater 由包级 SetupUpdater 调用；不导出成方法，避免 Wails 把
// *updater.Updater 或含凭据的配置结构绑到前端。
func (s *UpdateService) attachUpdater(u *updater.Updater) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updater = u
	s.status.InstallEnabled = u != nil && s.status.Level != string(update.LevelNone)
	s.status.ReadyToRestart = false
}

// decide 在持锁状态下把策略翻译成前端状态。installable 同时受渠道存在性约束，
// 否则「强制更新」页面会显示一个点了只会报错的按钮。
func (s *UpdateService) decide(p update.Policy, source string, at time.Time, lastErr string) UpdateStatus {
	level := update.Decide(s.version, p)
	installable := level == update.LevelOptional || level == update.LevelRequired
	return UpdateStatus{
		CurrentVersion:          s.version,
		LatestVersion:           p.Latest(),
		MinimumSupportedVersion: p.MinimumSupportedVersion,
		Level:                   string(level),
		Message:                 p.Message,
		Notes:                   p.Notes,
		Source:                  source,
		CheckedAt:               formatCheckedAt(at),
		LastError:               lastErr,
		InstallEnabled:          s.updater != nil && installable,
	}
}

func formatCheckedAt(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
