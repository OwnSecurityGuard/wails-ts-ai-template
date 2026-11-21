import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { WorkspaceSwitcher } from "@/components/layout/WorkspaceSwitcher";
import { WorkspacePage } from "@/features/workspaces/WorkspacePage";
import { UIProvider } from "@/lib/ui-store";
import { Toaster } from "@/components/ui/sonner";

import "@/i18n";

const api = vi.hoisted(() => ({
  listWorkspaces: vi.fn(),
  currentWorkspace: vi.fn(),
  setCurrentWorkspace: vi.fn(),
  createWorkspace: vi.fn(),
  pickWorkspaceDirectory: vi.fn(),
  setWorkspaceDir: vi.fn(),
  deleteWorkspace: vi.fn(),
  getWorkspaceMemory: vi.fn(),
  setWorkspaceMemory: vi.fn(),
  listWorkspaceSkills: vi.fn(),
  saveWorkspaceSkill: vi.fn(),
  deleteWorkspaceSkill: vi.fn(),
  workspaceDir: vi.fn(),
}));
vi.mock("@/lib/api", () => api);

const WS1 = { id: 1, name: "Default", isCurrent: true, createdAt: "", updatedAt: "", dir: "/data/workspaces/1" };
const WS2 = { id: 2, name: "项目 A", isCurrent: false, createdAt: "", updatedAt: "", dir: "/projects/a" };
const SKILLS = [
  { id: 11, workspaceId: 1, kind: "tool", name: "query_items", description: "", content: "", enabled: true, createdAt: "", updatedAt: "" },
  { id: 12, workspaceId: 1, kind: "tool", name: "current_time", description: "", content: "", enabled: true, createdAt: "", updatedAt: "" },
];

function renderPage() {
  return render(
    <UIProvider>
      <WorkspacePage />
      <Toaster position="top-center" />
    </UIProvider>,
  );
}

function renderSwitcher() {
  return render(
    <MemoryRouter>
      <UIProvider>
        <WorkspaceSwitcher />
        <Toaster position="top-center" />
      </UIProvider>
    </MemoryRouter>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  api.listWorkspaces.mockResolvedValue([WS1, WS2]);
  api.currentWorkspace.mockResolvedValue(WS1);
  api.setCurrentWorkspace.mockResolvedValue(undefined);
  api.createWorkspace.mockResolvedValue({ id: 3, name: "项目 B", isCurrent: false, createdAt: "", updatedAt: "", dir: "/projects/b" });
  api.pickWorkspaceDirectory.mockResolvedValue("/projects/b");
  api.setWorkspaceDir.mockResolvedValue(undefined);
  api.deleteWorkspace.mockResolvedValue(undefined);
  api.getWorkspaceMemory.mockResolvedValue("记住用户偏好");
  api.setWorkspaceMemory.mockResolvedValue(undefined);
  api.listWorkspaceSkills.mockResolvedValue(SKILLS);
  api.saveWorkspaceSkill.mockImplementation(async (skill: unknown) => skill);
  api.deleteWorkspaceSkill.mockResolvedValue(undefined);
  api.workspaceDir.mockResolvedValue("/projects/a");
});

describe("工作区设置页", () => {
  it("显示当前工作区；默认工作区的改名与删除是禁用的", async () => {
    renderPage();
    await screen.findByDisplayValue("记住用户偏好");
    expect(screen.queryByText("项目 A")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "删除" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "重命名" })).toBeDisabled();
    expect(api.getWorkspaceMemory).toHaveBeenCalledWith(1);
  });

  it("白盒记忆可编辑并保存；工具开关走 saveWorkspaceSkill", async () => {
    const user = userEvent.setup();
    renderPage();
    const memory = (await screen.findByDisplayValue("记住用户偏好")) as HTMLTextAreaElement;
    await user.clear(memory);
    await user.type(memory, "改用英文");
    await user.click(screen.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(api.setWorkspaceMemory).toHaveBeenCalledWith(1, "改用英文"));

    const toggle = screen.getByRole("checkbox", { name: "query_items" });
    await user.click(toggle);
    await waitFor(() =>
      expect(api.saveWorkspaceSkill).toHaveBeenCalledWith(expect.objectContaining({ name: "query_items", enabled: false })),
    );
  });

  it("点更改目录会弹原生选择器并保存路径", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByDisplayValue("记住用户偏好");
    await user.click(screen.getByRole("button", { name: "更改目录" }));
    await waitFor(() => expect(api.pickWorkspaceDirectory).toHaveBeenCalled());
    await waitFor(() => expect(api.setWorkspaceDir).toHaveBeenCalledWith(1, "/projects/b"));
  });
});

describe("侧栏工作区入口", () => {
  it("列出工作区，点另一个会设为当前（不是开窗）", async () => {
    const user = userEvent.setup();
    renderSwitcher();
    await user.click(await screen.findByRole("button", { name: "工作区" }));
    await user.click(await screen.findByText("项目 A"));
    await waitFor(() => expect(api.setCurrentWorkspace).toHaveBeenCalledWith(2));
  });

  it("新建走名称 + 原生选目录，选中目录后可提交", async () => {
    const user = userEvent.setup();
    renderSwitcher();
    await user.click(await screen.findByRole("button", { name: "工作区" }));
    await user.click(await screen.findByText("新建工作区"));
    await user.type(await screen.findByPlaceholderText("新工作区名称"), "项目 B");
    await user.click(screen.getByRole("button", { name: "选择目录" }));
    await waitFor(() => expect(api.pickWorkspaceDirectory).toHaveBeenCalled());
    const buttons = screen.getAllByRole("button", { name: "新建工作区" });
    await user.click(buttons[buttons.length - 1]);
    await waitFor(() => expect(api.createWorkspace).toHaveBeenCalledWith("项目 B", "/projects/b"));
  });
});
