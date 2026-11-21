import { createContext, useContext, useReducer, type Dispatch, type ReactNode } from "react";

import { DEFAULT_WORKSPACE_ID } from "@/lib/workspace-id";

// 只管 UI 全局状态：命令面板开关、聊天抽屉折叠、数据库详情选中行、
// 新建会话请求、当前工作区 id。主题走 next-themes、语言走 i18next，不搬家；
// 各页业务 state（sessions/messages/query/draft）留在页内。
// 工作区 id 放在这里是因为它跨页面共享：切一次，聊天/数据/首页同时换口径。
export type UIState = {
  paletteOpen: boolean;
  chatCollapsed: boolean;
  dbDetailId: number | null;
  workspaceId: number;
  // 计数器而不是布尔：面板连点两次"新建会话"也要各触发一次，布尔翻转会把第二次吞掉。
  chatCreateRequest: number;
};

export type UIAction =
  | { type: "palette/toggle" }
  | { type: "palette/close" }
  | { type: "chat/toggle-collapse" }
  | { type: "chat/request-create" }
  | { type: "workspace/set"; id: number }
  | { type: "db/open-detail"; id: number }
  | { type: "db/close-detail" };

const initial: UIState = {
  paletteOpen: false,
  chatCollapsed: false,
  dbDetailId: null,
  chatCreateRequest: 0,
  // 首帧用 id=1（迁移保证它恒存在），启动后 AppShell 读 Current() 校正到用户上次的工作区。
  workspaceId: DEFAULT_WORKSPACE_ID,
};

function reducer(state: UIState, action: UIAction): UIState {
  switch (action.type) {
    case "palette/toggle":
      return { ...state, paletteOpen: !state.paletteOpen };
    case "palette/close":
      return { ...state, paletteOpen: false };
    case "chat/toggle-collapse":
      return { ...state, chatCollapsed: !state.chatCollapsed };
    case "chat/request-create":
      return { ...state, chatCreateRequest: state.chatCreateRequest + 1 };
    case "workspace/set":
      return { ...state, workspaceId: action.id, dbDetailId: null, chatCreateRequest: state.chatCreateRequest + 1 };
    case "db/open-detail":
      return { ...state, dbDetailId: action.id };
    case "db/close-detail":
      return { ...state, dbDetailId: null };
  }
}

const UIContext = createContext<{ state: UIState; dispatch: Dispatch<UIAction> } | null>(null);

export function UIProvider({ children }: { children: ReactNode }) {
  const [state, dispatch] = useReducer(reducer, initial);
  return <UIContext.Provider value={{ state, dispatch }}>{children}</UIContext.Provider>;
}

export function useUI() {
  const ctx = useContext(UIContext);
  if (!ctx) throw new Error("useUI must be used within UIProvider");
  return ctx;
}
