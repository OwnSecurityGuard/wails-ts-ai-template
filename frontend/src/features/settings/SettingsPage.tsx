import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { CredentialCard } from "@/features/settings/CredentialCard";
import { UpdateCard } from "@/features/update/UpdateCard";
import { getAIConfig, saveAIConfig, type AIConfig } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { SettingDefaults } from "@/lib/settings-keys";

type Draft = { baseUrl: string; model: string; temperature: string; contextWindow: string; timeoutSeconds: string };

// 数字区间在前端挡，非空与业务校验留给后端（settings_service.go 的 SetAIConfig）。
// 分工的理由：JS 这边有个真陷阱——input[type=number] 的 value 永远是字符串，
// Number("") 还等于 0，不挡就会把"空"存成 0；而"必填"这种规则两边各写一份迟早分叉。
function parseNumbers(
  temperature: string,
  contextWindow: string,
  timeoutSeconds: string,
): Pick<AIConfig, "temperature" | "contextWindow" | "timeoutSeconds"> | null {
  if (temperature.trim() === "" || contextWindow.trim() === "" || timeoutSeconds.trim() === "") return null;
  const temp = Number(temperature);
  const window = Number(contextWindow);
  const seconds = Number(timeoutSeconds);
  if (!Number.isFinite(temp) || temp < 0 || temp > 2) return null;
  // 区间与 SetAIConfig 一致：temperature ∈ [0,2]、contextWindow ∈ (0,200]、timeoutSeconds ∈ (0,300]。
  if (!Number.isInteger(window) || window <= 0 || window > 200) return null;
  if (!Number.isInteger(seconds) || seconds <= 0 || seconds > 300) return null;
  return { temperature: temp, contextWindow: window, timeoutSeconds: seconds };
}

function toDraft(config: AIConfig): Draft {
  return {
    baseUrl: config.baseUrl,
    model: config.model,
    temperature: String(config.temperature),
    contextWindow: String(config.contextWindow),
    timeoutSeconds: String(config.timeoutSeconds),
  };
}

export function SettingsPage() {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<Draft | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  async function load() {
    setError(null);
    try {
      setDraft(toDraft(await getAIConfig()));
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  useEffect(() => {
    void load();
  }, []);

  function patch(next: Partial<Draft>) {
    setDraft((current) => (current ? { ...current, ...next } : current));
  }

  async function save() {
    if (!draft) return;
    setError(null);
    const numbers = parseNumbers(draft.temperature, draft.contextWindow, draft.timeoutSeconds);
    if (!numbers) {
      setError(t("settings:rangeInvalid"));
      return;
    }
    setSaving(true);
    try {
      // TrimSpace 前端做一次只是为了"提交的和显示的一致"；
      // Go 侧 SetAIConfig 还会再 trim 一遍（settings_service.go 里有实测注释），不是依赖它。
      await saveAIConfig({ baseUrl: draft.baseUrl.trim(), model: draft.model.trim(), ...numbers });
      setDraft(toDraft(await getAIConfig())); // 回读：库里存的是什么就显示什么
      toast.success(t("settings:saved"));
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  if (!draft && !error) {
    return (
      <div className="mx-auto flex w-full max-w-2xl flex-col gap-4">
        {Array.from({ length: 4 }, (_, index) => (
          <Skeleton key={index} className="h-16 w-full" />
        ))}
      </div>
    );
  }

  return (
    <div className="mx-auto flex w-full max-w-2xl flex-col gap-4">
      <Card>
        <CardHeader>
          <CardTitle className="text-sm font-medium">{t("settings:aiTitle")}</CardTitle>
          <CardDescription>{t("settings:aiHint")}</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          {draft ? (
            <>
              <Field>
                <FieldLabel htmlFor="base-url">{t("settings:baseUrl")}</FieldLabel>
                <Input
                  id="base-url"
                  value={draft.baseUrl}
                  placeholder={SettingDefaults.baseURL}
                  onChange={(event) => patch({ baseUrl: event.target.value })}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="model">{t("settings:model")}</FieldLabel>
                <Input
                  id="model"
                  value={draft.model}
                  placeholder="gpt-4o-mini"
                  onChange={(event) => patch({ model: event.target.value })}
                />
              </Field>
              <div className="grid gap-4 sm:grid-cols-2">
                <Field>
                  <FieldLabel htmlFor="temperature">{t("settings:temperature")}</FieldLabel>
                  <Input
                    id="temperature"
                    type="number"
                    step="0.1"
                    min="0"
                    max="2"
                    value={draft.temperature}
                    onChange={(event) => patch({ temperature: event.target.value })}
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="context-window">{t("settings:contextWindow")}</FieldLabel>
                  <Input
                    id="context-window"
                    type="number"
                    step="1"
                    min="1"
                    max="200"
                    value={draft.contextWindow}
                    onChange={(event) => patch({ contextWindow: event.target.value })}
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="timeoutSeconds">{t("settings:timeoutSeconds")}</FieldLabel>
                  <Input
                    id="timeoutSeconds"
                    type="number"
                    step="1"
                    min="1"
                    max="300"
                    value={draft.timeoutSeconds}
                    onChange={(event) => patch({ timeoutSeconds: event.target.value })}
                  />
                </Field>
              </div>
            </>
          ) : (
            <p className="text-sm text-muted-foreground">{t("common:loadFailed")}</p>
          )}
          {error ? (
            <p id="settings-error" role="alert" className="text-sm text-destructive">
              {error}
            </p>
          ) : null}
          <div>
            <Button size="sm" disabled={!draft || saving} onClick={() => void save()}>
              {saving ? t("settings:saving") : t("settings:save")}
            </Button>
          </div>
        </CardContent>
      </Card>

      <CredentialCard />
      <UpdateCard />
    </div>
  );
}
