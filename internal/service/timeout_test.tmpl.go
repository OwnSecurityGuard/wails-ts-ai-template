package service

import (
	"context"
	"testing"
	"time"

	eimodel "github.com/cloudwego/eino/components/model"

	"{{.ModulePath}}/internal/ai"
	"{{.ModulePath}}/internal/store/model"
)

// 本文件的 factory 要观察 Timeout，不能用 newChat 那个固定 factory。
func newTimeoutChat(t *testing.T, factory ai.ModelFactory) *ChatService {
	t.Helper()
	s := newStore(t)
	if factory == nil {
		factory = func(context.Context, ai.ModelConfig) (eimodel.ToolCallingChatModel, error) {
			return &stubModel{}, nil
		}
	}
	em := &collectEmitter{}
	registry, gate := newTestTools(em)
	return NewChatService(s, NewSettingsService(s), "env-cred", factory, em, ai.NewRunner(), registry, gate)
}

func TestTimeoutFromSettingsIsPassedToModelFactory(t *testing.T) {
	var seen time.Duration
	s := newTimeoutChat(t, func(_ context.Context, cfg ai.ModelConfig) (eimodel.ToolCallingChatModel, error) {
		seen = cfg.Timeout
		return &stubModel{}, nil
	})
	cfg := AIConfig{BaseURL: "https://x", Model: "m", Temperature: 0.5, ContextN: 8, Timeout: 15}
	if err := s.settings.SetAIConfig(cfg); err != nil {
		t.Fatal(err)
	}
	session, err := s.CreateSession(model.DefaultWorkspaceID, "t")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(session.ID, "hi"); err != nil {
		t.Fatal(err)
	}
	if seen != 15*time.Second {
		t.Fatalf("factory 收到的 Timeout = %v, want 15s", seen)
	}
}

func TestInvalidTimeoutIsRejectedOnWrite(t *testing.T) {
	s := newTimeoutChat(t, nil)
	for _, timeout := range []int{-1, 301} {
		if err := s.settings.SetAIConfig(AIConfig{BaseURL: "https://x", Model: "m", Temperature: 0.5, ContextN: 8, Timeout: timeout}); err == nil {
			t.Errorf("Timeout=%d 应被拒绝", timeout)
		}
	}
}

func TestTimeoutDefaultWhenUnset(t *testing.T) {
	var seen time.Duration
	s := newTimeoutChat(t, func(_ context.Context, cfg ai.ModelConfig) (eimodel.ToolCallingChatModel, error) {
		seen = cfg.Timeout
		return &stubModel{}, nil
	})
	if err := s.settings.SetAIConfig(AIConfig{BaseURL: "https://x", Model: "m", Temperature: 0.5, ContextN: 8}); err != nil {
		t.Fatal(err)
	}
	session, err := s.CreateSession(model.DefaultWorkspaceID, "t")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(session.ID, "hi"); err != nil {
		t.Fatal(err)
	}
	if seen != ai.DefaultTimeout {
		t.Fatalf("未设置时 Timeout = %v, want %v", seen, ai.DefaultTimeout)
	}
}
