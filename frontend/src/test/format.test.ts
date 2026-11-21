import { describe, expect, it } from "vitest";

import { applyLanguage } from "@/i18n";
import { formatCount, formatDateTime, formatMoney } from "@/lib/format";

// Node 24 带完整 ICU，分隔符这些断言在本机是确定的；
// 若哪天 CI 用 tiny-icu 建 Node，formatCount 会退回不带分组——那时该改的是 CI 镜像，不是这里的期望值。
describe("Intl 展示", () => {
  it("按当前语言分组，金额固定两位", async () => {
    await applyLanguage("en-US");
    expect(formatCount(1234567)).toBe("1,234,567");
    expect(formatMoney(1234.5)).toBe("1,234.50");
    expect(formatMoney(0)).toBe("0.00");

    await applyLanguage("zh-CN");
    expect(formatCount(1234567)).toBe("1,234,567");
    expect(formatMoney(1234.5)).toBe("1,234.50");
  });

  it("带偏移的 RFC3339（§0.3 实测的 Go 序列化形状）能格式化", () => {
    const text = formatDateTime("2026-11-05T02:08:39+08:00");
    expect(text).not.toContain("Invalid");
    expect(text.length).toBeGreaterThan(0);
  });

  it("脏值原样显示，绝不出现 Invalid Date", () => {
    expect(formatDateTime("not-a-time")).toBe("not-a-time");
    expect(formatDateTime("")).toBe("");
  });
});
