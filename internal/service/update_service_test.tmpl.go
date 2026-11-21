package service

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"{{.ModulePath}}/internal/update"
)

func TestUpdateServiceDisabled(t *testing.T) {
	s := NewUpdateService("1.4.0", t.TempDir(), "")
	st := s.Status()
	if st.Level != "offline" || st.Source != "disabled" {
		t.Fatalf("disabled status = %+v", st)
	}
	if st.InstallEnabled || s.Enabled() {
		t.Fatal("no channel configured, install must stay disabled")
	}
	if err := s.Install(); !errors.Is(err, ErrUpdatesDisabled) {
		t.Fatalf("Install error = %v, want ErrUpdatesDisabled", err)
	}
}

func TestUpdateServiceRestoresRequiredFromCache(t *testing.T) {
	dir := t.TempDir()
	policy := update.Policy{LatestVersion: "1.5.0", MinimumSupportedVersion: "1.3.0", Message: "已停止支持"}
	if err := (update.Cache{Path: filepath.Join(dir, "update-policy.json")}).Save(policy, time.Now()); err != nil {
		t.Fatal(err)
	}

	// 没有配置策略 URL：仍然能从缓存恢复强制约束，这是「已确认的强制更新继续受限」。
	s := NewUpdateService("1.2.0", dir, "")
	st := s.Status()
	if st.Level != "required" || st.Source != "cache" || st.Message != "已停止支持" {
		t.Fatalf("cached required status = %+v", st)
	}
}

func TestUpdateServiceCheckAndOfflineFallback(t *testing.T) {
	dir := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"version":"1.5.0","minimumSupportedVersion":"1.3.0"}`))
	}))
	s := NewUpdateService("1.4.0", dir, srv.URL)

	st := s.Check()
	if st.Level != "optional" || st.Source != "remote" || st.LatestVersion != "1.5.0" || st.CheckedAt == "" {
		t.Fatalf("remote status = %+v", st)
	}
	if _, _, ok := (update.Cache{Path: filepath.Join(dir, "update-policy.json")}).Load(); !ok {
		t.Fatal("policy was not cached")
	}

	srv.Close()
	st = s.Check()
	if st.Level != "optional" || st.Source != "cache" || st.LastError == "" {
		t.Fatalf("offline fallback status = %+v", st)
	}
}

func TestUpdateServiceOfflineWithoutCache(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	s := NewUpdateService("1.4.0", t.TempDir(), srv.URL)
	st := s.Check()
	if st.Level != "offline" || st.Source != "offline" || st.LastError == "" || st.InstallEnabled {
		t.Fatalf("offline status = %+v", st)
	}
}
