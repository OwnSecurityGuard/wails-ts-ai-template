import { ListTree, Send, Square } from "lucide-react";
import { useCallback, useEffect, useReducer, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Textarea } from "@/components/ui/textarea";
import { MessageList } from "@/features/chat/MessageList";
import { SessionList } from "@/features/chat/SessionList";
import { initialStream, streamReducer } from "@/features/chat/reducer";
import type { ToolChip, ToolStatus } from "@/features/chat/reducer";
import { TracePanel } from "@/features/chat/TracePanel";
import {
  chatBusy,
  confirmTool,
  createSession,
  deleteSession,
  listMessages,
  listSessions,
  listTraces,
  sendChat,
  stopChat,
} from "@/lib/api";
import type { ChatMessage, ChatSession, ConfirmEvent, TraceRun } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { subscribeAi } from "@/lib/events";
import { useUI } from "@/lib/ui-store";
import { cn } from "@/lib/utils";

export function ChatPage() {
  const { t, i18n } = useTranslation();
  // 页面的 stream reducer 也占着 dispatch 这个名字，UI store 的另起别名。
  const { state: ui, dispatch: uiDispatch } = useUI();
  const [sessions, setSessions] = useState<ChatSession[]>([]);
  const [activeId, setActiveId] = useState<number | null>(null);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [stream, dispatch] = useReducer(streamReducer, initialStream);
  const [turnError, setTurnError] = useState<{ code: string; msg: string } | null>(null);
  const [draft, setDraft] = useState("");
  // 当前的运行记录（落库的 ai:trace）。刻意不塞进 streamReducer：那个状态机在 done
  // 之后会被 reset 清空，而记录要留着给用户回看，生命周期比流式气泡长得多。
  // 也不留内存快照：Go 侧是先落库再发 ai:trace，收到事件后重读一遍就是唯一事实源。
  const [traces, setTraces] = useState<TraceRun[]>([]);
  const [traceOpen, setTraceOpen] = useState(false);
  const [confirmId, setConfirmId] = useState<number | null>(null);
  // 副作用工具的确认请求队列：同时来多枚时不互相覆盖，按到达顺序答复。
  const [toolConfirms, setToolConfirms] = useState<ConfirmEvent[]>([]);

  const activeIdRef = useRef<number | null>(null);
  activeIdRef.current = activeId;

  const refreshMessages = useCallback(async (id: number | null) => {
    if (id === null) {
      setMessages([]);
      return;
    }
    try {
      setMessages(await listMessages(id));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }, []);

  // 运行记录是附加视图：读失败不打扰用户（最常见的情形是会话刚好被删掉），
  // 保持上一次的内容比弹一个"查不到会话"更有用。
  const refreshTraces = useCallback(async (id: number | null) => {
    if (id === null) {
      setTraces([]);
      return;
    }
    try {
      setTraces(await listTraces(id));
    } catch {
      // 忽略：见上。
    }
  }, []);

  useEffect(() => {
    const unsubscribe = subscribeAi({
      // 单轮 Runner 仍锁着切会话，但事件自带归属后就不再靠"当前只有一轮"这个假设：
      // 串到别的会话的帧直接丢，避免后台会话/多窗口接进来时串台。
      onToken: (delta, sessionId) => {
        if (sessionId !== activeIdRef.current) return;
        dispatch({ type: "token", delta });
      },
      onTool: (event) => {
        if (event.sessionId !== activeIdRef.current) return;
        dispatch({
          type: "tool",
          // status 的值域就是那三个常量：Go 侧由 Task 18 的断言测试钉住，
          // 发送点只有 Task 19 的 Runner。JS 不再枚举一遍，收窄交给类型。
          chip: {
            callId: event.callId,
            name: event.name,
            status: event.status as ToolStatus,
            detail: event.detail,
          } satisfies ToolChip,
        });
      },
      // 归属对不上的确认没人会答：当场拒绝，别让它一直挂到工具超时。
      onConfirm: (event) => {
        if (event.sessionId !== activeIdRef.current) {
          void confirmTool(event.id, false).catch(() => {});
          return;
        }
        setToolConfirms((prev) => [...prev, event]);
      },
      onError: (event) => {
        if (event.sessionId !== activeIdRef.current) return;
        dispatch({ type: "error" });
        // event 本身就是 {code,msg}（JSON tag 生成的小写字段），直接进 state。
        setTurnError(event);
        // 用户消息在 Send 里已落库：失败也要重读，否则界面上这一条没了。
        void refreshMessages(activeIdRef.current);
      },
      onDone: (sessionId) => {
        if (sessionId !== activeIdRef.current) return;
        // 先重读历史，再把这轮的气泡换下去——顺序反了会闪一下空屏。
        void refreshMessages(activeIdRef.current).then(() => dispatch({ type: "reset" }));
      },
      // trace 在 done/error 之后到，且 Go 侧已经先落库：这里只需重读一轮，
      // 抽屉里就会多出刚刚这一条。串台的帧同样按 sessionId 丢掉。
      onTrace: (event) => {
        if (event.sessionId !== activeIdRef.current) return;
        void refreshTraces(event.sessionId);
      },
    });

    // 工作区一换，先把上一区的会话/消息/记录全部撤掉再读新的。
    // 不清的话新列表回来前会短暂显示上一区的对话，跟"已经切换"的提示自相矛盾。
    setSessions([]);
    setActiveId(null);
    setMessages([]);
    setTraces([]);
    setTurnError(null);
    setTraceOpen(false);
    setToolConfirms([]);
    dispatch({ type: "reset" });

    void (async () => {
      if (ui.workspaceId === null) return;
      try {
        const list = await listSessions(ui.workspaceId);
        setSessions(list);
        const first = list.length > 0 ? list[0].id : null;
        setActiveId(first);
        await refreshMessages(first);
        void refreshTraces(first);
        if (await chatBusy()) {
          // 进页面时已有一轮在跑（订阅跟着页面，早前的 token 错过就错过了）：
          // 这里只点亮停止按钮并锁住操作，done/error 落地时重读历史把正文补全。
          dispatch({ type: "start" });
        }
      } catch (err) {
        toast.error(errorMessage(err));
      }
    })();

    return unsubscribe;
  }, [refreshMessages, refreshTraces, ui.workspaceId]);

  // 命令面板的"新建会话"经计数器进来（布尔会吞连点，Task 33）。
  // 跳过首挂载：ref 初始等于当前值，只有后续递增才触发。
  const createRequestRef = useRef(ui.chatCreateRequest);
  useEffect(() => {
    if (ui.chatCreateRequest !== createRequestRef.current) {
      createRequestRef.current = ui.chatCreateRequest;
      void addSession();
    }
  }, [ui.chatCreateRequest]);

  async function send() {
    const text = draft.trim();
    if (text === "" || activeId === null || stream.running) return;
    setTurnError(null);
    dispatch({ type: "start" });
    try {
      await sendChat(activeId, text);
      setDraft("");
      await refreshMessages(activeId);
    } catch (err) {
      // Send 的同步失败（空文本/没配置/无凭据/已在跑）：当场抛，走通用错误通道。
      dispatch({ type: "error" });
      toast.error(errorMessage(err));
    }
  }

  function stop() {
    // 在跑的轮次被取消会发 ai:error(ai.run_cancelled)，收尾由 onError 一条路负责；
    // 没在跑时 Stop 返回 false 也不报错，点了无害。
    void stopChat().catch((err: unknown) => toast.error(errorMessage(err)));
  }

  async function addSession() {
    if (ui.workspaceId === null) return;
    try {
      const session = await createSession(ui.workspaceId, t("chat:newSession"));
      setSessions((prev) => [...prev, session]);
      setActiveId(session.id);
      dispatch({ type: "reset" });
      setTurnError(null);
      setTraces([]);
      await refreshMessages(session.id);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  function select(id: number) {
    // 跑着的时候切会话 = 把事件引到别的会话上。禁用是 SessionList 做的，
    // 这条守卫防的是键盘或程序化调用绕过它。
    if (stream.running) return;
    setActiveId(id);
    dispatch({ type: "reset" });
    setTurnError(null);
    setTraceOpen(false);
    void refreshMessages(id);
    void refreshTraces(id);
  }

  async function answerToolConfirm(id: string, approved: boolean) {
    // 先出队：Go 侧可能已经超时，回传的 false 不是需要打扰用户的错误。
    setToolConfirms((prev) => prev.filter((item) => item.id !== id));
    try {
      await confirmTool(id, approved);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function confirmDeleteSession() {
    const id = confirmId;
    if (id === null) return;
    try {
      await deleteSession(id);
      const rest = sessions.filter((session) => session.id !== id);
      setSessions(rest);
      const next = activeId === id ? (rest.length > 0 ? rest[0].id : null) : activeId;
      setActiveId(next);
      setConfirmId(null);
      await refreshMessages(next);
      void refreshTraces(next);
      toast.success(t("chat:deleted"));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  // 事件里的错误按码取文案（和 §0.3 对抛错的约定一致），未登记的码显示后端 Msg，不显示裸键。
  const errorKnown = turnError ? i18n.exists(`errors:${turnError.code}`) : false;
  const errorText = turnError
    ? errorKnown
      ? t(`errors:${turnError.code}`)
      : turnError.msg
    : null;
  // 已有文案时仍把原始 Msg 附在下面：GUI 构建里 stderr 没人看，诊断文本得有界面落点。
  const rawError = turnError?.msg.trim() ?? "";

  return (
    <div
      className={cn(
        "grid h-full min-h-0 gap-4",
        ui.chatCollapsed ? "grid-cols-[2.5rem_1fr]" : "grid-cols-[16rem_1fr]",
      )}
    >
      <SessionList
        sessions={sessions}
        activeId={activeId}
        locked={stream.running}
        collapsed={ui.chatCollapsed}
        onToggleCollapse={() => uiDispatch({ type: "chat/toggle-collapse" })}
        onSelect={select}
        onCreate={() => void addSession()}
        onRequestDelete={(id) => setConfirmId(id)}
      />
      <div className="flex min-h-0 flex-col gap-3">
        {errorText !== null ? (
          <Alert variant="destructive">
            <AlertDescription className="space-y-1">
              <span>{errorText}</span>
              {errorKnown && rawError !== "" && rawError !== errorText ? (
                <span className="block break-words text-xs opacity-70">{rawError}</span>
              ) : null}
            </AlertDescription>
          </Alert>
        ) : null}
        <MessageList messages={messages} stream={stream} />
        {/* 浮动输入卡片：边框与按钮内嵌，不再和消息区抢一条水平线。 */}
        <div data-slot="chat-composer" className="rounded-xl border bg-card p-2 shadow-sm">
          <Textarea
            value={draft}
            rows={2}
            className="border-0 bg-transparent shadow-none focus-visible:ring-0"
            placeholder={t("chat:inputPlaceholder")}
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={(event) => {
              // isComposing 那条是给 Wails 的 webview 用的：中文输入法里"确认候选词"的
              // Enter 也带 key === "Enter"，不挡每次组字都会误发一条。jsdom 不模拟
              // 输入法组合，这条判断在测试里恒假——它是真机上会咬人的守卫。
              if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) {
                event.preventDefault();
                void send();
              }
            }}
          />
          <div className="flex items-center justify-between gap-2 pt-1">
            {/* 只在真有过运行记录时出现：空抽屉比没有入口更让人困惑。 */}
            {traces.length > 0 ? (
              <Button variant="ghost" size="sm" onClick={() => setTraceOpen(true)}>
                <ListTree />
                {t("chat:traceOpen")}
              </Button>
            ) : (
              <span />
            )}
            {stream.running ? (
              <Button variant="outline" size="sm" onClick={stop}>
                <Square />
                {t("chat:stop")}
              </Button>
            ) : (
              <Button size="sm" disabled={activeId === null || draft.trim() === ""} onClick={() => void send()}>
                <Send />
                {t("chat:send")}
              </Button>
            )}
          </div>
        </div>
      </div>

      <TracePanel runs={traces} open={traceOpen} onOpenChange={setTraceOpen} />

      <Dialog
        open={confirmId !== null}
        onOpenChange={(next: boolean) => {
          if (!next) setConfirmId(null);
        }}
      >
        <DialogContent closeLabel={t("common:close")}>
          <DialogHeader>
            <DialogTitle>{t("chat:deleteConfirmTitle")}</DialogTitle>
            <DialogDescription>{t("chat:deleteConfirmHint")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirmId(null)}>
              {t("chat:cancel")}
            </Button>
            <Button variant="destructive" onClick={() => void confirmDeleteSession()}>
              {t("chat:confirmDelete")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={toolConfirms.length > 0}
        onOpenChange={(next: boolean) => {
          if (!next && toolConfirms[0]) void answerToolConfirm(toolConfirms[0].id, false);
        }}
      >
        <DialogContent closeLabel={t("common:close")}>
          <DialogHeader>
            <DialogTitle>{t("chat:toolConfirmTitle")}</DialogTitle>
            <DialogDescription>{t("chat:toolConfirmHint", { name: toolConfirms[0]?.tool ?? "" })}</DialogDescription>
          </DialogHeader>
          <pre className="max-h-40 overflow-auto whitespace-pre-wrap break-all rounded-md bg-muted p-3 text-xs">
            {toolConfirms[0]?.args || t("chat:toolConfirmNoArgs")}
          </pre>
          <DialogFooter>
            <Button variant="outline" onClick={() => {
              if (toolConfirms[0]) void answerToolConfirm(toolConfirms[0].id, false);
            }}>
              {t("chat:toolReject")}
            </Button>
            <Button onClick={() => {
              if (toolConfirms[0]) void answerToolConfirm(toolConfirms[0].id, true);
            }}>
              {t("chat:toolAllow")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
