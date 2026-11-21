import { ChartColumn, Copy, Database, MessageSquare, Wallet } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { getOverview, type Overview } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { formatCount, formatMoney } from "@/lib/format";
import { useUI } from "@/lib/ui-store";
import { cn } from "@/lib/utils";

export function DashboardPage() {
  const { t } = useTranslation();
  const { state: ui } = useUI();
  const [overview, setOverview] = useState<Overview | null>(null);
  const [failed, setFailed] = useState(false);

  const load = useCallback(async () => {
    if (ui.workspaceId === null) return;
    setFailed(false);
    // 换工作区先退回骨架：否则新数据回来前会显示上一个工作区的数字，看着像没切成功。
    setOverview(null);
    try {
      setOverview(await getOverview(ui.workspaceId));
    } catch (err) {
      // 失败要能被重试，所以这里既进 toast（瞬时提示）也留一份 inline 状态（可操作）。
      setFailed(true);
      setOverview(null);
      toast.error(errorMessage(err));
    }
  }, [ui.workspaceId]);

  useEffect(() => {
    void load();
    // 工作区一换就重读：统计的数字必须跟当前工作区一致。
  }, [load]);

  if (failed) {
    return (
      <div className="flex flex-col items-start gap-3">
        <p role="alert" className="text-sm text-destructive">
          {t("common:loadFailed")}
        </p>
        <Button variant="outline" size="sm" onClick={() => void load()}>
          {t("common:retry")}
        </Button>
      </div>
    );
  }

  // state 存原始 Overview，格式化只发生在 JSX 里：切语言时 useTranslation 订阅了
  // languageChanged，本页重渲染、数字立刻换分隔符。
  // 反过来（把已格式化的字符串存进 state）会留一个"切完语言数字还是旧格式"的 bug，
  // 而且只有跑起来、手点一次才看得见——模板最不该带这种坑。
  const cards = overview
    ? [
        { key: "dashboardSessions", value: formatCount(overview.sessions), icon: MessageSquare, hero: false },
        { key: "dashboardMessages", value: formatCount(overview.messages), icon: ChartColumn, hero: true },
        { key: "dashboardItems", value: formatCount(overview.itemCount), icon: Database, hero: false },
        { key: "dashboardItemValue", value: formatMoney(overview.itemValue), icon: Wallet, hero: false },
      ]
    : null;

  return (
    <div className="flex flex-col gap-4">
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {cards
          ? cards.map((card) => (
              <Card key={card.key} className={card.hero ? "bg-accent-warm text-background" : undefined}>
                <CardHeader>
                  <CardTitle
                    className={cn(
                      "flex items-center justify-between text-sm font-medium",
                      card.hero && "text-background/80",
                    )}
                  >
                    {t(`common:${card.key}`)}
                    <card.icon className="size-4" aria-hidden="true" />
                  </CardTitle>
                </CardHeader>
                <CardContent>
                  <p className="font-heading text-3xl font-semibold tabular-nums">{card.value}</p>
                </CardContent>
              </Card>
            ))
          : Array.from({ length: 4 }, (_, index) => (
              <Card key={index}>
                <CardHeader>
                  <Skeleton className="h-4 w-20" />
                </CardHeader>
                <CardContent>
                  <Skeleton className="h-8 w-24" />
                </CardContent>
              </Card>
            ))}
      </div>

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center justify-between text-sm font-medium">
            {t("common:dashboardDataDir")}
            <Button
              variant="ghost"
              size="xs"
              disabled={!overview?.dbDir}
              onClick={() => {
                // clipboard 可能整个不可用（浏览器非安全上下文）：同步抛错也要进 toast，
                // 所以用 async 包一层，让 catch 同时兜住同步与 Promise 失败。
                void (async () => {
                  try {
                    await navigator.clipboard.writeText(overview?.dbDir ?? "");
                    toast.success(t("common:copied"));
                  } catch (err) {
                    toast.error(errorMessage(err));
                  }
                })();
              }}
            >
              <Copy />
              {t("common:copyDir")}
            </Button>
          </CardTitle>
          <CardDescription className="break-all font-mono text-xs">{overview?.dbDir || "-"}</CardDescription>
        </CardHeader>
      </Card>

      <p className="text-xs text-muted-foreground">{t("common:dashboardHint")}</p>
    </div>
  );
}
