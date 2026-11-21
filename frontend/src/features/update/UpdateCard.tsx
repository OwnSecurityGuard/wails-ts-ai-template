import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  checkUpdate,
  getUpdateStatus,
  installUpdate,
  restartForUpdate,
  type UpdateStatus,
} from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { subscribeUpdater } from "@/lib/events";

// 可选更新的入口放在设置页：强制更新走 UpdateGate，不经过这里。
// 网络失败时保留上次状态并给出重试按钮——离线降级不弹窗打扰主流程。
export function UpdateCard() {
  const { t } = useTranslation();
  const [status, setStatus] = useState<UpdateStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    void getUpdateStatus().then(setStatus).catch((err) => setError(errorMessage(err)));
  }, []);

  useEffect(() => subscribeUpdater({
    onStage: (stage) => {
      if (stage === "ready") void getUpdateStatus().then(setStatus);
    },
    onError: (e) => {
      setError(e.message);
      setBusy(false);
    },
  }), []);

  async function check() {
    setBusy(true);
    setError("");
    try {
      setStatus(await checkUpdate());
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function install() {
    setBusy(true);
    setError("");
    try {
      await installUpdate();
      setStatus(await getUpdateStatus());
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function restart() {
    try {
      await restartForUpdate();
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  const headline = !status ? "…"
    : status.level === "optional" ? `${t("update:optional")} v${status.latestVersion || ""}`
    : status.level === "offline" ? t("update:offline")
    : t("update:upToDate");

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("update:title")}</CardTitle>
        <CardDescription>v{status?.currentVersion || "—"}</CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-3">
        <p className="text-sm">{headline}</p>
        {status?.source === "cache" ? (
          <p className="text-xs text-muted-foreground">
            {t("update:fromCache")}{status.lastError ? ` · ${status.lastError}` : ""}
          </p>
        ) : null}
        {status?.level === "optional" && status.notes ? (
          <p className="whitespace-pre-wrap text-sm text-muted-foreground">{status.notes}</p>
        ) : null}
        {error ? (
          <p role="alert" className="text-sm text-destructive">{error}</p>
        ) : null}
        <div className="flex gap-2">
          <Button size="sm" variant="outline" disabled={busy} onClick={() => void check()}>
            {busy ? t("update:checking") : t("update:check")}
          </Button>
          {status?.installEnabled && status.level !== "required" ? (
            <Button size="sm" disabled={busy} onClick={() => void install()}>
              {t("update:downloadAndInstall")}
            </Button>
          ) : null}
          {status?.readyToRestart ? (
            <Button size="sm" onClick={() => void restart()}>{t("update:restart")}</Button>
          ) : null}
        </div>
      </CardContent>
    </Card>
  );
}
