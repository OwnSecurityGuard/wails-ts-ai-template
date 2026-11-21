import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { ThemeProvider } from "next-themes";

// 这条用例证明四件事一次到位：React 19 能渲染、jsdom 环境起得来、
// setup.ts 的 matchMedia 桩让 next-themes 不炸、vitest 的断言可用。
// 它不测业务，Task 25 才有真正的主题用例。
describe("工具链冒烟", () => {
  it("在 jsdom 里渲染 next-themes 的 Provider 不抛异常", () => {
    render(
      <ThemeProvider attribute="class" defaultTheme="system" enableSystem>
        <p>ok</p>
      </ThemeProvider>,
    );
    expect(screen.getByText("ok")).toBeInTheDocument();
  });

  it("matchMedia 已被打桩（next-themes 依赖它）", () => {
    expect(typeof window.matchMedia).toBe("function");
    expect(window.matchMedia("(prefers-color-scheme: dark)").matches).toBe(false);
  });
});
