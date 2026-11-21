import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ThemeProvider } from "next-themes";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";

import "@/i18n";
import { CommandPalette } from "@/components/CommandPalette";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import { UIProvider, useUI } from "@/lib/ui-store";

const api = vi.hoisted(() => ({
  DEFAULT_WORKSPACE_ID: 1,
  setLanguage: vi.fn(),
  currentWorkspace: vi.fn().mockResolvedValue({ id: 1, name: "Default", isCurrent: true, createdAt: "", updatedAt: "" }),
  listWorkspaces: vi.fn().mockResolvedValue([{ id: 1, name: "Default", isCurrent: true, createdAt: "", updatedAt: "" }]),
  setCurrentWorkspace: vi.fn().mockResolvedValue(undefined),
}));
vi.mock("@/lib/api", () => api);

describe("command 生成物冒烟", () => {
  it("cmdk 在 jsdom 里渲染不炸（ResizeObserver 桩就位）", () => {
    render(
      <Command>
        <CommandInput placeholder="搜索" />
        <CommandList>
          <CommandEmpty>空</CommandEmpty>
          <CommandGroup heading="组">
            <CommandItem>条目甲</CommandItem>
          </CommandGroup>
        </CommandList>
      </Command>,
    );
    expect(screen.getByText("条目甲")).toBeInTheDocument();
    expect(screen.getByPlaceholderText("搜索")).toBeInTheDocument();
  });
});

function OpenProbe() {
  const { state, dispatch } = useUI();
  return (
    <>
      <button onClick={() => dispatch({ type: "palette/toggle" })}>open</button>
      <span data-testid="create-request">{state.chatCreateRequest}</span>
      <CommandPalette />
    </>
  );
}

function renderPalette() {
  return render(
    <ThemeProvider attribute="class" defaultTheme="light" storageKey="ui-theme">
      <MemoryRouter>
        <UIProvider>
          <OpenProbe />
        </UIProvider>
      </MemoryRouter>
    </ThemeProvider>,
  );
}

describe("CommandPalette", () => {
  it("打开后列出五个页面与三个动作；Esc 关闭", async () => {
    const user = userEvent.setup();
    renderPalette();
    await user.click(screen.getByText("open"));
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    for (const label of ["概览", "数据演示", "AI 聊天", "工作区", "设置", "新建会话", "切换主题", "切换语言"]) {
      expect(screen.getByText(label)).toBeInTheDocument();
    }
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("新建会话：递增请求计数器并关闭面板（ChatPage 消费）", async () => {
    const user = userEvent.setup();
    renderPalette();
    await user.click(screen.getByText("open"));
    await user.click(await screen.findByText("新建会话"));
    expect(screen.getByTestId("create-request")).toHaveTextContent("1");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("搜索过滤：输入'数据'只剩数据演示", async () => {
    const user = userEvent.setup();
    renderPalette();
    await user.click(screen.getByText("open"));
    const input = await screen.findByPlaceholderText("搜索命令或页面…");
    await user.type(input, "数据");
    expect(screen.getByText("数据演示")).toBeInTheDocument();
    expect(screen.queryByText("AI 聊天")).toBeNull();
  });
});
