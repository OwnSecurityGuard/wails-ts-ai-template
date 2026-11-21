import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import "@/i18n";
import { Toaster } from "@/components/ui/sonner";
import { DatabasePage } from "@/features/database/DatabasePage";
import { UIProvider } from "@/lib/ui-store";

// 一律 mock 我们自己的 @/lib/api，不 mock bindings/（Task 24 定的接法：生成物的形状由类型和
// Go 侧测试负责，页面测试只关心"页面拿这些数据做了什么"）。
const api = vi.hoisted(() => ({
  listDemo: vi.fn(),
  getDemo: vi.fn(),
  createDemo: vi.fn(),
  updateDemo: vi.fn(),
  batchDeleteDemo: vi.fn(),
}));
vi.mock("@/lib/api", () => api);

const ROW = {
  id: 7,
  name: "item-07",
  price: 9.5,
  quantity: 3,
  createdAt: "2026-11-05T02:08:39+08:00",
  updatedAt: "2026-11-05T02:08:39+08:00",
};
const ROW2 = { ...ROW, id: 8, name: "item-08" };

function rowsReady() {
  return screen.findByText("item-07");
}

// Toaster 挂的是线上那棵树的一部分（AppShell 里有它），测试只渲染页面本体的话，
// toast 的文案永远进不了 DOM：不是断言写错，是渲染缺一块（实测 findByText 超时）。
function renderPage() {
  return render(
    <UIProvider>
      <DatabasePage />
      <Toaster position="top-center" />
    </UIProvider>,
  );
}

// 取最后一次 listDemo 的入参。本该写成 mock.calls.at(-1)?.[0]，但 tsconfig 的 lib 是 ES2020，
// Array.prototype.at 不在里面（实测 typecheck 报 TS2550）——为了测试去放宽 lib 不值当，手写。
function lastListQuery() {
  const calls = api.listDemo.mock.calls;
  return calls[calls.length - 1]?.[0];
}

beforeEach(() => {
  vi.clearAllMocks();
  api.listDemo.mockResolvedValue({ items: [ROW, ROW2], total: 2 });
  api.getDemo.mockResolvedValue(ROW);
  api.createDemo.mockResolvedValue(undefined);
  api.updateDemo.mockResolvedValue(undefined);
  api.batchDeleteDemo.mockResolvedValue(2);
});

