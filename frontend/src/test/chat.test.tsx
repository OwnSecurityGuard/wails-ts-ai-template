import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { ChatPage } from "@/features/chat/ChatPage";
import type { AiHandlers } from "@/lib/events";
import { UIProvider, useUI } from "@/lib/ui-store";

// mock 的两个缝就是 §1.2 定的那两个出口：api.ts 与 events.ts。
const api = vi.hoisted(() => ({
  listSessions: vi.fn(),
  createSession: vi.fn(),
  deleteSession: vi.fn(),
  listMessages: vi.fn(),
  sendChat: vi.fn(),
  stopChat: vi.fn(),
  chatBusy: vi.fn(),
  confirmTool: vi.fn(),
}));
vi.mock("@/lib/api", () => api);

// events.ts 的真身在 jsdom 里是死代码（没有 wails 运行时），mock 掉换到整页的事件入口。
const events = vi.hoisted(() => ({ subscribeAi: vi.fn() }));
vi.mock("@/lib/events", () => events);

const S1 = {
  id: 1,
  title: "会话一",
  model: "gpt-test",
  createdAt: "2026-11-05T02:08:39+08:00",
  updatedAt: "2026-11-05T02:08:39+08:00",
};
const S2 = { ...S1, id: 2, title: "会话二" };
const S3 = { ...S1, id: 3, title: "会话三" };
const M1 = {
  id: 11,
  sessionId: 1,
  role: "user",
  content: "查库存",
  toolName: "",
  createdAt: "2026-11-05T02:08:39+08:00",
};
const M2 = { ...M1, id: 12, role: "assistant", content: "库存 42 件" };

let captured: AiHandlers;
let off: () => void;

beforeEach(() => {
  vi.clearAllMocks();
  off = vi.fn();
  events.subscribeAi.mockImplementation((handlers: AiHandlers) => {
    captured = handlers;
    return off;
  });
  api.listSessions.mockResolvedValue([S1, S2]);
  api.listMessages.mockResolvedValue([M1, M2]);
  api.chatBusy.mockResolvedValue(false);
  api.sendChat.mockResolvedValue(undefined);
  api.stopChat.mockResolvedValue(true);
  api.confirmTool.mockResolvedValue(true);
  api.createSession.mockResolvedValue(S3);
  api.deleteSession.mockResolvedValue(undefined);
});

async function ready() {
  render(<UIProvider><ChatPage /></UIProvider>);
  // 侧栏出现第二条会话 = bootstrap（列会话 + 读第一个的消息 + 查 busy）都落地了。
  await screen.findByText("会话二");
}

function box() {
  return screen.getByPlaceholderText(/问点什么/);
}

async function startTurn(user: ReturnType<typeof userEvent.setup>) {
  await user.type(box(), "帮我查库存");
  await user.click(screen.getByRole("button", { name: "发送" }));
  await waitFor(() => expect(api.sendChat).toHaveBeenCalled());
}

