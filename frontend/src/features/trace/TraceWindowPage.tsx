import { Minus, X } from "lucide-react";
import { useCallback, useEffect, useState, type CSSProperties } from "react";
import { useTranslation } from "react-i18next";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { RunCard } from "@/features/chat/TracePanel";
import { currentWorkspace, listSessions, listWorkspaceTraces } from "@/lib/api";
import type { ChatSession, TraceRun } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { subscribeAi } from "@/lib/events";
import { cn } from "@/lib/utils";
import { closeWindow, minimizeWindow } from "@/lib/window-controls";

// 独立 trace 窗口的页面。不是聊天页抽屉的搬砖版：这里看的是整个工作区，
// 按会话筛选；抽屉只看当前会话。两者共用 RunCard，字段一改只改一处。
//
// 数据只从 SQLite 读，不在内存里攒事件快照：ai:trace 到达时 Go 侧已先落库，
// 收到事件只把 reloadAt +1 触发重读。token 只点亮"生成中"，不进列表——
// 一个窗口里每秒刷几十条 token 会把真正要查的工具记录冲掉。

const dragRegion = {
  "--wails-non-client-region": "caption",
  "--wails-draggable": "drag",
} as CSSProperties;

const buttonRegion = (kind: "minimize" | "close"): CSSProperties =>
  ({ "--wails-non-client-region": kind }) as CSSProperties;

export function TraceWindowPage() {
  const { t } = useTranslation();
  const [workspaceId, setWorkspaceId] = useState<number | null>(null);
  const [sessions, setSessions] = useState<ChatSession[]>([]);
  const [filterId, setFilterId] = useState(0); // 0 = 全部会话
  const [runs, setRuns] = useState<TraceRun[]>([]);
  const [loadError, setLoadError] = useState("");
  const [runningId, setRunningId] = useState<number | null>(null);
  const [lastEvent, setLastEvent] = useState("");
  const [reloadAt, setReloadAt] = useState(0);

  const load = useCallback(async (id: number) => {
    try {
      // 两次读互相独立，失败一个就整块报错：半张表比明确的失败更难排查。
      const [nextSessions, nextRuns] = await Promise.all([
        listSessions(id),
        listWorkspaceTraces(id, 100),
      ]);
      setSessions(nextSessions);
      setRuns(nextRuns);
      setLoadError("");
    } catch (err: unknown) {
      setLoadError(errorMessage(err));
    }
  }, []);

  useEffect(() => {
    let alive = true;
    void currentWorkspace()
      .then((ws) => {
        if (alive) setWorkspaceId(ws.id);
      })
      .catch((err: unknown) => {
        if (alive) setLoadError(errorMessage(err));
      });
    return () => {
      alive = false;
    };
  }, []);

  useEffect(() => {
    if (workspaceId === null) return;
    void load(workspaceId);
  }, [workspaceId, load, reloadAt]);

  useEffect(() => subscribeAi({
    // 观察窗不按 sessionId 丢帧——它的职责就是看所有会话。
    onToken: (_delta, sessionId) => {
      setRunningId((prev) => (prev === sessionId ? prev : sessionId));
    },
    onTool: (event) => {
      setRunningId(event.sessionId);
      setLastEvent(t("trace:lastTool", { name: event.name }));
    },
    // 观察窗只读，不替用户回答确认；请求会由主窗口处理或 Go 侧超时按拒绝。
    onConfirm: () => {},
    onError: () => {
      setRunningId(null);
      setLastEvent(t("trace:lastError"));
      setReloadAt((n) => n + 1);
    },
    onDone: (sessionId) => {
      setRunningId((prev) => (prev === sessionId ? null : prev));
      setLastEvent(t("trace:lastDone"));
    },
    onTrace: () => {
      setLastEvent(t("trace:lastTrace"));
      setReloadAt((n) => n + 1);
    },
  }), [t]);

  const sessionTitle = useCallback((id: number) => {
    return sessions.find((session) => session.id === id)?.title ?? t("trace:sessionUnknown", { id });
  }, [sessions, t]);

  const visibleRuns = filterId === 0 ? runs : runs.filter((run) => run.trace.sessionId === filterId);

  return (
    <div className="flex h-screen min-h-0 flex-col bg-background text-foreground">
      <header className="flex h-9 shrink-0 items-center gap-2 border-b bg-sidebar px-2 text-sm">
        <span className="font-semibold">{t("trace:title")}</span>
        <span className="text-muted-foreground">/</span>
        <span className="truncate text-muted-foreground">{t("trace:subtitle")}</span>
        <div data-testid="drag-region" className="h-full min-w-8 flex-1" style={dragRegion} />
        <button
          type="button"
          aria-label={t("common:windowMinimize")}
          className="flex h-full w-11 items-center justify-center hover:bg-accent"
          style={buttonRegion("minimize")}
          onClick={() => minimizeWindow()}
        >
          <Minus className="size-4" />
        </button>
        <button
          type="button"
          aria-label={t("common:windowClose")}
          className="flex h-full w-11 items-center justify-center hover:bg-destructive hover:text-primary-foreground"
          style={buttonRegion("close")}
          onClick={() => closeWindow()}
        >
          <X className="size-4" />
        </button>
      </header>

      <div className="flex min-h-0 flex-1 flex-col gap-3 p-4">
        <div className="flex items-center gap-2">
          <span
            aria-hidden="true"
            className={cn("size-2 shrink-0 rounded-full", runningId === null ? "bg-muted-foreground" : "bg-destructive")}
          />
          <span className="shrink-0 text-sm">
            {runningId === null ? t("trace:idle") : t("trace:running", { title: sessionTitle(runningId) })}
          </span>
          <span className="ml-auto truncate text-xs text-muted-foreground">{lastEvent}</span>
          <select
            aria-label={t("trace:sessionFilter")}
            className="h-8 max-w-48 rounded-md border bg-background px-2 text-xs"
            value={String(filterId)}
            onChange={(event) => setFilterId(Number(event.target.value))}
          >
            <option value="0">{t("trace:allSessions")}</option>
            {sessions.map((session) => (
              <option key={session.id} value={String(session.id)}>{session.title}</option>
            ))}
          </select>
          <Button
            variant="outline"
            size="sm"
            disabled={workspaceId === null}
            onClick={() => {
              if (workspaceId !== null) void load(workspaceId);
            }}
          >
            {t("trace:refresh")}
          </Button>
        </div>

        {loadError !== "" ? (
          <Alert variant="destructive">
            <AlertDescription className="break-words text-xs">{loadError}</AlertDescription>
          </Alert>
        ) : null}

        <div className="min-h-0 flex-1 overflow-y-auto pr-1">
          <div className="mb-2 flex items-baseline gap-2">
            <h2 className="text-sm font-medium">{t("trace:runs")}</h2>
            <span className="text-[11px] tabular-nums text-muted-foreground">
              {t("trace:runCount", { total: visibleRuns.length })}
            </span>
          </div>
          {visibleRuns.length === 0 ? (
            <div className="rounded-xl border border-dashed p-8 text-center">
              <p className="text-sm text-muted-foreground">{t("trace:noRuns")}</p>
              <p className="mt-1 text-xs text-muted-foreground">{t("trace:noRunsHint")}</p>
            </div>
          ) : (
            <ol className="flex flex-col gap-3">
              {visibleRuns.map((run) => (
                <RunCard key={run.id} run={run} sessionTitle={sessionTitle(run.trace.sessionId)} />
              ))}
            </ol>
          )}
        </div>
      </div>
    </div>
  );
}
