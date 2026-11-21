package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestHTTPSourceFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/json" {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}
		_, _ = w.Write([]byte(`{"version":"1.5.0","minimumSupportedVersion":"1.3.0","message":"请更新"}`))
	}))
	defer srv.Close()

	src, err := NewHTTPSource(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	p, err := src.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.Latest() != "1.5.0" || p.MinimumSupportedVersion != "1.3.0" || p.Message != "请更新" {
		t.Fatalf("unexpected policy: %+v", p)
	}
}

func TestHTTPSourceFetchFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
	}{
		{"404 不是无更新", http.StatusNotFound, `{"version":"1.5.0"}`},
		{"500", http.StatusInternalServerError, `{}`},
		{"坏 JSON", http.StatusOK, `{oops`},
		{"非法版本", http.StatusOK, `{"version":"latest"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			src, _ := NewHTTPSource(srv.URL)
			if _, err := src.Fetch(context.Background()); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestNewHTTPSourceRejectsNonHTTP(t *testing.T) {
	if _, err := NewHTTPSource("ftp://example.com/policy.json"); err == nil {
		t.Fatal("non-http URL should be rejected")
	}
}

func TestCacheRoundTrip(t *testing.T) {
	cache := Cache{Path: filepath.Join(t.TempDir(), "nested", "update-policy.json")}
	p := Policy{LatestVersion: "1.5.0", MinimumSupportedVersion: "1.3.0", Message: "必须更新"}
	at := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	if err := cache.Save(p, at); err != nil {
		t.Fatal(err)
	}
	got, gotAt, ok := cache.Load()
	if !ok || got.Latest() != p.Latest() || got.Message != p.Message || !gotAt.Equal(at) {
		t.Fatalf("cache round trip: ok=%v policy=%+v at=%v", ok, got, gotAt)
	}

	// Windows 的 Go FileMode 对普通文件恒为 0666，chmod 断言在那里无意义。
	if runtime.GOOS != "windows" {
		info, err := os.Stat(cache.Path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("cache must be private, got %v", info.Mode().Perm())
		}
	}
}

func TestCacheIgnoresCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update-policy.json")
	if err := os.WriteFile(path, []byte(`{"version":"not-semver"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := (Cache{Path: path}).Load(); ok {
		t.Fatal("invalid cached policy must be ignored")
	}
}

func TestCacheEmptyPathIsNoop(t *testing.T) {
	cache := Cache{}
	if _, _, ok := cache.Load(); ok {
		t.Fatal("empty path should never load")
	}
	if err := cache.Save(Policy{LatestVersion: "1.0.0"}, time.Now()); err != nil {
		t.Fatal(err)
	}
}
