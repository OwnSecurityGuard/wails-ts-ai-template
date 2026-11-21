import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { hasCredential, setCredential } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

export function CredentialCard() {
  const { t } = useTranslation();
  const [configured, setConfigured] = useState(false);
  const [draft, setDraft] = useState("");
  const [error, setError] = useState<string | null>(null);

  async function refresh() {
    setError(null);
    try {
      setConfigured(await hasCredential());
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  useEffect(() => {
    void refresh();
  }, []);

  async function submit(next: string) {
    setError(null);
    try {
      await setCredential(next);
      setDraft("");
      await refresh();
      toast.success(t(next === "" ? "settings:credentialCleared" : "settings:credentialSaved"));
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-2">
          <CardTitle className="text-sm font-medium">{t("settings:credentialTitle")}</CardTitle>
          {/* 状态用徽章表达，值本身永不回显：后端只给 bool，界面上就没有"读回来看一眼"这条路。 */}
          <Badge variant={configured ? "secondary" : "outline"}>
            {configured ? t("settings:credentialConfigured") : t("settings:credentialMissing")}
          </Badge>
        </div>
        <CardDescription>{t("settings:credentialHint")}</CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-3">
        <Field>
          <FieldLabel htmlFor="credential">{t("settings:credentialLabel")}</FieldLabel>
          <Input
            id="credential"
            type="password"
            name="credential"
            aria-invalid={Boolean(error)}
            aria-describedby={error ? "credential-error" : undefined}
            // 不给浏览器自动填充/保存的机会：这是本地模板演示的凭据，不该被密码管理器抄走。
            autoComplete="off"
            value={draft}
            onChange={(event) => setDraft(event.target.value)}
          />
        </Field>
        {error ? (
          <div id="credential-error" role="alert" className="flex flex-col gap-2">
            <p className="text-sm text-destructive">{error}</p>
            <Button size="sm" variant="outline" onClick={() => void refresh()}>
              {t("common:retry")}
            </Button>
          </div>
        ) : null}
        <div className="flex gap-2">
          <Button size="sm" disabled={draft.trim() === ""} onClick={() => void submit(draft.trim())}>
            {t("settings:credentialSave")}
          </Button>
          <Button size="sm" variant="outline" onClick={() => void submit("")}>
            {t("settings:credentialClear")}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
