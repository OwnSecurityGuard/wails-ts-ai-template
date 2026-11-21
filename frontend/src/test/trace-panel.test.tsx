import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { ChatPage } from "@/features/chat/ChatPage";
import type { AiHandlers } from "@/lib/events";
import { UIProvider } from "@/lib/ui-store";

// 和 chat.test.tsx 同一套 mock 缝：api.ts 与 events.ts。
const api = vi.hoisted(() => ({
  listSessions: vi.fn(),
  createSession: vi.fn(),
  deleteSession: vi.fn(),
  listMessages: vi.fn(),
  listTraces: vi.fn(),
  sendChat: vi.fn(),
  stopChat: vi.fn(),
  chatBusy: vi.fn(),
}));
vi.mock("@/lib/api", () => api);

const events = vi.hoisted(() => ({ subscribeAi: vi.fn() }));
vi.mock("@/lib/events", () => events);

const SESSION = {
  id: 1,
  title: "会话一",
  model: "gpt-test",
  createdAt: "2026-11-05T02:08:39+08:00",
  updatedAt: "2026-11-05T02:08:39+08:00",
};

// 一轮"模型要工具 → 工具跑 → 模型失败"的完整快照，形状与 ai.TraceEvent 一致。
const TRACE = {
  sessionId: 1,
  model: "gpt-test",
  durationMs: 1234,
  steps: [
    {
      kind: "model", name: "gpt-test", detail: "", result: "", status: "ok",
      durationMs: 300, promptTokens: 10, completionTokens: 0, error: "",
    },
    {
      kind: "tool", name: "query_items", detail: '{"name":"笔"}', result: '{"matched":1}',
      status: "ok", durationMs: 12, promptTokens: 0, completionTokens: 0, error: "",
    },
    {
      kind: "model", name: "gpt-test", detail: "", result: "", status: "failed",
      durationMs: 900, promptTokens: 20, completionTokens: 30, error: "upstream boom",
    },
  ],
  promptTokens: 30,
  completionTokens: 30,
  totalTokens: 60,
  failure: "upstream boom",
};

// 落库后的行：id/createdAt 来自 SQLite，trace 与事件同形。
const RUN = { id: 5, createdAt: "2026-11-19T08:00:00+08:00", trace: TRACE };

let captured: AiHandlers;

beforeEach(() => {
  vi.clearAllMocks();
  events.subscribeAi.mockImplementation((handlers: AiHandlers) => {
    captured = handlers;
    return () => {};
  });
  api.listSessions.mockResolvedValue([SESSION]);
  api.listMessages.mockResolvedValue([]);
  api.listTraces.mockResolvedValue([]);
  api.chatBusy.mockResolvedValue(false);
});

async function ready() {
  render(
    <UIProvider>
      <ChatPage />
    </UIProvider>,
  );
  // 侧栏出现会话 = bootstrap 落地、subscribeAi 已注册。
  await screen.findByText("会话一");
}

describe("TracePanel", () => {
  it("没有运行记录时不出现入口", async () => {
    await ready();
    expect(screen.queryByRole("button", { name: "运行记录" })).toBeNull();
  });

  it("读到记录后入口出现，点开按顺序列出每一步", async () => {
    api.listTraces.mockResolvedValue([RUN]);
    const user = userEvent.setup();
    await ready();

    const entry = await screen.findByRole("button", { name: "运行记录" });
    await user.click(entry);

    expect(await screen.findByText("最近 1 轮，新的在前")).toBeTruthy();
    // 摘要：模型名 + 总耗时 + token 汇总。模型名在卡片标题与模型 step 上各出现一次，
    // 这里只认标题那一个。
    expect(screen.getByRole("heading", { name: "gpt-test" })).toBeTruthy();
    expect(screen.getByText("共 1234ms")).toBeTruthy();
    expect(screen.getByText(/合计 60/)).toBeTruthy();

    // 三枚 step 都在，工具名与入参可见（排查"模型传错参数"靠的就是入参）。
    expect(screen.getByText("query_items")).toBeTruthy();
    expect(screen.getByText(/入参: \{"name":"笔"\}/)).toBeTruthy();
    expect(screen.getByText(/输出: \{"matched":1\}/)).toBeTruthy();

    // 整轮失败原因 + 单步错误各出现一次。
    expect(screen.getAllByText(/upstream boom/)).toHaveLength(2);
  });

  it("收到本会话的 ai:trace 后重读记录（Go 侧先落库再发事件）", async () => {
    await ready();
    expect(api.listTraces).toHaveBeenCalledTimes(1);

    // 事件到达时库里已经有这一轮，重读即可看到。
    api.listTraces.mockResolvedValue([RUN]);
    await act(async () => {
      captured.onTrace(TRACE as never);
    });

    expect(api.listTraces).toHaveBeenCalledTimes(2);
    expect(await screen.findByRole("button", { name: "运行记录" })).toBeTruthy();
  });

  it("别的会话的 ai:trace 不触发重读", async () => {
    await ready();
    act(() => captured.onTrace({ ...TRACE, sessionId: 99 } as never));

    expect(api.listTraces).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("button", { name: "运行记录" })).toBeNull();
  });
});
