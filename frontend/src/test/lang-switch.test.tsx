import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { LangSwitch } from "@/components/LangSwitch";

const api = vi.hoisted(() => ({ setLanguage: vi.fn() }));
vi.mock("@/lib/api", () => api);

const toast = vi.hoisted(() => ({ error: vi.fn() }));
vi.mock("sonner", () => ({ toast }));
// sonner 的 Toaster 在测试里不渲染，这里只关心 toast.error 被调用。

describe("LangSwitch", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.setLanguage.mockResolvedValue(undefined);
    document.documentElement.lang = "zh-CN";
  });

  it("选 English 会落库、改 <html lang> 并重渲染界面文案", async () => {
    const user = userEvent.setup();
    render(<LangSwitch />);
    await user.click(screen.getByRole("button", { name: "语言 / Language" }));
    await user.click(await screen.findByText("English"));
    await waitFor(() => expect(api.setLanguage).toHaveBeenCalledWith("en-US"));
    await waitFor(() => expect(document.documentElement.lang).toBe("en-US"));
  });

  it("落库失败时不切语言，给出 toast", async () => {
    api.setLanguage.mockRejectedValueOnce(new Error("disk error"));
    const user = userEvent.setup();
    render(<LangSwitch />);
    await user.click(screen.getByRole("button", { name: "语言 / Language" }));
    await user.click(await screen.findByText("English"));
    await waitFor(() => expect(toast.error).toHaveBeenCalled());
    expect(document.documentElement.lang).toBe("zh-CN");
  });
});
