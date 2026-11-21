// Frameless 之后系统标题栏没了，这三个函数是窗口按钮的唯一行为入口。
import { Window } from "@wailsio/runtime";

import { callWindowSafely } from "@/lib/window-theme";

// 按钮同时带着 --wails-non-client-region（原生非客户区标记）。两条路径互斥：
//   · 运行时开启 WebView2CompositionHosting 时，appregion.js 会上报矩形，点击被系统
//     命中测试拦成 HTMINBUTTON/HTMAXBUTTON/HTCLOSE，不进 WebView，DOM click 不触发；
//   · v3.1.0 默认关闭该开关（flags.nonClientRegionTracking = false），点击落到 DOM，
//     由这里显式调用窗口 API。
// 所以这里既是默认配置下的兜底，也不会在开启原生路径时造成重复触发。
export function minimizeWindow(): void {
  callWindowSafely(() => Window.Minimise());
}

export function toggleMaximizeWindow(): void {
  callWindowSafely(() => Window.ToggleMaximise());
}

export function closeWindow(): void {
  // Close() → Common.WindowClosing → impl.close() → WM_CLOSE → 注销最后一个窗口 →
  // PostQuitMessage(0) → app.Run() 返回 → OnShutdown 关 SQLite。进程是真的退干净。
  callWindowSafely(() => Window.Close());
}
