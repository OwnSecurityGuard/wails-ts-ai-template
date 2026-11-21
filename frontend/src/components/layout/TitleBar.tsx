import { ListTree, Minus, Square, X } from "lucide-react";
import type { CSSProperties } from "react";
import { useTranslation } from "react-i18next";
import { useLocation } from "react-router-dom";
import { toast } from "sonner";

import { LangSwitch } from "@/components/LangSwitch";
import { ThemeToggle } from "@/components/ThemeToggle";
import { Separator } from "@/components/ui/separator";
import { SidebarTrigger } from "@/components/ui/sidebar";
import { openTraceWindow } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { closeWindow, minimizeWindow, toggleMaximizeWindow } from "@/lib/window-controls";
import { activeView } from "@/routes";

// 非客户区标记（计划三 §0.1 E1/E2）：runtime appregion.js 扫描这些内联样式并向 Go 报告，
// Windows 翻成 HTCAPTION/HTMINBUTTON/HTMAXBUTTON/HTCLOSE 原生命中——拖拽、双击最大化、
// Win11 Snap Layouts 走这条。但 v3.1.0 只在 Windows.WebView2CompositionHosting 开启时
// 才注入 nonClientRegionTracking flag（默认 false），默认配置下上报不启动：
// 三个按钮的点击会落到 DOM，由 lib/window-controls.ts 的显式调用兜底（2026-11-17 实测）。
// 内联而不是 CSS 类：jsdom 算不了样式表里的自定义属性，测试要读 style.getPropertyValue。
const region = (kind: "caption" | "minimize" | "maximize" | "close"): CSSProperties =>
  ({ "--wails-non-client-region": kind }) as CSSProperties;

// caption 区域额外挂 --wails-draggable：drag.js 认的是这个属性，且无条件启用
// （mousedown → wails:drag → Go startDrag），不依赖上面的 nonClientRegionTracking flag。
// 默认配置下它接管拖拽；开启 composition hosting 后原生命中测试会先拦下鼠标，不冲突。
const dragRegion = {
  "--wails-non-client-region": "caption",
  "--wails-draggable": "drag",
} as CSSProperties;

export function TitleBar() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const view = activeView(pathname);

  return (
    <header
      data-slot="titlebar"
      className="flex h-9 shrink-0 items-center gap-2 border-b bg-sidebar pl-2 text-sm"
    >
      {/* 生成物里那句 sr-only 是英文硬编码，用 aria-label 覆盖可访问名（不改 ui/）。 */}
      <SidebarTrigger aria-label={t("common:toggleSidebar")} />
      <Separator className="mr-1 h-4" orientation="vertical" />
      <span className="font-semibold">{t("common:appTitle")}</span>
      <span className="text-muted-foreground">/</span>
      <h1 className="truncate text-sm font-medium">{view ? t(view.labelKey) : t("common:appTitle")}</h1>
      <div data-testid="drag-region" className="h-full min-w-8 flex-1" style={dragRegion} />
      <div className="flex items-center gap-1 pr-1">
        <button
          type="button"
          aria-label={t("common:openTraceWindow")}
          title={t("common:openTraceWindow")}
          className="flex h-7 items-center gap-1 rounded-md px-2 text-xs hover:bg-accent"
          onClick={() => {
            void openTraceWindow().catch((err: unknown) => toast.error(errorMessage(err)));
          }}
        >
          <ListTree className="size-4" />
          <span className="hidden lg:inline">{t("common:openTraceWindow")}</span>
        </button>
        <LangSwitch />
        <ThemeToggle />
      </div>
      <div className="flex h-full">
        <button
          type="button"
          aria-label={t("common:windowMinimize")}
          className="flex w-11 items-center justify-center hover:bg-accent"
          style={region("minimize")}
          onClick={() => minimizeWindow()}
        >
          <Minus className="size-4" />
        </button>
        <button
          type="button"
          aria-label={t("common:windowMaximize")}
          className="flex w-11 items-center justify-center hover:bg-accent"
          style={region("maximize")}
          onClick={() => toggleMaximizeWindow()}
        >
          <Square className="size-3.5" />
        </button>
        <button
          type="button"
          aria-label={t("common:windowClose")}
          className="flex w-11 items-center justify-center hover:bg-destructive hover:text-primary-foreground"
          style={region("close")}
          onClick={() => closeWindow()}
        >
          <X className="size-4" />
        </button>
      </div>
    </header>
  );
}
