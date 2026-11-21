import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { ForceUpdatePage } from "@/features/update/ForceUpdatePage";
import { UpdateCard } from "@/features/update/UpdateCard";
import { UpdateGate } from "@/features/update/UpdateGate";
import type { UpdateStatus } from "@/lib/api";
import type { UpdaterHandlers } from "@/lib/events";

const api = vi.hoisted(() => ({
  getUpdateStatus: vi.fn(),
  checkUpdate: vi.fn(),
  installUpdate: vi.fn(),
  restartForUpdate: vi.fn(),
  updateChannelEnabled: vi.fn(),
}));
vi.mock("@/lib/api", () => api);

const events = vi.hoisted(() => ({ subscribeUpdater: vi.fn() }));
vi.mock("@/lib/events", () => events);

const controls = vi.hoisted(() => ({ closeWindow: vi.fn() }));
vi.mock("@/lib/window-controls", () => controls);

const REQUIRED: UpdateStatus = {
  currentVersion: "1.2.0",
  latestVersion: "1.5.0",
  minimumSupportedVersion: "1.3.0",
  level: "required",
  message: "当前版本已停止支持",
  notes: "功能改进与问题修复",
  source: "remote",
  checkedAt: "2026-11-21T02:00:00Z",
  installEnabled: true,
  readyToRestart: false,
};

beforeEach(() => {
  vi.clearAllMocks();
  api.getUpdateStatus.mockResolvedValue(REQUIRED);
  api.checkUpdate.mockResolvedValue(REQUIRED);
  api.installUpdate.mockResolvedValue(undefined);
  api.restartForUpdate.mockResolvedValue(undefined);
  events.subscribeUpdater.mockImplementation((_handlers: UpdaterHandlers) => () => {});
});

describe("强制更新页", () => {
  it("显示版本对比，且没有跳过/稍后/进入主程序的入口", async () => {
    render(<ForceUpdatePage status={REQUIRED} />);
    expect(screen.getByText("必须更新")).toBeTruthy();
    expect(screen.getByText("v1.2.0")).toBeTruthy();
    expect(screen.getByText("v1.5.0")).toBeTruthy();
    expect(screen.getByText("当前版本已停止支持")).toBeTruthy();
    expect(screen.queryByText(/跳过/)).toBeNull();
    expect(screen.queryByText(/稍后/)).toBeNull();

    await userEvent.click(screen.getByRole("button", { name: "下载并安装更新" }));
    expect(api.installUpdate).toHaveBeenCalledOnce();
  });

  it("暂存完成后只提供重启入口", () => {
    render(<ForceUpdatePage status={{ ...REQUIRED, readyToRestart: true }} />);
    expect(screen.getByRole("button", { name: "重启并完成更新" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "下载并安装更新" })).toBeNull();
  });

  it("没有下载渠道时不显示可点的安装按钮", () => {
    render(<ForceUpdatePage status={{ ...REQUIRED, installEnabled: false }} />);
    expect(screen.getByText(/未配置更新渠道/)).toBeTruthy();
    expect((screen.getByRole("button", { name: "下载并安装更新" }) as HTMLButtonElement).disabled).toBe(true);
  });
});

describe("启动更新门禁", () => {
  it("required 时主界面根本不挂载", () => {
    render(<UpdateGate initialStatus={REQUIRED}><div>主界面内容</div></UpdateGate>);
    expect(screen.queryByText("主界面内容")).toBeNull();
    expect(screen.getByText("必须更新")).toBeTruthy();
    expect(api.checkUpdate).toHaveBeenCalledOnce();
  });

  it("optional 时放行主界面，同时后台复查策略", () => {
    const optional = { ...REQUIRED, level: "optional" };
    api.checkUpdate.mockResolvedValue(optional);
    render(<UpdateGate initialStatus={optional}><div>主界面内容</div></UpdateGate>);
    expect(screen.getByText("主界面内容")).toBeTruthy();
    expect(screen.queryByText("必须更新")).toBeNull();
  });

  it("复查失败但缓存已确认 required 时继续受限", () => {
    api.checkUpdate.mockRejectedValue(new Error("offline"));
    render(<UpdateGate initialStatus={{ ...REQUIRED, source: "cache" }}><div>主界面内容</div></UpdateGate>);
    expect(screen.queryByText("主界面内容")).toBeNull();
  });
});

describe("设置页更新卡片", () => {
  it("离线时给出提示与重试入口", async () => {
    api.getUpdateStatus.mockResolvedValue({
      ...REQUIRED,
      level: "offline",
      source: "offline",
      lastError: "HTTP 500",
    });
    render(<UpdateCard />);
    expect(await screen.findByText(/暂时无法连接更新服务器/)).toBeTruthy();
    await userEvent.click(screen.getByRole("button", { name: "检查更新" }));
    expect(api.checkUpdate).toHaveBeenCalledOnce();
  });
});
