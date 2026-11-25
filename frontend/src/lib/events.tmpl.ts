// 事件层的唯一出口，规则与 api.ts 一致：feature 代码不直连 bindings/ 和 @wailsio/runtime。
// jsdom 里没有 wails 运行时，events.test.ts 用假 runtime 钉住订阅名与 payload 解包；
// 真机链路仍需端到端跑一次。
import { Events } from "@wailsio/runtime";

import { AiConfirm, AiDone, AiError, AiToken, AiTool, AiTrace } from "../../bindings/events";
import type { ConfirmEvent, ErrorEvent, ToolEvent, TraceEvent } from "../../bindings/{{.ModulePath}}/internal/ai/models";

// 五类事件都带 sessionId：handler 拿到它，由页面决定要不要消费。
// token/done 从裸文本 / void 改成结构体，解包只在这里做一次。
// ai:trace 排在 done/error 之后到，是这一轮的诊断快照（内存里，不落库）。
export type AiHandlers = {
  onToken: (delta: string, sessionId: number) => void;
  onTool: (event: ToolEvent) => void;
  onConfirm: (event: ConfirmEvent) => void;
  onError: (event: ErrorEvent) => void;
  onDone: (sessionId: number) => void;
  onTrace: (event: TraceEvent) => void;
};

// 返回一个"退掉全部订阅"的函数：Events.On 每个返回自己的 off（runtime src/events.ts:150），
// 这里合成一个，卸载时调一次就完。订阅是同步写入监听表的——先订阅再 sendChat，
// 就不存在"第一枚 token 丢了"的窗口。
// Wails 内置 Updater 事件不经过 RegisterEvent / bindgen，没有生成的常量可用，
// 所以在这里集中写一次字面量（与 pkg/updater/events.go 一一对应）。
export const UpdaterEvents = {
  CheckStarted: "wails:updater:check-started",
  UpdateAvailable: "wails:updater:update-available",
  NoUpdate: "wails:updater:no-update",
  DownloadStarted: "wails:updater:download-started",
  DownloadProgress: "wails:updater:download-progress",
  DownloadComplete: "wails:updater:download-complete",
  Verifying: "wails:updater:verifying",
  Installing: "wails:updater:installing",
  UpdateReady: "wails:updater:update-ready",
  Error: "wails:updater:error",
} as const;

export type UpdateProgress = { written: number; total: number; rate: number; provider?: string };
export type UpdateErrorInfo = { stage: string; message: string; provider?: string };

export type UpdaterHandlers = {
  onProgress?: (progress: UpdateProgress) => void;
  onStage?: (stage: "verifying" | "installing" | "ready") => void;
  onError?: (error: UpdateErrorInfo) => void;
};

// 返回退订函数，语义与 subscribeAi 一致。只订阅 UI 真正用得到的事件：
// 策略判定走 UpdateService.Status/Check，不从这里攒状态快照。
export function subscribeUpdater(handlers: UpdaterHandlers): () => void {
  const offs = [
    Events.On(UpdaterEvents.DownloadProgress, (event) => handlers.onProgress?.(event.data)),
    Events.On(UpdaterEvents.Verifying, () => handlers.onStage?.("verifying")),
    Events.On(UpdaterEvents.Installing, () => handlers.onStage?.("installing")),
    Events.On(UpdaterEvents.UpdateReady, () => handlers.onStage?.("ready")),
    Events.On(UpdaterEvents.Error, (event) => handlers.onError?.(event.data)),
  ];
  return () => {
    for (const off of offs) off();
  };
}

export function subscribeAi(handlers: AiHandlers): () => void {
  const offs = [
    // 类型来自生成的事件增强（eventdata.d.ts）：五类事件分别是 TokenEvent /
    // ToolEvent / ErrorEvent / DoneEvent / TraceEvent——不用手写 any，也不用写字面量事件名。
    Events.On(AiToken, (event) => handlers.onToken(event.data.delta, event.data.sessionId)),
    Events.On(AiTool, (event) => handlers.onTool(event.data)),
    Events.On(AiConfirm, (event) => handlers.onConfirm(event.data)),
    Events.On(AiError, (event) => handlers.onError(event.data)),
    Events.On(AiDone, (event) => handlers.onDone(event.data.sessionId)),
    Events.On(AiTrace, (event) => handlers.onTrace(event.data)),
  ];
  return () => {
    for (const off of offs) off();
  };
}
