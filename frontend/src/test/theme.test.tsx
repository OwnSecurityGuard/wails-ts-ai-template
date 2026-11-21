import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ThemeProvider } from "next-themes";
import { beforeEach, describe, expect, it } from "vitest";

import "@/i18n";
import { ThemeToggle } from "@/components/ThemeToggle";

// storageKey 与 main.tsx 用的是同一个键名（"ui-theme"，§0.8 C 实测的断言点）。
// 复位只在 beforeEach 做：如果这里也清一遍，第三条用例 setItem 进去的 "dark"
// 会在渲染前被自己抹掉，那条就成了"永远选不中深色"的假检查。
// <html> 上的 class 是全局的，上一条留下的 .dark 会让"选深色"那条变成永真断言。
function renderToggle() {
  return render(
    <ThemeProvider attribute="class" defaultTheme="system" storageKey="ui-theme">
      <ThemeToggle />
    </ThemeProvider>,
  );
}

describe("ThemeToggle", () => {
  beforeEach(() => {
    document.documentElement.classList.remove("dark", "light");
    localStorage.removeItem("ui-theme");
  });

  it("选深色：写 storageKey 并给 <html> 挂 .dark", async () => {
    const user = userEvent.setup();
    renderToggle();
    await user.click(screen.getByRole("button", { name: "主题" }));
    await user.click(await screen.findByRole("menuitemradio", { name: "深色" }));
    expect(localStorage.getItem("ui-theme")).toBe("dark");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });

  it("选跟随系统：记下选择，且不留在深色", async () => {
    const user = userEvent.setup();
    renderToggle();
    await user.click(screen.getByRole("button", { name: "主题" }));
    await user.click(await screen.findByRole("menuitemradio", { name: "跟随系统" }));
    expect(localStorage.getItem("ui-theme")).toBe("system");
    // setup.ts 的 matchMedia 桩对任何查询都回 matches:false，所以"系统"在这里解析成浅色。
    expect(document.documentElement.classList.contains("dark")).toBe(false);
  });

  it("当前主题就是 radio 的选中项（用户打开菜单能看见自己在哪）", async () => {
    const user = userEvent.setup();
    localStorage.setItem("ui-theme", "dark");
    renderToggle();
    await user.click(screen.getByRole("button", { name: "主题" }));
    const dark = await screen.findByRole("menuitemradio", { name: "深色" });
    expect(dark).toHaveAttribute("aria-checked", "true");
  });
});
