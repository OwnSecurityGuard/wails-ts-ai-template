import indexHtml from "../../index.html?raw";
import mainTsx from "../main.tsx?raw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  WINDOW_BACKGROUND,
  applyWindowTheme,
  scheduleWindowShow,
  showWindow,
} from "@/lib/window-theme";

// window-theme.ts 是唯一允许直连 runtime 窗口 API 的地方。这里把两个方法换成 spy，
// 顺便让 jsdom 不加载真实的 appregion/drag 副作用。
const mocks = vi.hoisted(() => ({
  setBackgroundColour: vi.fn(),
  show: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({
  Window: {
    SetBackgroundColour: mocks.setBackgroundColour,
    Show: mocks.show,
  },
}));

// ?raw 读源码而不是复制脚本：内联脚本与 ThemeProvider 的 storageKey、与 TS 常量的色值
// 都是两份事实源，靠这里的 parity 断言钉住（同 locales_parity_test.go 的做法）。

function startupScript(): string {
  const match = /<script id="startup-theme">([\s\S]*?)<\/script>/.exec(indexHtml);
  if (!match) throw new Error("index.html 缺 id=startup-theme 的同步启动脚本");
  return match[1];
}

function setSystemDark(dark: boolean) {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: dark && query.includes("prefers-color-scheme: dark"),
    media: query,
    onchange: null,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: vi.fn(),
  }));
}

function runStartup() {
  window.eval(startupScript());
}

function resetDocument() {
  localStorage.clear();
  document.documentElement.className = "";
  document.documentElement.removeAttribute("data-ui-theme");
  document.documentElement.style.backgroundColor = "";
  setSystemDark(false);
  mocks.setBackgroundColour.mockReset();
  mocks.show.mockReset();
}

describe("启动首帧主题（index.html 内联脚本）", () => {
  beforeEach(resetDocument);

  it("用户选浅色：即使系统是深色，首帧也不能挂 .dark", () => {
    localStorage.setItem("ui-theme", "light");
    setSystemDark(true);
    runStartup();
    expect(document.documentElement.classList.contains("dark")).toBe(false);
    expect(document.documentElement.dataset.uiTheme).toBe("light");
  });

  it("用户选深色：首帧挂 .dark 并给 canvas 深色实底", () => {
    localStorage.setItem("ui-theme", "dark");
    runStartup();
    expect(document.documentElement.classList.contains("dark")).toBe(true);
    expect(document.documentElement.dataset.uiTheme).toBe("dark");
    expect(document.documentElement.style.backgroundColor).toMatch(/rgb\(10, 13, 20\)|#0a0d14/);
  });

  it("跟随系统：系统深色时是深色，系统浅色时是浅色", () => {
    localStorage.setItem("ui-theme", "system");
    setSystemDark(true);
    runStartup();
    expect(document.documentElement.dataset.uiTheme).toBe("dark");

    resetDocument();
    localStorage.setItem("ui-theme", "system");
    runStartup();
    expect(document.documentElement.dataset.uiTheme).toBe("light");
  });

  it("没存过偏好（默认 system）也按系统解析", () => {
    setSystemDark(true);
    runStartup();
    expect(document.documentElement.dataset.uiTheme).toBe("dark");
  });

  it("localStorage 抛错时仍然渲染出浅色，不让整个页面挂掉", () => {
    const original = Storage.prototype.getItem;
    Storage.prototype.getItem = () => {
      throw new Error("SecurityError");
    };
    try {
      expect(() => runStartup()).not.toThrow();
      expect(document.documentElement.dataset.uiTheme).toBe("light");
    } finally {
      Storage.prototype.getItem = original;
    }
  });

  it("脚本必须是同步的、且排在样式表与 module script 之前", () => {
    const tag = /<script id="startup-theme"[^>]*>/.exec(indexHtml);
    expect(tag).not.toBeNull();
    expect(tag![0]).not.toMatch(/async|defer|src=|type="module"/);
    expect(indexHtml.indexOf(tag![0])).toBeLessThan(indexHtml.indexOf('<script type="module"'));
    // Vite 构建时把 CSS <link> 注入 </head> 前，所以源码里脚本只要在 head 内靠前就先于样式表生效。
    expect(indexHtml.indexOf(tag![0])).toBeLessThan(indexHtml.indexOf("</head>"));
  });

  it("storageKey 与 main.tsx 的 ThemeProvider 是同一个键", () => {
    expect(startupScript()).toContain('"ui-theme"');
    expect(mainTsx).toContain('storageKey="ui-theme"');
  });

  it("内联色值与 TS 常量一致（两处必须同步改）", () => {
    expect(startupScript()).toContain(WINDOW_BACKGROUND.light.css);
    expect(startupScript()).toContain(WINDOW_BACKGROUND.dark.css);
  });
});

describe("原生窗口底色与显示", () => {
  beforeEach(resetDocument);

  it("applyWindowTheme 把原生底色同步成实际主题（浅/深两套 RGBA）", () => {
    applyWindowTheme("light");
    expect(mocks.setBackgroundColour).toHaveBeenCalledWith(250, 247, 241, 255);
    expect(document.documentElement.style.backgroundColor).toMatch(/rgb\(250, 247, 241\)|#faf7f1/);

    applyWindowTheme("dark");
    expect(mocks.setBackgroundColour).toHaveBeenLastCalledWith(10, 13, 20, 255);
    expect(document.documentElement.style.backgroundColor).toMatch(/rgb\(10, 13, 20\)|#0a0d14/);
  });

  it("非 Wails 环境（浏览器预览 / jsdom）：调用抛错也静默，不影响页面", () => {
    mocks.setBackgroundColour.mockImplementationOnce(() => {
      throw new Error("no native transport");
    });
    expect(() => applyWindowTheme("dark")).not.toThrow();
    expect(document.documentElement.style.backgroundColor).toMatch(/rgb\(10, 13, 20\)|#0a0d14/);
  });

  it("showWindow 调 Window.Show()", () => {
    showWindow();
    expect(mocks.show).toHaveBeenCalledTimes(1);
  });

  it("scheduleWindowShow 等两次 rAF 才显示；之后的超时路径不重复 Show", () => {
    vi.useFakeTimers();
    const frames: FrameRequestCallback[] = [];
    const raf = vi
      .spyOn(window, "requestAnimationFrame")
      .mockImplementation((callback) => frames.push(callback));
    try {
      scheduleWindowShow();
      expect(mocks.show).not.toHaveBeenCalled();
      frames.shift()?.(0);
      expect(mocks.show).not.toHaveBeenCalled();
      frames.shift()?.(0);
      expect(mocks.show).toHaveBeenCalledTimes(1);
      vi.advanceTimersByTime(50);
      expect(mocks.show).toHaveBeenCalledTimes(1);
    } finally {
      raf.mockRestore();
      vi.useRealTimers();
    }
  });

  it("rAF 被隐藏窗口节流时，50ms 超时仍然放行窗口", () => {
    vi.useFakeTimers();
    const raf = vi.spyOn(window, "requestAnimationFrame").mockImplementation(() => 0);
    try {
      scheduleWindowShow();
      expect(mocks.show).not.toHaveBeenCalled();
      vi.advanceTimersByTime(50);
      expect(mocks.show).toHaveBeenCalledTimes(1);
    } finally {
      raf.mockRestore();
      vi.useRealTimers();
    }
  });
});
