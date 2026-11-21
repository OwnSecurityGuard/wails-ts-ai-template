package update

import "testing"

func TestDecide(t *testing.T) {
	tests := []struct {
		name    string
		current string
		policy  Policy
		want    Level
	}{
		{
			name: "最新", current: "1.5.0",
			policy: Policy{LatestVersion: "1.5.0", MinimumSupportedVersion: "1.3.0"},
			want:   LevelNone,
		},
		{
			name: "可选更新", current: "1.4.0",
			policy: Policy{LatestVersion: "1.5.0", MinimumSupportedVersion: "1.3.0"},
			want:   LevelOptional,
		},
		{
			name: "低于最低支持版本", current: "1.2.0",
			policy: Policy{LatestVersion: "1.5.0", MinimumSupportedVersion: "1.3.0"},
			want:   LevelRequired,
		},
		{
			name: "更早的版本仍强制", current: "1.0.0",
			policy: Policy{LatestVersion: "1.5.0", MinimumSupportedVersion: "1.3.0"},
			want:   LevelRequired,
		},
		{
			name: "提高最低支持版本后旧版变强制", current: "1.4.0",
			policy: Policy{LatestVersion: "1.5.0", MinimumSupportedVersion: "1.5.0"},
			want:   LevelRequired,
		},
		{
			name: "没有最低支持版本时只做可选提示", current: "1.4.0",
			policy: Policy{LatestVersion: "1.5.0"},
			want:   LevelOptional,
		},
		{
			name: "v 前缀两边都容忍", current: "v1.4.0",
			policy: Policy{LatestVersion: "v1.5.0", MinimumSupportedVersion: "V1.3.0"},
			want:   LevelOptional,
		},
		{
			name: "兼容 Wails manifest 的 version 字段", current: "1.4.0",
			policy: Policy{Version: "1.5.0", MinimumSupportedVersion: "1.3.0"},
			want:   LevelOptional,
		},
		{
			name: "预发布版本低于正式版", current: "1.5.0-rc.1",
			policy: Policy{LatestVersion: "1.5.0", MinimumSupportedVersion: "1.3.0"},
			want:   LevelOptional,
		},
		{
			name: "构建元数据不参与优先级", current: "1.5.0+build.7",
			policy: Policy{LatestVersion: "1.5.0", MinimumSupportedVersion: "1.3.0"},
			want:   LevelNone,
		},
		{
			name: "本地版本比发布版新时不误报", current: "1.6.0",
			policy: Policy{LatestVersion: "1.5.0", MinimumSupportedVersion: "1.3.0"},
			want:   LevelNone,
		},
		{
			name: "非法本地版本不锁死", current: "dev",
			policy: Policy{LatestVersion: "1.5.0", MinimumSupportedVersion: "1.3.0"},
			want:   LevelOffline,
		},
		{
			name: "非法策略版本不锁死", current: "1.4.0",
			policy: Policy{LatestVersion: "latest"},
			want:   LevelOffline,
		},
		{
			name: "min 配错得比 latest 高时优先判为无更新", current: "1.5.0",
			policy: Policy{LatestVersion: "1.5.0", MinimumSupportedVersion: "2.0.0"},
			want:   LevelNone,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Decide(tt.current, tt.policy); got != tt.want {
				t.Fatalf("Decide(%q) = %q, want %q", tt.current, got, tt.want)
			}
		})
	}
}

func TestPolicyValidate(t *testing.T) {
	if err := (Policy{LatestVersion: "1.5.0", MinimumSupportedVersion: "1.3.0"}).Validate(); err != nil {
		t.Fatalf("valid policy rejected: %v", err)
	}
	if err := (Policy{}).Validate(); err == nil {
		t.Fatal("empty policy should be rejected")
	}
	if err := (Policy{Version: "1.5.0", MinimumSupportedVersion: "oops"}).Validate(); err == nil {
		t.Fatal("invalid minimumSupportedVersion should be rejected")
	}
}

func TestLevelIsBlocking(t *testing.T) {
	if !LevelRequired.IsBlocking() {
		t.Fatal("required must block the main UI")
	}
	for _, level := range []Level{LevelNone, LevelOptional, LevelOffline} {
		if level.IsBlocking() {
			t.Fatalf("%s must not block the main UI", level)
		}
	}
}
