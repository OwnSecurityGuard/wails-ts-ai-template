import { useTranslation } from "react-i18next";

import { Alert, AlertDescription } from "@/components/ui/alert";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import type { TraceRun, TraceStep } from "@/lib/api";
import { cn } from "@/lib/utils";

// 运行记录视图：数据来自 SQLite（ai_trace / ai_trace_step），一轮一张卡片，新的在前。
//
// 这里不认识 ai:trace 事件——收尾时 Go 侧先落库再发事件，页面收到事件只是"该重读了"，
// 所以从第一轮起就没有"内存快照和历史列表打架"的问题。
//
// i18n 的 keySeparator 是关掉的（见 i18n/index.ts），key 不能写成 traceKind.model，
// 否则会被当成一个平铺字面量而查不到。
const KIND_KEY: Record<string, string> = {
  model: "chat:traceKindModel",
  tool: "chat:traceKindTool",
};

// 时间戳由 Go 侧以 RFC3339 序列化。用 toLocaleString 而不是自己拼格式：
// 模板不该替用户决定日期顺序。解析失败就原样显示，别在抽屉里塞一个 "Invalid Date"。
function stamp(iso: string): string {
  const when = new Date(iso);
  return Number.isNaN(when.getTime()) ? iso : when.toLocaleString();
}

function StepRow({ step, index }: { step: TraceStep; index: number }) {
  const { t } = useTranslation();
  const failed = step.status === "failed";
  const tokens = step.promptTokens + step.completionTokens;

  return (
    <li
      className={cn(
        "rounded-lg border bg-card p-2.5",
        failed && "border-destructive/40 bg-destructive/5",
      )}
    >
      <div className="flex items-center gap-2">
        <span className="shrink-0 rounded-full border bg-muted px-2 py-0.5 text-[11px] text-muted-foreground">
          {t(KIND_KEY[step.kind] ?? "chat:traceKindOther")}
        </span>
        <span className="truncate text-sm" title={step.name}>
          {step.name === "" ? `#${index + 1}` : step.name}
        </span>
        <span className="ml-auto shrink-0 text-xs tabular-nums text-muted-foreground">
          {step.durationMs}ms
        </span>
      </div>

      {step.detail !== "" ? (
        <p className="mt-1.5 line-clamp-2 break-all font-mono text-[11px] text-muted-foreground">
          {t("chat:traceArgs")}: {step.detail}
        </p>
      ) : null}
      {step.result !== "" ? (
        <p className="mt-1 line-clamp-2 break-all font-mono text-[11px] text-muted-foreground">
          {t("chat:traceResult")}: {step.result}
        </p>
      ) : null}
      {step.error !== "" ? (
        <p className="mt-1 break-words text-[11px] text-destructive">{step.error}</p>
      ) : null}
      {tokens > 0 ? (
        <p className="mt-1 text-[11px] tabular-nums text-muted-foreground">
          {t("chat:traceStepTokens", { prompt: step.promptTokens, completion: step.completionTokens })}
        </p>
      ) : null}
    </li>
  );
}

// 导出给独立 trace 窗口复用：卡片渲染只有一份，抽屉和观察窗不会各自长出一套字段名。
// sessionTitle 只有跨会话视图才传；抽屉里本来就知道自己在看哪个会话。
export function RunCard({ run, sessionTitle }: { run: TraceRun; sessionTitle?: string }) {
  const { t } = useTranslation();
  const trace = run.trace;
  // bindgen 把 Go 的 slice 声明成 `| null`：空 steps 和没有 steps 都按空列表处理。
  const steps = trace.steps ?? [];

  return (
    <li className="rounded-xl border bg-muted/30 p-3">
      <div className="flex items-baseline gap-2">
        {sessionTitle ? (
          <span className="shrink-0 rounded-full border bg-background px-2 py-0.5 text-[11px] text-muted-foreground">
            {sessionTitle}
          </span>
        ) : null}
        <h3 className="truncate text-sm font-medium">{trace.model || "—"}</h3>
        <span className="ml-auto shrink-0 text-[11px] tabular-nums text-muted-foreground">
          {stamp(run.createdAt)}
        </span>
      </div>
      <p className="mt-0.5 text-[11px] tabular-nums text-muted-foreground">
        {t("chat:traceDuration", { ms: trace.durationMs })}
      </p>

      {trace.totalTokens > 0 ? (
        <p className="mt-1 text-[11px] tabular-nums text-muted-foreground">
          {t("chat:traceTokens", {
            prompt: trace.promptTokens,
            completion: trace.completionTokens,
            total: trace.totalTokens,
          })}
        </p>
      ) : null}

      {trace.failure !== "" ? (
        <Alert variant="destructive" className="mt-2">
          <AlertDescription className="break-words text-xs">{trace.failure}</AlertDescription>
        </Alert>
      ) : null}

      {steps.length === 0 ? (
        <p className="mt-2 text-xs text-muted-foreground">{t("chat:traceEmpty")}</p>
      ) : (
        <ol className="mt-2 flex flex-col gap-2">
          {steps.map((step, index) => (
            <StepRow key={`${index}-${step.kind}`} step={step} index={index} />
          ))}
        </ol>
      )}
    </li>
  );
}

export function TracePanel({
  runs,
  open,
  onOpenChange,
}: {
  runs: TraceRun[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation();

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent closeLabel={t("common:close")} className="w-full sm:max-w-md">
        <SheetHeader>
          <SheetTitle>{t("chat:traceTitle")}</SheetTitle>
          <SheetDescription>
            {runs.length > 0 ? t("chat:traceDesc", { total: runs.length }) : null}
          </SheetDescription>
        </SheetHeader>

        <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-4 pb-4">
          {runs.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t("chat:traceNone")}</p>
          ) : (
            <ol className="flex flex-col gap-3">
              {runs.map((run) => (
                <RunCard key={run.id} run={run} />
              ))}
            </ol>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
