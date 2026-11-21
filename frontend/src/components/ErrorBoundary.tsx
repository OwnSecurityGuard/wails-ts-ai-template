import { Component, type ErrorInfo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { Button } from "@/components/ui/button";

// 窗口由 main.tsx 在模块顶层放行，所以渲染异常时用户看到的是"已显示但空白"的窗口。
// 这层兜底把异常变成可读文案 + 重试入口；模板使用者可替换 fallback 节点。
// 不用函数组件：React 的错误边界目前只支持 class 的 getDerivedStateFromError。
type Props = { children: ReactNode; fallback?: ReactNode };
type State = { failed: boolean; resetKey: number };

export class ErrorBoundary extends Component<Props, State> {
  state: State = { failed: false, resetKey: 0 };

  static getDerivedStateFromError(): Partial<State> {
    return { failed: true };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    // 保留诊断信息：raw Msg 在 UI 上只显示译文，这里是它唯一仍在开发日志里的落点。
    console.error("render error", error, info.componentStack);
  }

  private retry = () => {
    this.setState((state) => ({ failed: false, resetKey: state.resetKey + 1 }));
  };

  render() {
    if (!this.state.failed) return this.props.children;
    if (this.props.fallback) return this.props.fallback;
    return (
      <Fallback key={this.state.resetKey} onRetry={this.retry} />
    );
  }
}

function Fallback({ onRetry }: { onRetry: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-4 p-8 text-center">
      <div role="alert" className="max-w-md space-y-2">
        <h1 className="text-lg font-medium">{t("common:loadFailed")}</h1>
        <p className="text-sm text-muted-foreground">{t("common:loadFailedHint")}</p>
      </div>
      <Button size="sm" onClick={onRetry}>
        {t("common:retry")}
      </Button>
    </div>
  );
}