describe("ChatPage", () => {
  it("进入页面：侧栏列出会话、主屏是第一个会话的消息；离开时退订事件", async () => {
    const view = render(<UIProvider><ChatPage /></UIProvider>);
    await screen.findByText("会话二");
    expect(screen.getByText("会话一")).toHaveAttribute("aria-current", "true");
    expect(screen.getByText("查库存")).toBeInTheDocument();
    expect(api.listMessages).toHaveBeenCalledWith(1);
    expect(events.subscribeAi).toHaveBeenCalledTimes(1);
    view.unmount();
    expect(off).toHaveBeenCalledTimes(1);
  });

  it("点发送：sendChat 收到 (当前会话 id, 文本)，输入框清空并立刻重读历史", async () => {
    const user = userEvent.setup();
    await ready();
    await user.type(box(), "帮我查库存");
    await user.click(screen.getByRole("button", { name: "发送" }));
    await waitFor(() => expect(api.sendChat).toHaveBeenCalledWith(1, "帮我查库存"));
    expect(box()).toHaveValue("");
    // 用户消息在 Send 里先落库再起 Runner：回复还没回来，历史也必须重读一次才能看见它。
    await waitFor(() => expect(api.listMessages).toHaveBeenCalledTimes(2));
  });

  it("Enter 直接发送，Shift+Enter 不发送", async () => {
    const user = userEvent.setup();
    await ready();
    // 换行要写完整的"按下 Shift→按 Enter→放开 Shift"：`{Shift>}{/Enter}` 里的 `{/Enter}` 只是
    // keyup，不产生字符，实测 textarea 得到的是"第一行第二行"（计划那句就插不进换行）。
    await user.type(box(), "第一行{Shift>}{Enter}{/Shift}第二行");
    expect(api.sendChat).not.toHaveBeenCalled();
    expect(box()).toHaveValue("第一行\n第二行");
    await user.type(box(), "{Enter}");
    await waitFor(() => expect(api.sendChat).toHaveBeenCalledWith(1, "第一行\n第二行"));
  });

  it("流式文本攒进气泡，done 之后被落库的完整回答替换", async () => {
    const user = userEvent.setup();
    await ready();
    await startTurn(user);
    await act(async () => {
      captured.onToken("流式", 1);
      captured.onToken("回答中", 1);
    });
    expect(screen.getByText("流式回答中")).toBeInTheDocument();
    api.listMessages.mockResolvedValueOnce([M1, { ...M2, content: "落库的完整回答" }]);
    await act(async () => {
      captured.onDone(1);
    });
    expect(await screen.findByText("落库的完整回答")).toBeInTheDocument();
    expect(screen.queryByText("流式回答中")).toBeNull();
  });

  it("别的会话的事件被丢弃，当前会话的照常落地", async () => {
    const user = userEvent.setup();
    await ready();
    await startTurn(user);
    await act(async () => {
      captured.onToken("串台文本", 2);
      captured.onDone(2);
    });
    expect(screen.queryByText("串台文本")).toBeNull();
    await act(async () => {
      captured.onToken("本轮文本", 1);
    });
    expect(await screen.findByText("本轮文本")).toBeInTheDocument();
  });

  it("同 callId 从 calling 到 called：只有一个芯片，文案跟着变", async () => {
    const user = userEvent.setup();
    await ready();
    await startTurn(user);
    await act(async () => {
      captured.onTool({ sessionId: 1, callId: "c1", name: "query_items", status: "calling", detail: "" });
    });
    expect(await screen.findByText("正在调用 query_items")).toBeInTheDocument();
    await act(async () => {
      captured.onTool({ sessionId: 1, callId: "c1", name: "query_items", status: "called", detail: "" });
    });
    expect(screen.getByText("已调用 query_items")).toBeInTheDocument();
    expect(screen.queryAllByText(/query_items/)).toHaveLength(1);
  });

  it("工具失败：芯片转 failed、横幅取登记码的文案、一轮结束", async () => {
    const user = userEvent.setup();
    await ready();
    await startTurn(user);
    await act(async () => {
      captured.onTool({ sessionId: 1, callId: "c1", name: "query_items", status: "calling", detail: "" });
      // 真链路里这条 failed 芯片是 Runner 补发的（Task 19 的 fail），事件测试按到达顺序模拟。
      captured.onTool({ sessionId: 1, callId: "c1", name: "query_items", status: "failed", detail: "" });
      captured.onError({ sessionId: 1, code: "ai.tool_failed", msg: "sqlite: no such table" });
    });
    expect(await screen.findByRole("alert")).toHaveTextContent("工具调用失败");
    // 有登记码时译文仍优先，但原始 Msg 必须同屏可见——它是唯一的诊断现场。
    expect(screen.getByRole("alert")).toHaveTextContent("sqlite: no such table");
    expect(screen.getByText("调用失败 query_items")).toBeInTheDocument();
    // 轮次结束：停止按钮消失，发送按钮回来（errors.json 有这条码，才轮得到中文文案）。
    expect(screen.queryByRole("button", { name: "停止" })).toBeNull();
    expect(screen.getByRole("button", { name: "发送" })).toBeInTheDocument();
  });

  it("取消：运行中出现停止按钮，点了调 Stop，取消事件按码出文案", async () => {
    const user = userEvent.setup();
    await ready();
    await startTurn(user);
    await user.click(screen.getByRole("button", { name: "停止" }));
    await waitFor(() => expect(api.stopChat).toHaveBeenCalled());
    await act(async () => {
      captured.onError({ sessionId: 1, code: "ai.run_cancelled", msg: "generation cancelled" });
    });
    expect(await screen.findByRole("alert")).toHaveTextContent("已取消本次生成");
  });

  it("新建会话切过去；删除要先弹对话框，确认后删掉并重读", async () => {
    const user = userEvent.setup();
    await ready();
    await user.click(screen.getByRole("button", { name: "新会话" }));
    await waitFor(() => expect(api.createSession).toHaveBeenCalledWith(1, "新会话"));
    expect(await screen.findByText("会话三")).toBeInTheDocument();
    expect(api.listMessages).toHaveBeenLastCalledWith(3);

    await user.click(screen.getByRole("button", { name: "删除会话 会话一" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("删除会话？")).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "删除" }));
    await waitFor(() => expect(api.deleteSession).toHaveBeenCalledWith(1));
    expect(screen.queryByText("会话一")).toBeNull();
  });

  it("折叠会话抽屉：内容藏起来但 DOM 还在；展开恢复", async () => {
    const user = userEvent.setup();
    await ready();
    await user.click(screen.getByRole("button", { name: "收起会话列表" }));
    // hidden 属性藏内容。getByText 不看可见性（只按 DOM 文本匹配），所以这里用
    // not.toBeVisible() 断言"看不见"，同时节点仍在——正是不用 Sheet 的理由（计划三 §0.1 E3）。
    expect(screen.getByText("会话二")).not.toBeVisible();
    await user.click(screen.getByRole("button", { name: "展开会话列表" }));
    expect(screen.getByText("会话二")).toBeVisible();
  });

  it("副作用工具确认：弹对话框，允许后把 id 和决定回传", async () => {
    const user = userEvent.setup();
    await ready();
    act(() => {
      captured.onConfirm({ sessionId: 1, id: "req-1", tool: "workspace_write", args: "{\"path\":\"a.txt\"}" });
    });
    expect(await screen.findByText("允许执行这个工具？")).toBeInTheDocument();
    expect(screen.getByText(/workspace_write/)).toBeInTheDocument();
    expect(screen.getByText("{\"path\":\"a.txt\"}")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "允许" }));
    await waitFor(() => expect(api.confirmTool).toHaveBeenCalledWith("req-1", true));
  });

  it("副作用工具确认：拒绝不回传允许；别的会话的请求当场拒绝", async () => {
    const user = userEvent.setup();
    await ready();
    act(() => {
      captured.onConfirm({ sessionId: 2, id: "other", tool: "workspace_write", args: "{}" });
    });
    await waitFor(() => expect(api.confirmTool).toHaveBeenCalledWith("other", false));

    act(() => {
      captured.onConfirm({ sessionId: 1, id: "req-2", tool: "workspace_write", args: "{}" });
    });
    expect(await screen.findByText("允许执行这个工具？")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "拒绝" }));
    await waitFor(() => expect(api.confirmTool).toHaveBeenCalledWith("req-2", false));
  });

  it("ui-store 的新建请求：挂载后消费计数器，自动建会话", async () => {
    function Requester() {
      const { dispatch } = useUI();
      return <button onClick={() => dispatch({ type: "chat/request-create" })}>req</button>;
    }
    const user = userEvent.setup();
    render(
      <UIProvider>
        <ChatPage />
        <Requester />
      </UIProvider>,
    );
    await screen.findByText("会话二");
    await user.click(screen.getByText("req"));
    await waitFor(() => expect(api.createSession).toHaveBeenCalledWith(1, "新会话"));
    expect(await screen.findByText("会话三")).toBeInTheDocument();
  });
});
