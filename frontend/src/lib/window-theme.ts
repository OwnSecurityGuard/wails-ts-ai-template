// 原生窗口调用的唯一出口（底色 / 显示时机 / 安全包装）。feature 代码不直连
// @wailsio/runtime 的 Window（与 api.ts / events.ts 的分层理由一致：runtime 是外部
// 生成契约，这里留一层自己的签名），window-controls.ts 也复用这里的守卫。
import { Window } from "@wailsio/runtime";

// sRGB 值来自 globals.css 的 --background：
//   浅色 oklch(0.977 0.008 85) ≈ #faf7f1，深色 oklch(0.16 0.015 260) ≈ #0a0d14。
// Wails 的 SetBackgroundColour 只收 0-255 的 RGBA，收不了 oklch，所以这里是换算后的定值。
// 同一组色值还写在 index.html 的同步启动脚本里（那里不能 import ES module），
// startup-theme.test.tsx 会比对两处，改色别只改一头。
export const WINDOW_BACKGROUND = {
  light: { css: "#faf7f1", r: 250, g: 247, b: 241, a: 255 },
  dark: { css: "#0a0d14", r: 10, g: 13, b: 20, a: 255 },
} as const;

export type ResolvedTheme = keyof typeof WINDOW_BACKGROUND;

// 浏览器预览（vite dev 直接开网页）与 vitest 里没有原生窗口：调用会同步抛错或返回
// rejected promise。这条链路绝不能因为"没有窗口"把页面渲染拖挂，所以两种失败都吞掉。
export function callWindowSafely(call: () => Promise<void> | void): void {
  try {
    void Promise.resolve(call()).catch(() => {});
  } catch {
    // 无原生 transport，静默降级。
  }
}

// 把 <html> 的兜底底色与 WebView 背后的原生窗口底色一起对齐到实际生效主题。
// 后者决定 overscroll / resize 期间露出来的那一层，也是启动时闪色的元凶。
export function applyWindowTheme(theme: ResolvedTheme): void {
  const bg = WINDOW_BACKGROUND[theme];
  document.documentElement.style.backgroundColor = bg.css;
  callWindowSafely(() => Window.SetBackgroundColour(bg.r, bg.g, bg.b, bg.a));
}

// main.go 用 Hidden: true 建窗，这里才是"允许显示"的唯一开关。
export function showWindow(): void {
  callWindowSafely(() => Window.Show());
}

// 等两次 rAF 是为了让首帧画完再显示；但隐藏窗口下 WebView2 会把页面当后台，
// rAF 可能被节流甚至完全不触发（真机上表现为窗口迟迟不出现，只能等 Go 侧兜底）。
// 所以 rAF 只是"尽快显示"的优化，必须再挂一条不依赖渲染帧的超时放行。
// 首帧颜色由 index.html 的同步脚本写在 <html> 内联样式上（不依赖 CSS 加载顺序，
// Vite 产物里 CSS link 排在 module script 之后），超时路径也不会露出错色。
export function scheduleWindowShow(): void {
  let shown = false;
  const showOnce = () => {
    if (shown) return;
    shown = true;
    showWindow();
  };
  if (typeof requestAnimationFrame === "function") {
    requestAnimationFrame(() => requestAnimationFrame(showOnce));
  }
  setTimeout(showOnce, 50);
}
