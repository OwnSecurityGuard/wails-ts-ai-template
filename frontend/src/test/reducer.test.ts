import { describe, expect, it } from "vitest";

import { initialStream, streamReducer } from "@/features/chat/reducer";
import type { StreamState, ToolChip } from "@/features/chat/reducer";

const RUNNING: StreamState = { running: true, text: "", tools: [] };

function chip(overrides: Partial<ToolChip> = {}): ToolChip {
  return { callId: "c1", name: "query_items", status: "calling", detail: "", ...overrides };
}

describe("streamReducer", () => {
  it("start 清掉上一轮的一切残留", () => {
    const dirty: StreamState = { running: false, text: "旧草稿", tools: [chip()] };
    expect(streamReducer(dirty, { type: "start" })).toEqual({
      running: true,
      text: "",
      tools: [],
    });
  });

  it("token 只在 running 时追加；一轮结束后迟到的 token 被丢弃", () => {
    let s = streamReducer(RUNNING, { type: "token", delta: "库存" });
    s = streamReducer(s, { type: "token", delta: " 42 件" });
    expect(s.text).toBe("库存 42 件");
    s = streamReducer(s, { type: "done" });
    s = streamReducer(s, { type: "token", delta: "迟到的" });
    expect(s.text).toBe("库存 42 件");
  });

  it("空 delta 原样返回同一个对象（不制造空气泡，也不惊动 React）", () => {
    expect(streamReducer(RUNNING, { type: "token", delta: "" })).toBe(RUNNING);
  });

  it("同 callId 的 calling→called 原地覆盖，只留一个芯片", () => {
    let s = streamReducer(RUNNING, { type: "tool", chip: chip() });
    s = streamReducer(s, { type: "tool", chip: chip({ status: "called" }) });
    expect(s.tools).toHaveLength(1);
    expect(s.tools[0].status).toBe("called");
  });

  it("不同 callId 按到达顺序追加", () => {
    let s = streamReducer(RUNNING, { type: "tool", chip: chip({ callId: "a" }) });
    s = streamReducer(s, { type: "tool", chip: chip({ callId: "b" }) });
    expect(s.tools.map((c) => c.callId)).toEqual(["a", "b"]);
  });

  it("error 结束一轮：清空半截草稿、保留工具过程", () => {
    let s = streamReducer(RUNNING, { type: "token", delta: "半截" });
    s = streamReducer(s, { type: "tool", chip: chip() });
    s = streamReducer(s, { type: "error" });
    expect(s).toEqual({ running: false, text: "", tools: [chip()] });
  });

  it("done 结束一轮但保留文本——等历史刷新来替换", () => {
    let s = streamReducer(RUNNING, { type: "token", delta: "完整回答" });
    s = streamReducer(s, { type: "done" });
    expect(s.running).toBe(false);
    expect(s.text).toBe("完整回答");
  });

  it("reset 回到初始状态", () => {
    const dirty: StreamState = { running: false, text: "x", tools: [chip()] };
    expect(streamReducer(dirty, { type: "reset" })).toBe(initialStream);
  });
});
