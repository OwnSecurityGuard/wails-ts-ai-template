import { beforeEach, describe, expect, it, vi } from "vitest";

// events.ts 此前零测试（注释说"真实链路归端到端验收"），但事件名与 payload 形状
// 是跨进程契约：拼错一个名字就能让整条流式链静默失效。这里用假 runtime 钉住它。
const runtime = vi.hoisted(() => {
  const listeners = new Map<string, (event: { data: unknown }) => void>();
  return {
    listeners,
    on: vi.fn((name: string, cb: (event: { data: unknown }) => void) => {
      listeners.set(name, cb);
      return () => { listeners.delete(name); };
    }),
  };
});
vi.mock("@wailsio/runtime", () => ({
  Events: { On: runtime.on },
  // bindings/events/index.ts 在模块加载时冻结 Create.Events，mock 必须提供这个形状。
  Create: { Events: {} },
}));

import { subscribeAi } from "@/lib/events";

beforeEach(() => {
  runtime.listeners.clear();
  runtime.on.mockClear();
});

describe("subscribeAi", () => {
  it("订阅六个 AI 事件并把 data 分发给对应 handler", () => {
    const handlers = {
      onToken: vi.fn(), onTool: vi.fn(), onConfirm: vi.fn(), onError: vi.fn(), onDone: vi.fn(), onTrace: vi.fn(),
    };
    subscribeAi(handlers);
    expect([...runtime.listeners.keys()].sort()).toEqual(
      ["ai:confirm", "ai:done", "ai:error", "ai:token", "ai:tool", "ai:trace"],
    );

    runtime.listeners.get("ai:token")?.({ data: { sessionId: 7, delta: "你好" } });
    runtime.listeners.get("ai:tool")?.({ data: { sessionId: 7, callId: "c1", status: "calling" } });
    runtime.listeners.get("ai:confirm")?.({ data: { sessionId: 7, id: "1", tool: "workspace_write", args: "{}" } });
    runtime.listeners.get("ai:error")?.({ data: { sessionId: 7, code: "ai.failed", msg: "x" } });
    runtime.listeners.get("ai:done")?.({ data: { sessionId: 7 } });
    runtime.listeners.get("ai:trace")?.({ data: { sessionId: 7, model: "gpt-4o", steps: [] } });

    expect(handlers.onToken).toHaveBeenCalledWith("你好", 7);
    expect(handlers.onTool).toHaveBeenCalledWith({ sessionId: 7, callId: "c1", status: "calling" });
    expect(handlers.onConfirm).toHaveBeenCalledWith({ sessionId: 7, id: "1", tool: "workspace_write", args: "{}" });
    expect(handlers.onError).toHaveBeenCalledWith({ sessionId: 7, code: "ai.failed", msg: "x" });
    expect(handlers.onDone).toHaveBeenCalledWith(7);
    expect(handlers.onTrace).toHaveBeenCalledWith({ sessionId: 7, model: "gpt-4o", steps: [] });
  });

  it("返回的退订函数把六个监听全摘掉", () => {
    const off = subscribeAi({
      onToken: vi.fn(), onTool: vi.fn(), onConfirm: vi.fn(), onError: vi.fn(), onDone: vi.fn(), onTrace: vi.fn(),
    });
    expect(runtime.listeners.size).toBe(6);
    off();
    expect(runtime.listeners.size).toBe(0);
  });
});
