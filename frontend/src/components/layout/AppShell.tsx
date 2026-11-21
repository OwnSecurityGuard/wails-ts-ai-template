import { Command } from "lucide-react";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { Outlet } from "react-router-dom";
import { toast } from "sonner";

import { CommandPalette } from "@/components/CommandPalette";
import { NavList } from "@/components/layout/NavList";
import { TitleBar } from "@/components/layout/TitleBar";
import { WorkspaceSwitcher } from "@/components/layout/WorkspaceSwitcher";
import { Button } from "@/components/ui/button";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarInset,
  SidebarProvider,
  SidebarRail,
} from "@/components/ui/sidebar";
import { Toaster } from "@/components/ui/sonner";
import { currentWorkspace } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { UIProvider, useUI } from "@/lib/ui-store";

function Shell() {
  const { t } = useTranslation();
  const { dispatch } = useUI();

  // 启动时读一次当前工作区：所有页面都等这个 id 才加载各自的数据。
  // 后端是"当前工作区"的唯一事实源，前端不在多窗口间各自缓存一份。
  useEffect(() => {
    let alive = true;
    void currentWorkspace()
      .then((ws) => {
        if (alive) dispatch({ type: "workspace/set", id: ws.id });
      })
      .catch((err: unknown) => toast.error(errorMessage(err)));
    return () => {
      alive = false;
    };
  }, [dispatch]);

  // 工作区 id 来自后端 Current()，启动时校正一次即为"当前"；切区走下拉 SetCurrent。
  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        dispatch({ type: "palette/toggle" });
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [dispatch]);

  return (
    <SidebarProvider>
      <Sidebar collapsible="icon">
        <SidebarHeader className="border-b">
          <div className="flex h-9 items-center px-2 text-sm font-semibold group-data-[collapsible=icon]:hidden">
            {t("common:appTitle")}
          </div>
          <div className="px-2 pb-2">
            <WorkspaceSwitcher />
          </div>
        </SidebarHeader>
        <SidebarContent>
          <SidebarGroup>
            <SidebarGroupContent>
              <nav aria-label={t("common:navigation")}>
                <NavList />
              </nav>
            </SidebarGroupContent>
          </SidebarGroup>
        </SidebarContent>
        <SidebarFooter>
          <Button
            variant="outline"
            size="sm"
            aria-label={t("common:paletteOpen")}
            onClick={() => dispatch({ type: "palette/toggle" })}
          >
            <Command />
            {/* 同时监听 Ctrl 与 Meta，提示也写两端，避免 Windows 上只显示 ⌘K。 */}
            <span className="group-data-[collapsible=icon]:hidden">Ctrl/⌘ K</span>
          </Button>
        </SidebarFooter>
        {/* 可访问名在生成物里硬编码成英文，只能靠 props 覆盖：直接改 ui/ 下次 shadcn 生成就没了。 */}
        <SidebarRail aria-label={t("common:toggleSidebar")} title={t("common:toggleSidebar")} />
      </Sidebar>
      <SidebarInset>
        <TitleBar />
        <div className="min-h-0 flex-1 overflow-y-auto p-4">
          <Outlet />
        </div>
        {/* Toaster 放在壳里：失败提示全走 toast，ui/sonner.tsx 需要 ThemeProvider（main.tsx 已挂）。 */}
        <Toaster position="top-center" />
        <CommandPalette />
      </SidebarInset>
    </SidebarProvider>
  );
}

// UIProvider 挂在壳里而不是 main.tsx：routes/titlebar 测试渲染的就是 AppShell，
// 页面里的 useUI（数据库详情、聊天抽屉）因此天然在 Provider 之下。
export function AppShell() {
  return (
    <UIProvider>
      <Shell />
    </UIProvider>
  );
}
