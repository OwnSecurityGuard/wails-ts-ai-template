package service

import (
	"strings"
	"sync"
)

// credentialStore 是凭据边界：Has/Get/Set 三个动作，绝不提供持久化路径。
// 接口和实现都不导出——Wails 只绑定注册服务的导出方法，放在这里不会被送过边界。
type credentialStore interface {
	Has() bool
	Get() string
	Set(value string)
}

// memoryCredentialStore 只有进程内存：环境变量是底，设置页覆盖在上，退出即消失。
type memoryCredentialStore struct {
	mu       sync.Mutex
	env      string
	override string
}

func newMemoryCredentialStore(env string) *memoryCredentialStore {
	// 环境变量里填空格等于没填：否则 Has 报"有凭据"，Send 拿空白串去建模型。
	return &memoryCredentialStore{env: strings.TrimSpace(env)}
}

func (s *memoryCredentialStore) Get() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.override != "" {
		return s.override
	}
	return s.env
}

func (s *memoryCredentialStore) Has() bool {
	return s.Get() != ""
}

func (s *memoryCredentialStore) Set(value string) {
	s.mu.Lock()
	s.override = strings.TrimSpace(value)
	s.mu.Unlock()
}
