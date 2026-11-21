import "@/styles/globals.css";
import "@/i18n";

import { ThemeProvider, useTheme } from "next-themes";
import React, { useEffect } from "react";
import ReactDOM from "react-dom/client";
import { RouterProvider } from "react-router-dom";

import { ErrorBoundary } from "@/components/ErrorBoundary";
import { TooltipProvider } from "@/components/ui/tooltip";
import { UpdateGate } from "@/features/update/UpdateGate";
import { applyLanguage } from "@/i18n";
import { getLanguage, getUpdateStatus, type UpdateStatus } from "@/lib/api";
import { applyWindowTheme, scheduleWindowShow } from "@/lib/window-theme";
import { createAppRouter } from "@/routes";

// 原生窗口底色跟随实际生效主题。必须在 ThemeProvider 内才拿得到 resolvedTheme
// （"跟随系统"解析后的实际明/暗）；运行时切主题、系统主题变化都会重跑这个 effect。
// 显示窗口不放在这里：窗口何时可见不该依赖 React 挂载成功（见文件末尾）。
function WindowThemeSync() {
  const { resolvedTheme } = useTheme();
  useEffect(() => {
    if (resolvedTheme === "light" || resolvedTheme === "dark") {
      applyWindowTheme(resolvedTheme);
    }
  }, [resolvedTheme]);
  return null;
}

function mount(initialUpdateStatus: UpdateStatus | null) {
  ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
    <React.StrictMode>
      {/* ThemeProvider 必须在 RouterProvider 外面：Toaster（ui/sonner.tsx）调 useTheme()，
          它在 Provider 之外拿不到值。深浅切换的控件在 Task 25。
          storageKey="ui-theme" 是 §0.8 C 实测用例断言的键名，别改回默认的 "theme"。 */}
      <ThemeProvider attribute="class" defaultTheme="system" storageKey="ui-theme">
        {/* Fragment 是故意的：next-themes 对 children 有约束，多塞一个兄弟组件会踩到。 */}
        <>
          <WindowThemeSync />
          {/* 窗口已在模块顶层放行，渲染异常必须给出可读兜底，不能留一个空白窗口。 */}
          <ErrorBoundary>
            <TooltipProvider>
              <UpdateGate initialStatus={initialUpdateStatus}>
                <RouterProvider router={createAppRouter()} />
              </UpdateGate>
            </TooltipProvider>
          </ErrorBoundary>
        </>
      </ThemeProvider>
    </React.StrictMode>,
  );
}

// 语言以库里的设置为准（不是浏览器语言，所以没装 languagedetector）。
// 读失败也必须渲染：这里是本地 HTTP 调用，只会 resolve 或 reject，不会挂着不返回；
// reject 时 applyLanguage("") 走回落，界面用默认语言出现。
// 用 .catch 而不是 try/catch：后者要写 `let stored = ""` 再在 catch 里重赋一次，
// 那次赋值 eslint 的 no-useless-assignment 当场报红。
async function bootstrap() {
  // 语言与更新状态并行读，都是本地内存/IPC 调用；强制更新判定必须在首帧之前拿到。
  const [stored, initialUpdateStatus] = await Promise.all([
    getLanguage().catch(() => ""),
    getUpdateStatus().catch(() => null),
  ]);
  try {
    await applyLanguage(stored);
    mount(initialUpdateStatus);
  } catch (error) {
    // React 还没挂载，ErrorBoundary 接不到——直接写原生兜底，窗口已经可见。
    console.error("bootstrap failed", error);
    const root = document.getElementById("root");
    if (root) {
      root.textContent = "启动失败，请查看日志文件。";
    }
  }
}

// 放行窗口放在模块顶层而不是 React 组件里：index.html 的同步脚本已经把主题实底
// 写成 <html> 的内联样式，不依赖 CSS 是否已加载完（Vite 产物里 CSS link 甚至排在
// module script 后面）。即使 bootstrap 或 React 挂载出错，窗口也应该显示出来，
// 而不是让 Go 侧的 2s 兜底接管。
scheduleWindowShow();
void bootstrap();
