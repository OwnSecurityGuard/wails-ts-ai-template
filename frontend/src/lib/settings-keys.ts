// 与 internal/store/model/setting.go 的键常量逐条对齐；白名单本身是
// internal/store/repo_settings.go 的 defaults（写错的键会被 SettingsRepo.Set 挡成
// settings.invalid_key）。两边的一致性由 internal/store/settings_keys_parity_test.go 钉。
export const SettingKeys = {
  Language: "ui.language",
  AIBaseURL: "ai.base_url",
  AIModel: "ai.model",
  AITemperature: "ai.temperature",
  AIContextWindow: "ai.context_window",
  AITimeout: "ai.timeout_seconds",
} as const;

// 与 model.DefaultBaseURL / DefaultModel / DefaultTemp / DefaultContext 对齐。
// 只当 placeholder 用：真实值一律从库里读（getAIConfig），别拿这里的常量当初始值——
// 那会让"用户存过的配置"在页面上显示成默认值，看着像数据丢了。
export const SettingDefaults = {
  baseURL: "https://api.openai.com/v1",
  model: "gpt-4o-mini",
  temperature: "0.7",
  contextWindow: "20",
  timeout: "60",
} as const;