describe("DatabasePage", () => {
  it("渲染行，并忽略 items 里的 null 元素（bindgen 的 (T|null)[]，§0.3）", async () => {
    api.listDemo.mockResolvedValueOnce({ items: [ROW, null, ROW2], total: 3 });
    renderPage();
    await rowsReady();
    expect(screen.getByText("item-08")).toBeInTheDocument();
    // 那一行 null 没被渲染成"空白行"：整张表只有 2 条数据行 + 1 条表头。
    expect(screen.getAllByRole("row")).toHaveLength(3);
  });

  it("点列头两次：先升序再降序，传的是库列名", async () => {
    const user = userEvent.setup();
    renderPage();
    await rowsReady();
    api.listDemo.mockClear();

    await user.click(screen.getByRole("button", { name: "名称" }));
    await waitFor(() => expect(api.listDemo).toHaveBeenCalled());
    expect(api.listDemo.mock.calls[0][0]).toMatchObject({ sort: "name", desc: false });

    await user.click(screen.getByRole("button", { name: "名称" }));
    await waitFor(() => expect(api.listDemo).toHaveBeenCalledTimes(2));
    expect(api.listDemo.mock.calls[1][0]).toMatchObject({ sort: "name", desc: true });
  });

  it("创建时间列传 created_at（映射表真的在用，不是把属性名原样发出去）", async () => {
    const user = userEvent.setup();
    renderPage();
    await rowsReady();
    api.listDemo.mockClear();
    await user.click(screen.getByRole("button", { name: "创建时间" }));
    await waitFor(() => expect(api.listDemo).toHaveBeenCalled());
    expect(api.listDemo.mock.calls[0][0]).toMatchObject({ sort: "created_at" });
  });

  it("搜索只在提交时发请求，并回到第 1 页", async () => {
    const user = userEvent.setup();
    // 60 条的总数必须在首次渲染之前设好："下一页"的 disabled 条件是 page >= pages，
    // 而 pages 是从已加载的 rows.total 算的。先渲染再改 mock 的话，首屏仍是 1 页 → 按钮是死的，
    // 点了不发请求（实测：断言拿到的是 page: 1）。
    api.listDemo.mockResolvedValue({ items: [ROW], total: 60 });
    renderPage();
    await rowsReady();
    await user.click(screen.getByRole("button", { name: "下一页" }));
    await waitFor(() => expect(lastListQuery()).toMatchObject({ page: 2 }));
    api.listDemo.mockClear();

    await user.type(screen.getByLabelText("搜索"), "abc");
    // 打字不发请求：没有 debounce、也没有每键一次的请求。
    expect(api.listDemo).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "搜索" }));
    await waitFor(() => expect(api.listDemo).toHaveBeenCalledTimes(1));
    expect(api.listDemo.mock.calls[0][0]).toMatchObject({ page: 1, search: "abc" });
  });

  it("新建：Create 不回传 id，所以成功后回第 1 页重新读（§0.3）", async () => {
    const user = userEvent.setup();
    api.listDemo.mockResolvedValue({ items: [ROW], total: 60 }); // 同上一条：总数要在首屏前就位
    renderPage();
    await rowsReady();
    await user.click(screen.getByRole("button", { name: "下一页" }));
    await waitFor(() => expect(lastListQuery()).toMatchObject({ page: 2 }));

    await user.click(screen.getByRole("button", { name: "新建" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("名称"), "新条目");
    await user.type(within(dialog).getByLabelText("价格"), "12.5");
    await user.type(within(dialog).getByLabelText("数量"), "4");
    await user.click(within(dialog).getByRole("button", { name: "保存" }));

    await waitFor(() => expect(api.createDemo).toHaveBeenCalledTimes(1));
    expect(api.createDemo.mock.calls[0][0]).toMatchObject({
      id: 0,
      name: "新条目",
      price: 12.5,
      quantity: 4,
    });
    await waitFor(() => expect(lastListQuery()).toMatchObject({ page: 1 }));
  });

  it("编辑：先 Get 整行再开弹窗，提交把 createdAt 原样带回", async () => {
    const user = userEvent.setup();
    renderPage();
    await rowsReady();

    // 行内编辑按钮已移进详情抽屉：先点行开抽屉，再点抽屉里的编辑。
    await user.click(screen.getByRole("row", { name: "item-07" }));
    const sheet = await screen.findByRole("dialog");
    await user.click(within(sheet).getByRole("button", { name: "编辑" }));
    await waitFor(() => expect(api.getDemo).toHaveBeenCalledWith(7, 1));

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByLabelText("名称")).toHaveValue("item-07");
    await user.click(within(dialog).getByRole("button", { name: "保存" }));

    await waitFor(() => expect(api.updateDemo).toHaveBeenCalledTimes(1));
    // createdAt 必须在提交对象里且等于库里那个：Update 是 AllCols 全行覆盖，
    // xorm 只在列不在 ColumnMap 时才跳过 created（session_update.go:275），AllCols 让它不跳。
    expect(api.updateDemo.mock.calls[0][0]).toMatchObject({
      id: 7,
      name: "item-07",
      price: 9.5,
      quantity: 3,
      createdAt: "2026-11-05T02:08:39+08:00",
    });
  });

  it("勾选两条 → 确认对话框 → 删除；返回行数少于勾选数时说清楚", async () => {
    api.batchDeleteDemo.mockResolvedValueOnce(1);
    const user = userEvent.setup();
    renderPage();
    await rowsReady();

    await user.click(screen.getByRole("checkbox", { name: "选择 item-07" }));
    await user.click(screen.getByRole("checkbox", { name: "选择 item-08" }));
    await user.click(screen.getByRole("button", { name: "删除所选" }));

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/2/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "删除" }));
    await waitFor(() => expect(api.batchDeleteDemo).toHaveBeenCalledWith([7, 8], 1));
    expect(await screen.findByText("已删除 1 条，另有 1 条已不存在")).toBeInTheDocument();
  });

  it("价格留空：前端挡下，不发写请求（Number('') === 0 那个陷阱）", async () => {
    const user = userEvent.setup();
    renderPage();
    await rowsReady();

    await user.click(screen.getByRole("button", { name: "新建" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("名称"), "无价条目");
    await user.click(within(dialog).getByRole("button", { name: "保存" }));
    expect(within(dialog).getByRole("alert")).toHaveTextContent("价格要是一个数字");
    expect(api.createDemo).not.toHaveBeenCalled();
  });

  it("翻页清空勾选：一次最多勾 20 条，所以 SQLite 的 32766 绑定参数上限结构性够不着", async () => {
    const user = userEvent.setup();
    api.listDemo.mockResolvedValue({ items: [ROW, ROW2], total: 60 }); // 同上：总数要在首屏前就位
    renderPage();
    await rowsReady();
    await user.click(screen.getByRole("checkbox", { name: "选择 item-07" }));
    expect(screen.getByRole("checkbox", { name: "选择 item-07" })).toBeChecked();

    await user.click(screen.getByRole("button", { name: "下一页" }));
    await waitFor(() => expect(lastListQuery()).toMatchObject({ page: 2 }));
    expect(screen.getByRole("checkbox", { name: "选择 item-07" })).not.toBeChecked();
    expect(screen.getByRole("button", { name: "删除所选" })).toBeDisabled();
  });

  it("点行开详情抽屉：展示全部字段；勾选框不触发抽屉", async () => {
    const user = userEvent.setup();
    renderPage();
    await rowsReady();

    // 勾选框点击 stopPropagation：勾上了但抽屉不开。
    await user.click(screen.getByRole("checkbox", { name: "选择 item-07" }));
    expect(screen.queryByRole("dialog")).toBeNull();

    await user.click(screen.getByText("item-07"));
    const sheet = await screen.findByRole("dialog");
    expect(within(sheet).getByText("条目详情")).toBeInTheDocument();
    // 名称在 SheetDescription 和 dl 里各出现一次，用 getAllByText 避免歧义。
    expect(within(sheet).getAllByText("item-07").length).toBeGreaterThan(0);
    expect(within(sheet).getByRole("button", { name: "删除" })).toBeInTheDocument();
  });
});
