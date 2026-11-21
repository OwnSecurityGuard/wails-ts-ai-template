import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { TraceWindowPage } from "@/features/trace/TraceWindowPage";
import type { AiHandlers } from "@/lib/events";

const api = vi.hoisted(() => ({
  currentWorkspace: vi.fn(),
  listSessions: vi.fn(),
  listWorkspaceTraces: vi.fn(),
}));
vi.mock("@/lib/api", () => api);

const events = vi.hoisted(() => ({ subscribeAi: vi.fn() }));
vi.mock("@/lib/events", () => events);

const controls = vi.hoisted(() => ({ minimizeWindow: vi.fn(), closeWindow: vi.fn() }));
vi.mock("@/lib/window-controls", () => controls);

const SESSIONS = [
  { id: 1, title: "会话一", model: "gpt-a", createdAt: "", updatedAt: "" },
  { id: 2, title: "会话二", model: "gpt-b", createdAt: "", updatedAt: "" },
];

function run(id: number, sessionId: number, model: string) {
  return {
    id,
    createdAt: "2026-11-21T08:00:00+08:00",
    trace: {
      sessionId,
      model,
      durationMs: 100,
      steps: [
        {
          kind: "tool", name: "query_items", detail: "", result: "", status: "ok",
          durationMs: 12, promptTokens: 0, completionTokens: 0, error: "",
        },
      ],
      promptTokens: 1, completionTokens: 2, totalTokens: 3, failure: "",
    },
  };
}

const RUNS = [run(2, 2, "gpt-b"), run(1, 1, "gpt-a")];
let captured: AiHandlers;

beforeEach(() => {
  vi.clearAllMocks();
  api.currentWorkspace.mockResolvedValue({ id: 1, name: "Default" });
  api.listSessions.mockResolvedValue(SESSIONS);
  api.listWorkspaceTraces.mockResolvedValue(RUNS);
  events.subscribeAi.mockImplementation((handlers: AiHandlers) => {
    captured = handlers;
    return () => {};
  });
});

describe("独立 Trace 窗口", () => {
  it("一次读出整个工作区的记录，卡片带会话名", async () => {
    render(<TraceWindowPage />);
    expect(await screen.findByRole("heading", { name: "gpt-a" })).toBeTruthy();
    expect(screen.getByRole("heading", { name: "gpt-b" })).toBeTruthy();
    expect(screen.getByText(/共 2 轮/)).toBeTruthy();
    expect(screen.getAllByText("会话一").length).toBeGreaterThan(0);
    expect(screen.getAllByText("query_items")).toHaveLength(2);
    expect(api.listWorkspaceTraces).toHaveBeenCalledWith(1, 100);
  });

  it("会话筛选只留下选中会话的记录", async () => {
    const user = userEvent.setup();
    render(<TraceWindowPage />);
    await screen.findByRole("heading", { name: "gpt-a" });
    await user.selectOptions(screen.getByRole("combobox", { name: "会话筛选" }), "2");
    expect(screen.queryByRole("heading", { name: "gpt-a" })).toBeNull();
    expect(screen.getByRole("heading", { name: "gpt-b" })).toBeTruthy();
  });

  it("收到 ai:trace 重读，token/tool/done 只更新状态条", async () => {
    render(<TraceWindowPage />);
    await screen.findByRole("heading", { name: "gpt-a" });
    expect(api.listWorkspaceTraces).toHaveBeenCalledTimes(1);

    await act(async () => {
      captured.onToken("你", 2);
    });
    expect(screen.getByText(/生成中 · 会话二/)).toBeTruthy();
    // token 不触发重读：一口气流式 token 不该把窗口刷爆。
    expect(api.listWorkspaceTraces).toHaveBeenCalledTimes(1);

    await act(async () => {
      captured.onTool({ sessionId: 2, callId: "c1", name: "query_items", status: "calling", detail: "" } as never);
    });
    expect(screen.getByText(/工具：query_items/)).toBeTruthy();

    await act(async () => {
      captured.onDone(2);
    });
    expect(screen.getByText("空闲")).toBeTruthy();

    await act(async () => {
      captured.onTrace(RUNS[0].trace as never);
    });
    expect(api.listWorkspaceTraces).toHaveBeenCalledTimes(2);
    expect(screen.getByText("记录已更新")).toBeTruthy();
  });

  it("最小化/关闭按钮走当前窗口的原生调用", async () => {
    const user = userEvent.setup();
    render(<TraceWindowPage />);
    await user.click(screen.getByRole("button", { name: "最小化" }));
    await user.click(screen.getByRole("button", { name: "关闭" }));
    expect(controls.minimizeWindow).toHaveBeenCalledTimes(1);
    expect(controls.closeWindow).toHaveBeenCalledTimes(1);
  });
});
