import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";

import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import type { StreamState, ToolStatus } from "@/features/chat/reducer";
import type { ChatMessage } from "@/lib/api";
import { cn } from "@/lib/utils";

// E9 的三态文案。key 用 Record<ToolStatus, …> 钉住：加第四个状态而忘了加文案，tsc 当场报。
const STATUS_KEY: Record<ToolStatus, string> = {
  calling: "chat:toolCalling",
  called: "chat:toolCalled",
  failed: "chat:toolFailed",
};

// 芯片三态配色。文案是单一文本节点（chat.test 的 queryAllByText 计数为 1 契约，§0.2）。
const CHIP_CLASS: Record<ToolStatus, string> = {
  calling: "border-border bg-muted text-muted-foreground",
  called: "border-primary/40 bg-primary/10 text-primary",
  failed: "border-destructive/40 bg-destructive/10 text-destructive",
};

export function MessageList({
  messages,
  stream,
}: {
  messages: ChatMessage[];
  stream: StreamState;
}) {
  const { t } = useTranslation();
  const anchor = useRef<HTMLDivElement>(null);
  const showBubble = stream.text !== "" || stream.tools.length > 0;
  const rows = messages.filter((message) => message.role === "user" || message.role === "assistant");
  const empty = rows.length === 0 && !showBubble;

  // 流式输出逐 token 到达，不跟随滚动的话长回复会"看不见"。
  // 用 scrollIntoView 而不是手动改 scrollTop：jsdom 里有桩，浏览器里也处理滚动容器。
  useEffect(() => {
    anchor.current?.scrollIntoView?.({ block: "end" });
  }, [messages, stream.text]);

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto py-2">
      {empty ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t("chat:historyEmptyTitle")}</EmptyTitle>
            <EmptyDescription>{t("chat:historyEmptyHint")}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <>
          {rows.map((message) => (
            <div
              key={message.id}
              data-slot={message.role === "user" ? "user-bubble" : "assistant-bubble"}
              className={
                message.role === "user"
                  ? "ml-auto max-w-[80%] whitespace-pre-wrap rounded-2xl rounded-br-sm bg-primary px-3 py-2 text-sm text-primary-foreground"
                  : "mr-auto max-w-[80%] whitespace-pre-wrap rounded-2xl rounded-bl-sm border bg-card px-3 py-2 text-sm"
              }
            >
              {message.content}
            </div>
          ))}
          {showBubble ? (
            <div className="mr-auto flex max-w-[80%] flex-col gap-1">
              <div className="flex flex-wrap gap-1">
                {stream.tools.map((chip) => (
                  <span
                    key={chip.callId}
                    className={cn(
                      "rounded-full border px-2.5 py-0.5 text-xs",
                      CHIP_CLASS[chip.status],
                    )}
                  >
                    {t(STATUS_KEY[chip.status], { name: chip.name })}
                  </span>
                ))}
              </div>
              {stream.text !== "" ? (
                <p aria-live="polite" className="whitespace-pre-wrap rounded-2xl rounded-bl-sm border bg-card px-3 py-2 text-sm">
                  {stream.text}
                  {stream.running ? (
                    <span aria-hidden="true" className="ml-0.5 inline-block h-3.5 w-1.5 animate-pulse bg-primary align-[-2px]" />
                  ) : null}
                </p>
              ) : null}
            </div>
          ) : null}
        </>
      )}
      <div ref={anchor} data-scroll-anchor aria-hidden="true" />
    </div>
  );
}
