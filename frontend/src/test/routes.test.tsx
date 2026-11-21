import { ThemeProvider } from "next-themes";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { RouterProvider } from "react-router-dom";

import "@/i18n";
import { TooltipProvider } from "@/components/ui/tooltip";
import { createAppRouter, routeViews } from "@/routes";
import zhCommon from "@/i18n/locales/zh-CN/common.json";
import enCommon from "@/i18n/locales/en-US/common.json";
import zhNav from "@/i18n/locales/zh-CN/nav.json";
import enNav from "@/i18n/locales/en-US/nav.json";

// 每次调用新建一个 router：RouterProvider 内部持有路由状态，
// 复用同一个实例会让第二条用例读到上一条的 location。
function renderApp(hash: string) {
  window.location.hash = hash;
  // Provider 层级抄 main.tsx：外壳里的 Toaster 调 useTheme()，没有 ThemeProvider 就是一棵线上不存在的树。
  return render(
    <ThemeProvider attribute="class" defaultTheme="system" storageKey="ui-theme">
      <TooltipProvider>
        <RouterProvider router={createAppRouter()} />
      </TooltipProvider>
    </ThemeProvider>,
  );
}

describe("路由表与导航", () => {
  it("根路由渲染外壳：五个导航项 + 头部标题", () => {
    renderApp("#/");
    expect(screen.getByRole("heading", { level: 1, name: "概览" })).toBeInTheDocument();
    for (const label of ["概览", "数据演示", "AI 聊天", "工作区", "设置"]) {
      expect(screen.getByRole("link", { name: label })).toBeInTheDocument();
    }
    // rail 和 trigger 在 jsdom 里同名（CSS 不生效，hidden/sm:flex 都拦不住），限定到 banner 才测得到头部那个 aria-label。
    expect(within(screen.getByRole("banner")).getByRole("button", { name: "切换侧栏" })).toBeInTheDocument();
  });

  it("深层路由直接可渲染（模板选 HashRouter 的理由）", () => {
    renderApp("#/database");
    expect(screen.getByRole("heading", { level: 1, name: "数据演示" })).toBeInTheDocument();
  });

  it("点导航项会换路由：标题跟着走", async () => {
    const user = userEvent.setup();
    renderApp("#/");
    await user.click(screen.getByRole("link", { name: "AI 聊天" }));
    expect(window.location.hash).toBe("#/chat");
    expect(screen.getByRole("heading", { level: 1, name: "AI 聊天" })).toBeInTheDocument();
  });

  // 路由表是导航文案的唯一来源：labelKey 写错一个字符，
  // i18next 会静默回显 key 本身（t() 找不到键不抛异常），这条用例就是来抓它的。
  // 空字符串同样能通过"键存在"，所以连值一起断言；外壳自己用的三个 common key 也在这张表里。
  it("导航与外壳用到的每个 key 在两份资源树里都有非空文案", () => {
    const locales: { nav: Record<string, string>; common: Record<string, string> }[] = [
      { nav: zhNav, common: zhCommon },
      { nav: enNav, common: enCommon },
    ];
    const navKeys = routeViews.map((view) => {
      const [ns, key] = view.labelKey.split(":");
      expect(ns).toBe("nav");
      return key;
    });

    for (const locale of locales) {
      for (const key of navKeys) {
        expect(Object.keys(locale.nav)).toContain(key);
        expect(locale.nav[key]).not.toBe("");
      }
      for (const key of ["appTitle", "navigation", "toggleSidebar"]) {
        expect(Object.keys(locale.common)).toContain(key);
        expect(locale.common[key]).not.toBe("");
      }
    }
  });
});
