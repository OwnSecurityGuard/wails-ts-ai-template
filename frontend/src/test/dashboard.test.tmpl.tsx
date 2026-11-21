import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { Toaster } from "@/components/ui/sonner";
import { DashboardPage } from "@/features/dashboard/DashboardPage";
import { UIProvider } from "@/lib/ui-store";

const api = vi.hoisted(() => ({ getOverview: vi.fn() }));
vi.mock("@/lib/api", () => api);

beforeEach(() => {
  vi.clearAllMocks();
  api.getOverview.mockResolvedValue({
    sessions: 128,
    messages: 2456,
    itemCount: 96,
    itemValue: 18204,
    dbDir: "/data/{{.BinaryName}}",
  });
});

describe("DashboardPage", () => {
  it("四张指标卡渲染数字；数据目录带复制按钮", async () => {
    render(<><UIProvider><DashboardPage /></UIProvider><Toaster position="top-center" /></>);
    expect(await screen.findByText("128")).toBeInTheDocument();
    expect(screen.getByText("2,456")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "复制" })).toBeInTheDocument();
  });

  it("点复制：clipboard 收到目录路径并出 toast", async () => {
    const user = userEvent.setup();
    // userEvent.setup() 会往 navigator 上装自己的 clipboard stub，所以桩要在它之后装。
    const writeText = vi.fn().mockResolvedValue(undefined);
    // jsdom 30 的 clipboard 只有 getter，Object.assign 会抛 TypeError；用 defineProperty 覆盖。
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText },
      configurable: true,
      writable: true,
    });
    render(<><UIProvider><DashboardPage /></UIProvider><Toaster position="top-center" /></>);
    await screen.findByText("128");
    await user.click(screen.getByRole("button", { name: "复制" }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith("/data/{{.BinaryName}}"));
    expect(await screen.findByText("已复制数据目录")).toBeInTheDocument();
  });
});
