import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { CredentialCard } from "@/features/settings/CredentialCard";
import { SettingsPage } from "@/features/settings/SettingsPage";

// mock 的是 @/lib/api 而不是 bindings/：前者是我们自己的签名，后者全是生成物（Task 24 定的接法）。
// vi.mock 的工厂会被提前求值，所以假件必须经 vi.hoisted 拿，不能在工厂里直接引用顶层 import。
const api = vi.hoisted(() => ({
  getAIConfig: vi.fn(),
  saveAIConfig: vi.fn(),
  hasCredential: vi.fn(),
  setCredential: vi.fn(),
  // 设置页挂了 UpdateCard：整模块 mock 必须把它用到的更新 API 也补齐。
  getUpdateStatus: vi.fn(),
  checkUpdate: vi.fn(),
  installUpdate: vi.fn(),
  restartForUpdate: vi.fn(),
  updateChannelEnabled: vi.fn(),
}));
vi.mock("@/lib/api", () => api);

vi.mock("@/lib/events", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/events")>();
  return { ...actual, subscribeUpdater: vi.fn(() => () => {}) };
});

const STORED = { baseUrl: "https://stored.example/v1", model: "stored-model", temperature: 0.4, contextWindow: 12, timeoutSeconds: 60 };

describe("SettingsPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.getAIConfig.mockResolvedValue(STORED);
    api.saveAIConfig.mockResolvedValue(undefined);
    api.getUpdateStatus.mockResolvedValue({
      currentVersion: "0.0.1",
      level: "offline",
      source: "disabled",
      installEnabled: false,
      readyToRestart: false,
    });
  });

  it("打开时把库里的配置读进输入框（不是 placeholder 的默认值）", async () => {
    render(<SettingsPage />);
    expect(await screen.findByDisplayValue("https://stored.example/v1")).toBeInTheDocument();
    expect(screen.getByDisplayValue("stored-model")).toBeInTheDocument();
    expect(screen.getByDisplayValue("0.4")).toBeInTheDocument();
    expect(screen.getByDisplayValue("12")).toBeInTheDocument();
    expect(api.getAIConfig).toHaveBeenCalledTimes(1);
  });

  it("温度越界：前端就挡下，不发请求", async () => {
    const user = userEvent.setup();
    render(<SettingsPage />);
    const temp = await screen.findByDisplayValue("0.4");
    await user.clear(temp);
    await user.type(temp, "3");
    await user.click(screen.getByRole("button", { name: "保存" }));
    expect(api.saveAIConfig).not.toHaveBeenCalled();
    expect(screen.getByRole("alert")).toHaveTextContent("温度要在 0 到 2 之间");
  });

  it("保存传的是数字不是字符串", async () => {
    const user = userEvent.setup();
    render(<SettingsPage />);
    const temp = await screen.findByDisplayValue("0.4");
    await user.clear(temp);
    await user.type(temp, "1.5");
    await user.click(screen.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(api.saveAIConfig).toHaveBeenCalledTimes(1));
    // input[type=number] 的 value 在 JS 里始终是字符串，这里断言的正是"页面负责转成 number"。
    expect(api.saveAIConfig.mock.calls[0][0]).toEqual({
      baseUrl: "https://stored.example/v1",
      model: "stored-model",
      temperature: 1.5,
      contextWindow: 12,
      timeoutSeconds: 60,
    });
  });

  it("后端拒绝时显示按错误码取来的文案，不是裸键", async () => {
    api.saveAIConfig.mockRejectedValueOnce(
      Object.assign(new Error("baseUrl and model are required"), {
        name: "RuntimeError",
        cause: { Code: "validation.failed", Msg: "baseUrl and model are required" },
      }),
    );
    const user = userEvent.setup();
    render(<SettingsPage />);
    await user.clear(await screen.findByDisplayValue("stored-model"));
    await user.click(screen.getByRole("button", { name: "保存" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("填写的内容不符合要求");
  });

  it("空 baseUrl 不在前端重复校验：交给后端的 validation.failed", async () => {
    // 这条锁的是"校验只做一层"：前端只管数字区间（那是 JS 的类型陷阱），
    // 非空这类业务校验留在 Go，免得两边规则各写一份迟早分叉。
    const user = userEvent.setup();
    render(<SettingsPage />);
    await user.clear(await screen.findByDisplayValue("https://stored.example/v1"));
    await user.click(screen.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(api.saveAIConfig).toHaveBeenCalledTimes(1));
  });
});

describe("CredentialCard", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.hasCredential.mockResolvedValue(false);
    api.setCredential.mockResolvedValue(undefined);
  });

  it("未配置与已配置显示不同状态，且从不回显凭据本身", async () => {
    render(<CredentialCard />);
    expect(await screen.findByText("未配置")).toBeInTheDocument();

    api.hasCredential.mockResolvedValue(true);
    render(<CredentialCard />);
    await waitFor(() => expect(screen.getAllByText("已配置").length).toBeGreaterThan(0));
    // 界面上任何输入框都不该有值：HasCredential 只回 bool，前端也就无从回显。
    // 用 document 而不是 screen：RTL 10 的 screen 上没有 querySelectorAll（实测 TypeError）。
    // querySelectorAll("input") 的返回类型由标签名推成 HTMLInputElement，不用再 cast。
    for (const input of Array.from(document.querySelectorAll("input"))) {
      expect(input.value).toBe("");
    }
  });

  it("填写后写入内存；清空后保存传空串（撤销覆盖）", async () => {
    const user = userEvent.setup();
    api.hasCredential.mockResolvedValue(true);
    const first = render(<CredentialCard />);
    const field = await screen.findByLabelText(/凭据/);
    await user.type(field, "sk-test-123");
    await user.click(screen.getByRole("button", { name: "写入内存" }));
    await waitFor(() => expect(api.setCredential).toHaveBeenCalledWith("sk-test-123"));

    // 必须先卸第一次那棵树：cleanup 只在用例之间跑，同一条用例里连着 render
    // 会把两棵真树叠在 document 上，"清空覆盖"于是命中两个按钮（实测 multiple elements）。
    first.unmount();
    vi.clearAllMocks();
    api.hasCredential.mockResolvedValue(false);
    render(<CredentialCard />);
    await user.click(await screen.findByRole("button", { name: "清空覆盖" }));
    await waitFor(() => expect(api.setCredential).toHaveBeenCalledWith(""));
  });
});
