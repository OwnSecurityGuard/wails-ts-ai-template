package service

import (
	"sync"
	"testing"
)

func TestMemoryCredentialStorePriority(t *testing.T) {
	s := newMemoryCredentialStore("  env-secret  ")
	if !s.Has() || s.Get() != "env-secret" {
		t.Fatalf("环境变量未 Trim 或优先级不对：Has=%v Get=%q", s.Has(), s.Get())
	}
	s.Set("  override-secret  ")
	if got := s.Get(); got != "override-secret" {
		t.Fatalf("覆盖值 = %q, want override-secret", got)
	}
	// 空串是清除覆盖，回落到环境变量——不是把环境变量也一起清掉。
	s.Set("   ")
	if got := s.Get(); got != "env-secret" {
		t.Fatalf("清除后 = %q, want env-secret", got)
	}
}

func TestMemoryCredentialStoreWithoutEnv(t *testing.T) {
	s := newMemoryCredentialStore("   ")
	if s.Has() || s.Get() != "" {
		t.Fatalf("纯空白环境变量应视为未配置：Has=%v Get=%q", s.Has(), s.Get())
	}
	s.Set("override")
	if !s.Has() {
		t.Fatal("设置覆盖后 Has 应为 true")
	}
	s.Set("")
	if s.Has() || s.Get() != "" {
		t.Fatalf("清除后应为空：Has=%v Get=%q", s.Has(), s.Get())
	}
}

func TestMemoryCredentialStoreConcurrentAccess(t *testing.T) {
	s := newMemoryCredentialStore("env")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			s.Set("value")
			_ = s.Has()
			_ = s.Get()
		}(i)
	}
	wg.Wait()
	if got := s.Get(); got != "value" {
		t.Fatalf("并发后 = %q, want value", got)
	}
}
