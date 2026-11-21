// 表头顺序与"列 → 排序键"映射。右值必须是 xorm 的列名（ListQuery.sort 拼进 ORDER BY，
// 白名单在 internal/store/repo_demo.go 的 sortable），不是 JSON 字段名：createdAt 对 created_at。
// 一致性由 internal/store/sort_keys_parity_test.go 双向钉住。
export const SORT_KEYS = {
  id: "id",
  name: "name",
  price: "price",
  quantity: "quantity",
  createdAt: "created_at",
} as const;

export type ColumnId = keyof typeof SORT_KEYS;

export const dataColumns: readonly { id: ColumnId; labelKey: string }[] = [
  { id: "id", labelKey: "demo:colId" },
  { id: "name", labelKey: "demo:colName" },
  { id: "price", labelKey: "demo:colPrice" },
  { id: "quantity", labelKey: "demo:colQuantity" },
  { id: "createdAt", labelKey: "demo:colCreatedAt" },
];

// updatedAt 不列表头也不给排序：它不在 sortable 白名单里（要加就是 repo_demo.go 的一行）。

export function nextSort(
  current: { sort: ColumnId; desc: boolean },
  clicked: ColumnId,
): { sort: ColumnId; desc: boolean } {
  // 同列再点翻方向，换列回升序。这条小规则单拎出来是因为写在点击回调里时，
  // 它只能靠"点两次 UI"才测得到——而翻转本身是最容易写错的一半。
  if (current.sort === clicked) return { sort: clicked, desc: !current.desc };
  return { sort: clicked, desc: false };
}
