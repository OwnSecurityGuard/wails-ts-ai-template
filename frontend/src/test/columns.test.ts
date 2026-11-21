import { describe, expect, it } from "vitest";

import { SORT_KEYS, dataColumns, nextSort } from "@/features/database/columns";

describe("列定义", () => {
  it("createdAt 的排序键是库列名 created_at，不是 JSON 字段名", () => {
    expect(SORT_KEYS.createdAt).toBe("created_at");
  });

  it("表头就是这五列，每列都有 demo: 的 labelKey，且排序键不重复", () => {
    expect(dataColumns.map((column) => column.id)).toEqual([
      "id",
      "name",
      "price",
      "quantity",
      "createdAt",
    ]);
    for (const column of dataColumns) {
      expect(column.labelKey.startsWith("demo:")).toBe(true);
    }
    // 重复的排序键会让 parity 测试的数量比对失效（map 去重后看不出少了谁）。
    expect(new Set(Object.values(SORT_KEYS)).size).toBe(5);
  });

  it("同列再点翻方向，换列回升序", () => {
    expect(nextSort({ sort: "price", desc: false }, "price")).toEqual({ sort: "price", desc: true });
    expect(nextSort({ sort: "price", desc: true }, "price")).toEqual({ sort: "price", desc: false });
    expect(nextSort({ sort: "price", desc: true }, "name")).toEqual({ sort: "name", desc: false });
  });
});
