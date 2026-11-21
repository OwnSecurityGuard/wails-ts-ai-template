// Package update 把「能不能继续运行」和「怎么把新版本装上来」分开。
//
// 职责边界：本包只做策略判定、拉取与缓存；真正的下载、校验、暂存、替换 EXE
// 和重启全部交给 Wails v3 的 app.Updater。这里不持有 DB、不碰凭据、
// 也不 import internal/service —— 策略源将来换成自有服务器时只动 source.go。
package update

import (
	"fmt"
	"strings"

	"golang.org/x/mod/semver"
)

// Level 是策略判定的四种结果。offline 表示既拿不到远端策略、也没有可用缓存：
// 一次网络故障绝不能被当成「必须更新」，所以离线时放行主界面。
type Level string

const (
	LevelNone     Level = "none"     // 已是最新版本
	LevelOptional Level = "optional" // 有新版本，但当前版本仍受支持
	LevelRequired Level = "required" // 低于最低支持版本，禁止进入主界面
	LevelOffline  Level = "offline"  // 策略不可达且无缓存，降级为离线使用
)

// Policy 是更新源发布的三字段策略。
//
// 为了兼容 Wails endpoint provider 的 Update Manifest，latestVersion 也接受
// 清单里的 version 字段；于是 GitHub Pages 上「策略 + 各平台 artifact」可以
// 是同一个 JSON 文件，减少一处需要手工保持同步的版本号。
type Policy struct {
	LatestVersion           string `json:"latestVersion,omitempty"`
	Version                 string `json:"version,omitempty"` // Wails manifest 别名
	MinimumSupportedVersion string `json:"minimumSupportedVersion,omitempty"`
	Message                 string `json:"message,omitempty"`
	Notes                   string `json:"notes,omitempty"`
}

// Latest 返回发布的最新版本号，兼容两种字段名。
func (p Policy) Latest() string {
	if p.LatestVersion != "" {
		return p.LatestVersion
	}
	return p.Version
}

// Validate 检查策略里出现的版本是否是合法 SemVer。非法策略宁可不用，
// 也不能拿去比较——x/mod/semver 会把非法字符串排成相等且最小。
func (p Policy) Validate() error {
	latest := p.Latest()
	if !semver.IsValid(Canonical(latest)) {
		return fmt.Errorf("update: invalid latestVersion %q", latest)
	}
	if p.MinimumSupportedVersion != "" && !semver.IsValid(Canonical(p.MinimumSupportedVersion)) {
		return fmt.Errorf("update: invalid minimumSupportedVersion %q", p.MinimumSupportedVersion)
	}
	return nil
}

// Canonical 把 "1.2.3" / "v1.2.3" / "V1.2.3" 归一成 x/mod/semver 要的 "v1.2.3"。
// 导出是为了测试与 service 层复用同一套口径；不同版本字符串比较一律走这里。
func Canonical(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if v[0] == 'v' || v[0] == 'V' {
		return "v" + v[1:]
	}
	return "v" + v
}

// Decide 用 SemVer 优先级（不是字符串大小）判定当前版本受什么约束。
//
//	current >= latest                       → none
//	current < latest 且 >= minimumSupported → optional
//	current < minimumSupported              → required
//	current 或策略版本非法                   → offline（不锁死用户）
//
// minimumSupported 故意不与 latest 交叉校验：服务端把 min 配得比 latest 还高时，
// 「没有新版本」优先于「强制更新」，避免一次配置失误把全体用户锁在门外。
func Decide(current string, p Policy) Level {
	cur := Canonical(current)
	latest := Canonical(p.Latest())
	if !semver.IsValid(cur) || !semver.IsValid(latest) {
		return LevelOffline
	}
	if semver.Compare(cur, latest) >= 0 {
		return LevelNone
	}
	min := Canonical(p.MinimumSupportedVersion)
	if min != "" && semver.IsValid(min) && semver.Compare(cur, min) < 0 {
		return LevelRequired
	}
	return LevelOptional
}

// IsBlocking 报告该判定是否应当拦住主界面。只有被有效策略确认的 required
// 才拦；offline 不拦，这是「网络故障不等于强制更新」原则的落点。
func (l Level) IsBlocking() bool { return l == LevelRequired }
