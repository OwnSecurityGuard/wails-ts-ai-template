// 一轮流式的纯状态机。不 import 任何绑定/运行时：事件在 ChatPage 转换成型后 dispatch 进来。
// 形状全部可脱机测（src/test/reducer.test.ts），这是 §1.2 把它单列成文件的原因。

export type ToolStatus = "calling" | "called" | "failed";

export type ToolChip = {
  callId: string;
  name: string;
  status: ToolStatus;
  detail: string;
};

export type StreamState = {
  running: boolean;
  text: string;
  tools: ToolChip[];
};

export type StreamAction =
  | { type: "start" }
  | { type: "token"; delta: string }
  | { type: "tool"; chip: ToolChip }
  | { type: "error" }
  | { type: "done" }
  | { type: "reset" };

export const initialStream: StreamState = { running: false, text: "", tools: [] };

export function streamReducer(state: StreamState, action: StreamAction): StreamState {
  switch (action.type) {
    case "start":
      return { running: true, text: "", tools: [] };
    case "token":
      if (!state.running || action.delta === "") return state;
      return { ...state, text: state.text + action.delta };
    case "tool": {
      if (!state.running) return state;
      // 同 callId 覆盖：calling 与 called 是两条事件（§0.8 D 形状表的事件 1/2），芯片只有一个。
      // failed 只会由 Runner 补发（Task 19 的 fail()），前端不自己造。
      const idx = state.tools.findIndex((chip) => chip.callId === action.chip.callId);
      if (idx === -1) return { ...state, tools: [...state.tools, action.chip] };
      const tools = state.tools.slice();
      tools[idx] = action.chip;
      return { ...state, tools };
    }
    case "error":
      // 一轮中止：半截文本不落库（Finish 只在完整回复时调用），这里也不留草稿；
      // 工具过程保留，看得出停在哪一步。错误本体走页面自己的 state——
      // 事件 payload 是小写 {code,msg}，跟抛错的 {Code,Msg} 不是一套形状（§0.8 H）。
      return { running: false, text: "", tools: state.tools };
    case "done":
      // text/tools 先留着，等 ChatPage 刷完历史再 reset 换下去，避免中间闪出空屏。
      return { ...state, running: false };
    case "reset":
      return initialStream;
  }
}
