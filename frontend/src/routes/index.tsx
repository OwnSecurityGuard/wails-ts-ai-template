import type { LucideIcon } from "lucide-react";
import { ChartColumn, Database, FolderKanban, MessageSquare, Settings } from "lucide-react";
import type { ReactNode } from "react";
import { createHashRouter } from "react-router-dom";

import { AppShell } from "@/components/layout/AppShell";
import { ChatPage } from "@/features/chat/ChatPage";
import { DashboardPage } from "@/features/dashboard/DashboardPage";
import { DatabasePage } from "@/features/database/DatabasePage";
import { SettingsPage } from "@/features/settings/SettingsPage";
import { TraceWindowPage } from "@/features/trace/TraceWindowPage";
import { WorkspacePage } from "@/features/workspaces/WorkspacePage";

export type RouteView = {
  path: string;
  /** i18next 的 "ns:key"；导航和头部标题都从这一条取（见 routes.test.tsx 的对齐用例） */
  labelKey: string;
  /** 命令面板用的稳定英文关键词：切语言后仍能用 database/settings 搜到页面。 */
  keywords: string[];
  icon: LucideIcon;
  element: ReactNode;
};

// 顺序就是侧栏顺序。新增页面只改这张表：NavList、Header 和路由都读它。
export const routeViews: RouteView[] = [
  { path: "/", keywords: ["dashboard","overview","概览"], labelKey: "nav:dashboard", icon: ChartColumn, element: <DashboardPage /> },
  { path: "/database", keywords: ["database","data","数据"], labelKey: "nav:database", icon: Database, element: <DatabasePage /> },
  { path: "/chat", keywords: ["chat","ai","聊天"], labelKey: "nav:chat", icon: MessageSquare, element: <ChatPage /> },
  { path: "/workspaces", keywords: ["workspace","workspaces","工作区"], labelKey: "nav:workspaces", icon: FolderKanban, element: <WorkspacePage /> },
  { path: "/settings", keywords: ["settings","preferences","设置"], labelKey: "nav:settings", icon: Settings, element: <SettingsPage /> },
];

// 精确匹配优先："/" 只在 pathname 就是根时命中，其余按前缀（将来加 /database/xxx 也不会漏高亮）。
export function activeView(pathname: string): RouteView | undefined {
  return routeViews.find((view) =>
    view.path === "/" ? pathname === "/" : pathname === view.path || pathname.startsWith(`${view.path}/`),
  );
}

// 导出工厂而不是单例：测试里每条用例要一个干净的 router（RouterProvider 持有导航状态）。
export function createAppRouter() {
  return createHashRouter([
    // 独立 trace 窗口不挂 AppShell：它没有侧栏，也不参与主窗口的导航/命令面板。
    // 放在主路由前面，"/trace" 才不会被 AppShell 的无 path 父路由吃掉。
    { path: "/trace", element: <TraceWindowPage /> },
    { element: <AppShell />, children: routeViews.map((view) => ({ path: view.path, element: view.element })) },
  ]);
}
