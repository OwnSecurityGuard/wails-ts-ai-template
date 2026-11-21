import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { UIProvider, useUI } from "@/lib/ui-store";

function Probe() {
  const { state, dispatch } = useUI();
  return (
    <div>
      <span data-testid="palette">{String(state.paletteOpen)}</span>
      <span data-testid="collapsed">{String(state.chatCollapsed)}</span>
      <span data-testid="detail">{state.dbDetailId ?? "none"}</span>
      <span data-testid="create">{state.chatCreateRequest}</span>
      <button onClick={() => dispatch({ type: "palette/toggle" })}>toggle</button>
      <button onClick={() => dispatch({ type: "chat/toggle-collapse" })}>collapse</button>
      <button onClick={() => dispatch({ type: "db/open-detail", id: 7 })}>detail</button>
      <button onClick={() => dispatch({ type: "db/close-detail" })}>close</button>
      <button onClick={() => dispatch({ type: "chat/request-create" })}>create</button>
    </div>
  );
}

describe("ui-store", () => {
  it("初始态：面板关、抽屉展开、无详情、无新建请求", () => {
    render(<UIProvider><Probe /></UIProvider>);
    expect(screen.getByTestId("palette")).toHaveTextContent("false");
    expect(screen.getByTestId("collapsed")).toHaveTextContent("false");
    expect(screen.getByTestId("detail")).toHaveTextContent("none");
    expect(screen.getByTestId("create")).toHaveTextContent("0");
  });

  it("palette/toggle 翻转开关", async () => {
    const user = userEvent.setup();
    render(<UIProvider><Probe /></UIProvider>);
    await user.click(screen.getByText("toggle"));
    expect(screen.getByTestId("palette")).toHaveTextContent("true");
    await user.click(screen.getByText("toggle"));
    expect(screen.getByTestId("palette")).toHaveTextContent("false");
  });

  it("chat/toggle-collapse 翻转折叠态", async () => {
    const user = userEvent.setup();
    render(<UIProvider><Probe /></UIProvider>);
    await user.click(screen.getByText("collapse"));
    expect(screen.getByTestId("collapsed")).toHaveTextContent("true");
  });

  it("db 详情开/关", async () => {
    const user = userEvent.setup();
    render(<UIProvider><Probe /></UIProvider>);
    await user.click(screen.getByText("detail"));
    expect(screen.getByTestId("detail")).toHaveTextContent("7");
    await user.click(screen.getByText("close"));
    expect(screen.getByTestId("detail")).toHaveTextContent("none");
  });

  it("chat/request-create 是递增计数器（同值两次也要触发消费方）", async () => {
    const user = userEvent.setup();
    render(<UIProvider><Probe /></UIProvider>);
    await user.click(screen.getByText("create"));
    await user.click(screen.getByText("create"));
    expect(screen.getByTestId("create")).toHaveTextContent("2");
  });

  it("Provider 之外调 useUI 当场抛（不留静默 undefined）", () => {
    expect(() => render(<Probe />)).toThrow("useUI must be used within UIProvider");
  });
});
