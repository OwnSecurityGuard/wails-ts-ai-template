import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { SORT_KEYS, dataColumns, nextSort, type ColumnId } from "@/features/database/columns";
import { ItemDetailSheet } from "@/features/database/ItemDetailSheet";
import { ItemDialog, type ItemValues } from "@/features/database/ItemDialog";
import {
  batchDeleteDemo,
  createDemo,
  getDemo,
  listDemo,
  updateDemo,
  type DemoItem,
} from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { formatCount, formatDateTime, formatMoney } from "@/lib/format";
import { useUI } from "@/lib/ui-store";

// 每页 20：与 repo_demo.go 的默认 size 相同（Size<=0 或 >200 都被它改成 20）。
const PAGE_SIZE = 20;

// bindgen 给 DemoItem 的 createdAt/updatedAt 就是这个串（models.ts 里构造函数写的默认值），
// Go 侧解成 time.Time 零值；新建时它随后被 xorm 的 created/updated 标签覆盖（session_insert.go:157）。
const ZERO_TIME = "0001-01-01T00:00:00.000Z";

type Query = { page: number; sort: ColumnId; desc: boolean; search: string };

export function DatabasePage() {
  const { t } = useTranslation();
  const { state, dispatch } = useUI();
  const [query, setQuery] = useState<Query>({ page: 1, sort: "id", desc: false, search: "" });
  const [searchDraft, setSearchDraft] = useState("");
  const [rows, setRows] = useState<{ items: DemoItem[]; total: number } | null>(null);
  const detailItem = rows?.items.find((item) => item.id === state.dbDetailId) ?? null;
  const [failed, setFailed] = useState(false);
  const [selected, setSelected] = useState<number[]>([]);
  const [editing, setEditing] = useState<{ open: boolean; item: DemoItem | null }>({
    open: false,
    item: null,
  });
  const [confirmIds, setConfirmIds] = useState<number[] | null>(null);
  const [pending, setPending] = useState(false);
  const [dialogError, setDialogError] = useState<string | null>(null);

  const load = useCallback(async (q: Query) => {
    if (state.workspaceId === null) return;
    try {
      const result = await listDemo({
        page: q.page,
        size: PAGE_SIZE,
        // 这一行就是这张表存在的理由：发出去的是库列名，不是属性名。
        sort: SORT_KEYS[q.sort],
        desc: q.desc,
        search: q.search,
      }, state.workspaceId);
      // 进表格前把 null 挡掉：api.ts 的 onlyItems 在真实路径上已经收窄过类型，但页面测试 mock 的是
      // @/lib/api 这一层（Task 24 定的接法），绕得过那一层；而一条 null 漏进 map 不是少渲染一行，
      // 是整页 TypeError（实测：Cannot read properties of null (reading 'name')）。
      const items: (DemoItem | null)[] = result.items;
      setRows({ items: items.filter((item): item is DemoItem => item !== null), total: result.total });
      setFailed(false);
    } catch (err) {
      setFailed(true);
      setRows(null);
      toast.error(errorMessage(err));
    }
  }, [state.workspaceId]);

  // 翻页/排序不清旧行（表格留在原地更顺），但换工作区必须清：
  // 两张表的数据完全无关，残留几秒会让用户以为切错了地方。
  const loadedWorkspace = useRef(state.workspaceId);
  useEffect(() => {
    if (loadedWorkspace.current !== state.workspaceId) {
      loadedWorkspace.current = state.workspaceId;
      setRows(null);
    }
    // 勾的是"这一页这几行"，翻页或换工作区后它们不再是同一批。
    setSelected([]);
    void load(query);
  }, [query, load, state.workspaceId]);

  const pages = rows ? Math.max(1, Math.ceil(rows.total / PAGE_SIZE)) : 1;

  function applySearch(event: React.FormEvent) {
    event.preventDefault();
    setQuery({ ...query, page: 1, search: searchDraft.trim() });
  }

  function sortBy(clicked: ColumnId) {
    // 换排序就是换一批数据，回到第 1 页；留在第 5 页只会看见一个空页。
    setQuery({ ...query, page: 1, ...nextSort(query, clicked) });
  }

  function toggleRow(id: number) {
    setSelected((current) =>
      current.includes(id) ? current.filter((value) => value !== id) : [...current, id],
    );
  }

  function toggleAll() {
    const ids = (rows?.items ?? []).map((item) => item.id);
    const allChecked = ids.length > 0 && ids.every((id) => selected.includes(id));
    setSelected(allChecked ? [] : ids);
  }

  async function openEdit(id: number) {
    setDialogError(null);
    try {
      // 编辑弹窗从库里那一行起步，而不是从页面上持有的旧对象：
      // DemoRepo.Update 是 AllCols 全行覆盖，只传改动过的字段会把其余列清零（repo_demo.go 注释里的实测）。
      setEditing({ open: true, item: await getDemo(id, state.workspaceId ?? 0) });
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  async function submitItem(values: ItemValues) {
    setPending(true);
    setDialogError(null);
    try {
      if (editing.item) {
        // 整行提交：updatedAt 由 xorm 的 updated 标签覆盖（session_update.go:302），
        // createdAt 却会被原样写回（AllCols 让 session_update.go:275 那个跳过分支失效），
        // 所以必须把库里那行带回来、只覆盖三个可编辑字段。
        await updateDemo({ ...editing.item, ...values }, state.workspaceId ?? 0);
        toast.success(t("demo:updated"));
        setQuery({ ...query }); // 新对象 → 触发重读，留在本页
      } else {
        await createDemo({
          id: 0,
          workspaceId: state.workspaceId ?? 0,
          createdAt: ZERO_TIME,
          updatedAt: ZERO_TIME,
          ...values,
        }, state.workspaceId ?? 0);
        toast.success(t("demo:created"));
        // 回第 1 页重新读：Create 不回传 id（§0.3），没有别的办法看到刚建的那条。
        setQuery({ ...query, page: 1 });
      }
      setEditing({ open: false, item: null });
    } catch (err) {
      setDialogError(errorMessage(err));
    } finally {
      setPending(false);
    }
  }

  async function confirmDelete() {
    if (!confirmIds) return;
    setPending(true);
    try {
      const deleted = await batchDeleteDemo(confirmIds, state.workspaceId ?? 0);
      const missing = confirmIds.length - deleted;
      toast.success(
        missing > 0
          ? t("demo:deletedSome", { n: deleted, missing })
          : t("demo:deleted", { n: deleted }),
      );
      setConfirmIds(null);
      setQuery({ ...query });
    } catch (err) {
      setConfirmIds(null);
      toast.error(errorMessage(err));
    } finally {
      setPending(false);
    }
  }

  if (failed) {
    return (
      <div className="flex flex-col items-start gap-3">
        <p role="alert" className="text-sm text-destructive">
          {t("common:loadFailed")}
        </p>
        <Button variant="outline" size="sm" onClick={() => void load(query)}>
          {t("common:retry")}
        </Button>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <Card>
        <CardContent className="flex flex-wrap items-end gap-3">
          <form className="flex items-end gap-2" onSubmit={applySearch}>
            <Field>
              <FieldLabel htmlFor="demo-search">{t("demo:searchLabel")}</FieldLabel>
              <Input
                id="demo-search"
                value={searchDraft}
                placeholder={t("demo:searchPlaceholder")}
                onChange={(event) => setSearchDraft(event.target.value)}
              />
            </Field>
            <Button type="submit" variant="outline" size="sm">
              {t("demo:searchLabel")}
            </Button>
          </form>
          <div className="ml-auto flex gap-2">
            <Button
              size="sm"
              variant="destructive"
              disabled={selected.length === 0}
              onClick={() => setConfirmIds(selected)}
            >
              {t("demo:deleteSelected")}
            </Button>
            <Button
              size="sm"
              onClick={() => setEditing({ open: true, item: null })}
            >
              {t("demo:create")}
            </Button>
          </div>
        </CardContent>
      </Card>

      <p className="text-xs text-muted-foreground">{t("demo:searchHint")}</p>

      {rows === null ? (
        <div className="flex flex-col gap-2">
          {Array.from({ length: 5 }, (_, index) => (
            <Skeleton key={index} className="h-10 w-full" />
          ))}
        </div>
      ) : rows.items.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t("demo:emptyTitle")}</EmptyTitle>
            <EmptyDescription>{t("demo:emptyDescription")}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-8">
                <input
                  type="checkbox"
                  className="size-4"
                  aria-label={t("demo:selectAll")}
                  checked={rows.items.every((item) => selected.includes(item.id))}
                  onChange={toggleAll}
                />
              </TableHead>
              {dataColumns.map((column) => (
                <TableHead key={column.id} aria-sort={ariaSort(column.id, query)}>
                  <Button
                    variant="ghost"
                    size="xs"
                    onClick={() => sortBy(column.id)}
                  >
                    {t(column.labelKey)}
                  </Button>
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.items.map((item) => (
              <TableRow
                key={item.id}
                aria-label={item.name}
                tabIndex={0}
                className="cursor-pointer focus-visible:outline-ring focus-visible:outline-2"
                onClick={() => dispatch({ type: "db/open-detail", id: item.id })}
                onKeyDown={(event) => {
                  // 行本身是详情入口；键盘用户必须也能打开（只挂 onClick 会完全挡住他们）。
                  // 勾选框有自己的交互，它的 change 事件不会冒泡成 keydown 到这里误开抽屉。
                  if (event.key === "Enter" || event.key === " ") {
                    event.preventDefault();
                    dispatch({ type: "db/open-detail", id: item.id });
                  }
                }}
              >
                {/* 勾行不该开详情抽屉：点击在这一格就截住，不冒到 tr 上。 */}
                <TableCell onClick={(event) => event.stopPropagation()}>
                  <input
                    type="checkbox"
                    className="size-4"
                    aria-label={t("demo:selectRow", { name: item.name })}
                    checked={selected.includes(item.id)}
                    onChange={() => toggleRow(item.id)}
                  />
                </TableCell>
                <TableCell className="tabular-nums">{formatCount(item.id)}</TableCell>
                <TableCell>{item.name}</TableCell>
                <TableCell className="text-right tabular-nums">{formatMoney(item.price)}</TableCell>
                <TableCell className="text-right tabular-nums">{formatCount(item.quantity)}</TableCell>
                <TableCell className="whitespace-nowrap">{formatDateTime(item.createdAt)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      <div className="flex items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          disabled={query.page <= 1}
          onClick={() => setQuery({ ...query, page: query.page - 1 })}
        >
          {t("demo:prevPage")}
        </Button>
        <Button
          variant="outline"
          size="sm"
          disabled={query.page >= pages}
          onClick={() => setQuery({ ...query, page: query.page + 1 })}
        >
          {t("demo:nextPage")}
        </Button>
        <span className="text-sm text-muted-foreground tabular-nums">
          {t("demo:pageInfo", { page: query.page, pages, total: rows?.total ?? 0 })}
        </span>
      </div>

      <ItemDetailSheet
        item={detailItem}
        onClose={() => dispatch({ type: "db/close-detail" })}
        onEdit={(id) => {
          // 先关抽屉再开编辑弹窗：两个 dialog 同时在场会让 findByRole("dialog") 歧义。
          dispatch({ type: "db/close-detail" });
          void openEdit(id);
        }}
        onDelete={(id) => {
          dispatch({ type: "db/close-detail" });
          setConfirmIds([id]);
        }}
      />

      <ItemDialog
        open={editing.open}
        item={editing.item}
        busy={pending}
        serverError={dialogError}
        onClose={() => {
          setEditing({ open: false, item: null });
          setDialogError(null);
        }}
        onSubmit={submitItem}
      />

      {/* 删除确认共用一个对话框：单条删除和批量删除要的是同一次"你确定吗"。 */}
      <Dialog
        open={confirmIds !== null}
        onOpenChange={(next: boolean) => {
          if (!next) setConfirmIds(null);
        }}
      >
        <DialogContent closeLabel={t("common:close")}>
          <DialogHeader>
            <DialogTitle>{t("demo:confirmTitle")}</DialogTitle>
            <DialogDescription>
              {t("demo:confirmDescription", { n: confirmIds?.length ?? 0 })}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirmIds(null)}>
              {t("demo:cancel")}
            </Button>
            <Button variant="destructive" disabled={pending} onClick={() => void confirmDelete()}>
              {t("demo:confirmOk")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function ariaSort(column: ColumnId, query: Query): "ascending" | "descending" | "none" {
  if (query.sort !== column) return "none";
  return query.desc ? "descending" : "ascending";
}
