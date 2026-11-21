import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import "@/i18n";
import { ErrorBoundary } from "@/components/ErrorBoundary";

function Boom(): never {
  throw new Error("render exploded");
}

describe("ErrorBoundary", () => {
  it("子组件抛错时显示可读兜底页而不是白屏", () => {
    // React 会把子组件错误打到 console.error，测试里静音避免噪音。
    const spy = vi.spyOn(console, "error").mockImplementation(() => {});
    try {
      render(
        <ErrorBoundary>
          <Boom />
        </ErrorBoundary>,
      );
      expect(screen.getByRole("alert")).toBeInTheDocument();
    } finally {
      spy.mockRestore();
    }
  });

  it("兜底页有重试按钮，点击后重新挂载子树", async () => {
    const spy = vi.spyOn(console, "error").mockImplementation(() => {});
    const user = userEvent.setup();
    try {
      const { rerender } = render(
        <ErrorBoundary>
          <Boom />
        </ErrorBoundary>,
      );
      expect(screen.getByRole("button", { name: "重试" })).toBeInTheDocument();
      // 换成健康子树后点重试：应重新渲染出内容，不再停在兜底页。
      rerender(
        <ErrorBoundary>
          <p>恢复正常</p>
        </ErrorBoundary>,
      );
      await user.click(screen.getByRole("button", { name: "重试" }));
      expect(screen.getByText("恢复正常")).toBeInTheDocument();
    } finally {
      spy.mockRestore();
    }
  });
});
