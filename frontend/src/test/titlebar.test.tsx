import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ThemeProvider } from "next-themes";
import { RouterProvider } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { TooltipProvider } from "@/components/ui/tooltip";
import { UIProvider } from "@/lib/ui-store";
import { createAppRouter } from "@/routes";

const api = vi.hoisted(() => ({
  DEFAULT_WORKSPACE_ID: 1,
  currentWorkspace: vi.fn().mockResolvedValue({ id: 1, name: "Default", isCurrent: true, createdAt: "", updatedAt: "" }),
  listWorkspaces: vi.fn().mockResolvedValue([{ id: 1, name: "Default", isCurrent: true, createdAt: "", updatedAt: "" }]),
  setCurrentWorkspace: vi.fn().mockResolvedValue(undefined),
  getLanguage: vi.fn().mockResolvedValue("zh-CN"),
  setLanguage: vi.fn(),
  getOverview: vi.fn().mockResolvedValue({ sessions: 0, messages: 0, itemCount: 0, itemValue: 0, dbDir: "" }),
  listDemo: vi.fn().mockResolvedValue({ items: [], total: 0 }),
  listSessions: vi.fn().mockResolvedValue([]),
  listMessages: vi.fn().mockResolvedValue([]),
  chatBusy: vi.fn().mockResolvedValue(false),
  getAIConfig: vi.fn().mockResolvedValue({ baseUrl: "", model: "", temperature: 0.7, contextWindow: 32 }),
  hasCredential: vi.fn().mockResolvedValue(false),
  openTraceWindow: vi.fn().mockResolvedValue(undefined),
}));
vi.mock("@/lib/api", () => api);
vi.mock("@/lib/events", () => ({ subscribeAi: vi.fn(() => () => {}) }));

// 标题栏按钮的 wiring：真正调 Window.* 的行为在 window-controls.test.ts 里测。
const controls = vi.hoisted(() => ({
  minimizeWindow: vi.fn(),
  toggleMaximizeWindow: vi.fn(),
  closeWindow: vi.fn(),
}));
vi.mock("@/lib/window-controls", () => controls);

function renderApp() {
  window.location.hash = "#/";
  return render(
    <ThemeProvider attribute="class" defaultTheme="light" storageKey="ui-theme">
      <TooltipProvider>
        <UIProvider>
          <RouterProvider router={createAppRouter()} />
        </UIProvider>
      </TooltipProvider>
    </ThemeProvider>,
  );
}

describe("TitleBar 与外壳", () => {
  beforeEach(() => {
    for (const fn of Object.values(controls)) fn.mockClear();
    api.openTraceWindow.mockClear();
  });

  it("banner 里有侧栏开关、页面 h1、三个窗口按钮（原生非客户区样式）", () => {
    renderApp();
    const banner = screen.getByRole("banner");
    expect(within(banner).getByRole("button", { name: "切换侧栏" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 1, name: "概览" })).toBeInTheDocument();
    for (const name of ["最小化", "最大化", "关闭"]) {
      const button = within(banner).getByRole("button", { name });
      expect(button.style.getPropertyValue("--wails-non-client-region")).toBeTruthy();
    }
    const dragRegion = within(banner).getByTestId("drag-region");
    expect(dragRegion.style.getPropertyValue("--wails-non-client-region")).toBe("caption");
    // 非客户区 flag 默认关闭，拖拽得靠 drag.js 这条无条件启用的路径兜底。
    expect(dragRegion.style.getPropertyValue("--wails-draggable")).toBe("drag");
  });

  it("点三个窗口按钮各触发一次显式窗口调用（非客户区 flag 默认关闭时的兜底）", async () => {
    const user = userEvent.setup();
    renderApp();
    const banner = screen.getByRole("banner");
    await user.click(within(banner).getByRole("button", { name: "最小化" }));
    await user.click(within(banner).getByRole("button", { name: "最大化" }));
    await user.click(within(banner).getByRole("button", { name: "关闭" }));
    expect(controls.minimizeWindow).toHaveBeenCalledTimes(1);
    expect(controls.toggleMaximizeWindow).toHaveBeenCalledTimes(1);
    expect(controls.closeWindow).toHaveBeenCalledTimes(1);
  });

  it("点 Trace 按钮交给 Go 打开或聚焦独立窗口", async () => {
    const user = userEvent.setup();
    renderApp();
    await user.click(within(screen.getByRole("banner")).getByRole("button", { name: "Trace 窗口" }));
    expect(api.openTraceWindow).toHaveBeenCalledTimes(1);
  });

  it("Ctrl+K 打开命令面板，再按关闭", async () => {
    const user = userEvent.setup();
    renderApp();
    await user.keyboard("{Control>}k{/Control}");
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    await user.keyboard("{Control>}k{/Control}");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("侧栏底部有命令面板入口，点击打开", async () => {
    const user = userEvent.setup();
    renderApp();
    await user.click(screen.getByRole("button", { name: "命令面板" }));
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });
});
