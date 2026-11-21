import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { installUpdate, restartForUpdate, type UpdateStatus } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { subscribeUpdater } from "@/lib/events";
import { closeWindow } from "@/lib/window-controls";

type Phase = "idle" | "downloading" | "verifying" | "installing" | "ready" | "error";

// 强制更新页刻意只提供「安装 / 重试 / 退出」：没有跳过、稍后提醒，也没有
// 任何回到主界面的入口。只有当策略被有效确认（level=required）时才会渲染。
export function ForceUpdatePage({ status }: { status: UpdateStatus }) {
  const { t } = useTranslation();
  const [phase, setPhase] = useState<Phase>(status.readyToRestart ? "ready" : "idle");
  const [progress, setProgress] = useState(0);
  const [error, setError] = useState("");

  useEffect(() => subscribeUpdater({
    onProgress: (p) => setProgress(p.total > 0 ? Math.round((p.written / p.total) * 100) : 0),
    onStage: (stage) => setPhase(stage),
    onError: (e) => {
      setError(e.message);
      setPhase("error");
    },
  }), []);

  async function install() {
    setError("");
    setProgress(0);
    setPhase("downloading");
    try {
      await installUpdate();
    } catch (err) {
      setError(errorMessage(err));
      setPhase("error");
    }
  }

  async function restart() {
    try {
      await restartForUpdate();
    } catch (err) {
      setError(errorMessage(err));
      setPhase("error");
    }
  }

  const busy = phase === "downloading" || phase === "verifying" || phase === "installing";
  const phaseLabel = busy
    ? phase === "downloading" ? t("update:downloading") : phase === "verifying" ? t("update:verifying") : t("update:installing")
    : phase === "ready" ? t("update:ready") : "";

  return (
    <main className="flex min-h-screen items-center justify-center bg-background p-6 text-foreground">
      <Card className="w-full max-w-lg">
        <CardHeader>
          <CardTitle className="text-xl">{t("update:forceTitle")}</CardTitle>
          <CardDescription>{status.message || t("update:forceDesc")}</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-5">
          <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm">
            <dt className="text-muted-foreground">{t("update:currentVersion")}</dt>
            <dd className="text-right font-medium tabular-nums">v{status.currentVersion}</dd>
            <dt className="text-muted-foreground">{t("update:latestVersion")}</dt>
            <dd className="text-right font-medium tabular-nums">v{status.latestVersion || "—"}</dd>
            {status.minimumSupportedVersion ? (
              <>
                <dt className="text-muted-foreground">{t("update:minimumVersion")}</dt>
                <dd className="text-right font-medium tabular-nums">v{status.minimumSupportedVersion}</dd>
              </>
            ) : null}
          </dl>

          <div className="rounded-xl border bg-muted/30 p-3">
            <p className="mb-1 text-xs font-medium text-muted-foreground">{t("update:releaseNotes")}</p>
            <p className="whitespace-pre-wrap text-sm">{status.notes || t("update:noNotes")}</p>
          </div>

          {phaseLabel ? (
            <div className="flex flex-col gap-2">
              <p className="text-sm font-medium">{phaseLabel}</p>
              {phase === "downloading" ? (
                <div
                  role="progressbar"
                  aria-valuenow={progress}
                  aria-valuemin={0}
                  aria-valuemax={100}
                  className="h-2 w-full overflow-hidden rounded-full bg-muted"
                >
                  <div className="h-full bg-primary transition-all" style={{ width: `${progress}%` }} />
                </div>
              ) : null}
            </div>
          ) : null}

          {error ? (
            <p role="alert" className="text-sm text-destructive">{error}</p>
          ) : null}
          {!status.installEnabled ? (
            <p className="text-sm text-muted-foreground">{t("update:noChannel")}</p>
          ) : null}

          <div className="flex justify-end gap-2">
            {phase === "ready" ? (
              <Button onClick={() => void restart()}>{t("update:restart")}</Button>
            ) : (
              <>
                <Button variant="outline" onClick={closeWindow}>{t("update:quit")}</Button>
                <Button onClick={() => void install()} disabled={!status.installEnabled || busy}>
                  {phase === "error" ? t("update:retry") : t("update:downloadAndInstall")}
                </Button>
              </>
            )}
          </div>
        </CardContent>
      </Card>
    </main>
  );
}
