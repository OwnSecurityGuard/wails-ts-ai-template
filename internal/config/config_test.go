package config

import (
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
)

// 注意：xdg.DataHome 是包加载时（xdg.go 的 func init() { Reload() }）的一次性快照，
// t.Setenv 跑在 init 之后，光改环境变量不会反映到 xdg.DataHome（各平台同样如此，
// Windows 侧 paths_windows.go 里 XDG_DATA_HOME 优先于 %LOCALAPPDATA%）。
// 因此 setenv 后显式 xdg.Reload()，并用 t.Cleanup 复原全局；
// 不 Reload 的话 Load() 的 MkdirAll 会写到真实 %LOCALAPPDATA%，污染用户目录。

// useTempDataHome 把 XDG_DATA_HOME 指到临时目录并同步 xdg 的全局快照。
// t.Cleanup 必须注册在 t.Setenv 之前：LIFO 下它才会跑在环境变量还原之后，
// 否则 xdg.DataHome 会停在已删除的临时目录里。xdg 的快照时机见上面注释。
// 本包的测试必须串行：Reload() 改的是进程全局，加 t.Parallel() 会变成数据竞争。
func useTempDataHome(t *testing.T) string {
	dir := t.TempDir()
	t.Cleanup(func() { xdg.Reload() })
	t.Setenv("XDG_DATA_HOME", dir)
	xdg.Reload()
	return dir
}

func TestLoadDerivesPathsFromAppID(t *testing.T) {
	dir := useTempDataHome(t)
	// 显式给出 env key，验证它被原样读出（空值路径在下一例覆盖）。
	t.Setenv("WAILS_AI_API_KEY", "sk-test")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := filepath.Join(dir, AppID, "app.db")
	if filepath.Clean(cfg.DBPath) != filepath.Clean(want) {
		t.Errorf("DBPath = %q, want %q", cfg.DBPath, want)
	}
	if cfg.AIAPIKey != "sk-test" {
		t.Errorf("AIAPIKey = %q, want %q", cfg.AIAPIKey, "sk-test")
	}
}

func TestLoadWithoutKeyIsNotAnError(t *testing.T) {
	useTempDataHome(t)
	// os.Getenv 分不出「未设置」和「空值」，行为一致；用 t.Setenv 而非 Unsetenv
	// 才能在测试结束时自动还原，不把空缺漏给后面的用例。
	t.Setenv("WAILS_AI_API_KEY", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("缺 key 不该致命: %v", err)
	}
	if cfg.AIAPIKey != "" {
		t.Errorf("AIAPIKey = %q, want empty", cfg.AIAPIKey)
	}
}

func TestTempDataHomeDoesNotLeakGlobal(t *testing.T) {
	before := xdg.DataHome
	var inner string
	t.Run("inner", func(t *testing.T) { inner = useTempDataHome(t) })
	if xdg.DataHome == inner {
		t.Fatalf("xdg.DataHome 泄漏到已删除的临时目录 %q", xdg.DataHome)
	}
	if xdg.DataHome != before {
		t.Errorf("xdg.DataHome = %q, want 复原为 %q", xdg.DataHome, before)
	}
}
