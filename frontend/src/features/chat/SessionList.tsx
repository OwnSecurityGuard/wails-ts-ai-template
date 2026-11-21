import { MessageSquare, PanelLeftClose, PanelLeftOpen, Plus, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";

import { Button } from "@/components/ui/button";
import type { ChatSession } from "@/lib/api";
import { cn } from "@/lib/utils";

export function SessionList({
  sessions,
  activeId,
  locked,
  collapsed,
  onToggleCollapse,
  onSelect,
  onCreate,
  onRequestDelete,
}: {
  sessions: ChatSession[];
  activeId: number | null;
  // locked = 这页正有一轮在跑：切换或删除会话会把事件引到错的会话上，先锁住（ChatPage 的 select 里还有一道守卫）。
  locked: boolean;
  collapsed: boolean;
  onToggleCollapse: () => void;
  onSelect: (id: number) => void;
  onCreate: () => void;
  onRequestDelete: (id: number) => void;
}) {
  const { t } = useTranslation();

  if (collapsed) {
    return (
      <aside className="flex min-h-0 flex-col items-center gap-2 border-r py-2">
        <Button
          size="icon-sm"
          variant="ghost"
          aria-label={t("chat:expandSessions")}
          onClick={onToggleCollapse}
        >
          <PanelLeftOpen />
        </Button>
        <MessageSquare className="size-4 text-muted-foreground" aria-hidden="true" />
        {/* 会话内容不卸载只藏起来：chat.test 的 ready() 与删除按钮断言依赖 DOM 常驻（计划三 §0.1 E3）。 */}
        <div hidden>
          <SessionRows
            sessions={sessions}
            activeId={activeId}
            locked={locked}
            onSelect={onSelect}
            onRequestDelete={onRequestDelete}
          />
        </div>
      </aside>
    );
  }

  return (
    <aside className="flex min-h-0 flex-col gap-2 border-r pr-2">
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-medium text-muted-foreground">{t("chat:sessionsTitle")}</h2>
        <div className="flex items-center gap-1">
          <Button size="xs" variant="ghost" onClick={onCreate}>
            <Plus />
            {t("chat:newSession")}
          </Button>
          <Button
            size="icon-sm"
            variant="ghost"
            aria-label={t("chat:collapseSessions")}
            onClick={onToggleCollapse}
          >
            <PanelLeftClose />
          </Button>
        </div>
      </div>
      {sessions.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t("chat:noSession")}</p>
      ) : (
        <SessionRows
          sessions={sessions}
          activeId={activeId}
          locked={locked}
          onSelect={onSelect}
          onRequestDelete={onRequestDelete}
        />
      )}
    </aside>
  );
}

function SessionRows({
  sessions,
  activeId,
  locked,
  onSelect,
  onRequestDelete,
}: {
  sessions: ChatSession[];
  activeId: number | null;
  locked: boolean;
  onSelect: (id: number) => void;
  onRequestDelete: (id: number) => void;
}) {
  const { t } = useTranslation();
  return (
    <ul className="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto">
      {sessions.map((session) => (
        <li
          key={session.id}
          className={cn(
            "flex items-center gap-1 rounded-md border-l-2 border-transparent px-2 py-1",
            session.id === activeId && "border-primary bg-accent",
          )}
        >
          <button
            type="button"
            className="flex-1 truncate text-left text-sm"
            aria-current={session.id === activeId ? "true" : undefined}
            disabled={locked}
            title={locked ? t("chat:runningHint") : undefined}
            onClick={() => onSelect(session.id)}
          >
            {session.title}
          </button>
          <Button
            size="xs"
            variant="ghost"
            aria-label={t("chat:deleteSession", { title: session.title })}
            disabled={locked}
            onClick={() => onRequestDelete(session.id)}
          >
            <Trash2 />
          </Button>
        </li>
      ))}
    </ul>
  );
}
