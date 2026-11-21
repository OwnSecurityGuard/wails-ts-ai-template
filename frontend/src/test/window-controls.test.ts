import { beforeEach, describe, expect, it, vi } from "vitest";

import { closeWindow, minimizeWindow, toggleMaximizeWindow } from "@/lib/window-controls";

// 只 mock runtime 的 Window：window-controls.ts 走 window-theme.ts 的 callWindowSafely，
// 这里同时验证那层守卫在非 Wails 环境不会把调用抛到页面上。
const mocks = vi.hoisted(() => ({
  minimise: vi.fn(),
  toggleMaximise: vi.fn(),
  close: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({
  Window: {
    Minimise: mocks.minimise,
    ToggleMaximise: mocks.toggleMaximise,
    Close: mocks.close,
  },
}));

describe("Frameless 窗口按钮的显式调用", () => {
  beforeEach(() => {
    mocks.minimise.mockReset();
    mocks.toggleMaximise.mockReset();
    mocks.close.mockReset();
  });

  it("最小化 / 最大化 / 关闭各调一次对应的窗口 API", () => {
    minimizeWindow();
    toggleMaximizeWindow();
    closeWindow();
    expect(mocks.minimise).toHaveBeenCalledTimes(1);
    expect(mocks.toggleMaximise).toHaveBeenCalledTimes(1);
    expect(mocks.close).toHaveBeenCalledTimes(1);
  });

  it("关闭走的是 Window.Close()（会触发完整退出链路，不是 Hide）", () => {
    closeWindow();
    expect(mocks.close).toHaveBeenCalledTimes(1);
    expect(mocks.minimise).not.toHaveBeenCalled();
  });

  it("浏览器调试环境没有原生窗口：runtime 抛错也静默", () => {
    mocks.close.mockImplementationOnce(() => {
      throw new Error("no native transport");
    });
    expect(() => closeWindow()).not.toThrow();
  });
});
