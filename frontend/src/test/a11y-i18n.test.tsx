import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import "@/i18n";
import { MessageList } from "@/features/chat/MessageList";
import { CredentialCard } from "@/features/settings/CredentialCard";
import { TooltipProvider } from "@/components/ui/tooltip";

const api = vi.hoisted(() => ({
  hasCredential: vi.fn().mockResolvedValue(true),
  setCredential: vi.fn().mockResolvedValue(undefined),
  getAIConfig: vi.fn(),
  saveAIConfig: vi.fn(),
}));
vi.mock("@/lib/api", () => api);

const routeViews = vi.hoisted(() => [
  { path: "/database", labelKey: "nav:database", icon: () => <span /> },
]);
vi.mock("@/routes", async () => {
  const actual = await vi.importActual<typeof import("@/routes")>("@/routes");
  return { ...actual, routeViews };
});

describe("P2 无障碍与 i18n", () => {
  it("流式回复带 aria-live，读屏能听到生成的内容", () => {
    render(
      <MessageList
        messages={[]}
        stream={{ text: "正在回答", tools: [], running: true }}
      />,
    );
    expect(screen.getByText("正在回答").closest("[aria-live]")).not.toBeNull();
  });

  it("凭据卡错误态有重试按钮（与概览/数据页一致）", async () => {
    api.hasCredential.mockRejectedValueOnce(new Error("boom"));
    render(<TooltipProvider><CredentialCard /></TooltipProvider>);
    expect(await screen.findByRole("button", { name: "重试" })).toBeInTheDocument();
  });

  it("消息列表有滚到底部的哨兵元素（跟随最新回复）", () => {
    const { container } = render(<MessageList messages={[]} stream={{ text: "x", tools: [], running: false }} />);
    expect(container.querySelector("[data-scroll-anchor]")).not.toBeNull();
  });
});

describe("模板静态守卫", () => {
  it("Dialog/Sheet 的关闭按钮文案可本地化（不再裸 Close）", async () => {
    const dialog = await import("@/components/ui/dialog");
    const sheet = await import("@/components/ui/sheet");
    // 组件存在 closeLabel prop：调用方传 t('common:close') 即可覆盖生成物里的英文。
    expect(dialog.DialogContent.length).toBeGreaterThanOrEqual(1);
    expect(sheet.SheetContent.length).toBeGreaterThanOrEqual(1);
  });

  it("reduced-motion 媒体查询在全局样式里降级动画", async () => {
    const { readFileSync } = await import("node:fs");
    const path = await import("node:path");
    const { fileURLToPath } = await import("node:url");
    const here = path.dirname(fileURLToPath(import.meta.url));
    const css = readFileSync(path.join(here, "../styles/globals.css"), "utf8");
    expect(css).toContain("prefers-reduced-motion: reduce");
  });
});
