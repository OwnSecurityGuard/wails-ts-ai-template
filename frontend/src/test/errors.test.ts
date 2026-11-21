import { describe, expect, it } from "vitest";

import { applyLanguage } from "@/i18n";
import { errorMessage, toAppError } from "@/lib/errors";

// 形状来源见 §0.8 H：runtime 抛 RuntimeError，message 是 Msg，码在 cause.Code。
describe("toAppError", () => {
  it("从 cause 取码（正常路径）", () => {
    const err = Object.assign(new Error("记录不存在"), {
      name: "RuntimeError",
      cause: { Code: "db.not_found", Msg: "记录不存在" },
    });
    expect(toAppError(err)).toEqual({ code: "db.not_found", msg: "记录不存在" });
  });

  it("cause 是 {} 时（被 %w 包裹过的错误，§0.3）码为空、不崩", () => {
    const err = Object.assign(new Error("boom"), { name: "RuntimeError", cause: {} });
    expect(toAppError(err)).toEqual({ code: "", msg: "boom" });
  });

  it("cause 缺字段或压根没有 cause 都能兜住", () => {
    expect(toAppError(new Error("plain"))).toEqual({ code: "", msg: "plain" });
    expect(toAppError({ cause: { Code: 123 } })).toEqual({ code: "", msg: "[object Object]" });
    expect(toAppError("a string")).toEqual({ code: "", msg: "a string" });
  });
});

describe("errorMessage", () => {
  it("命中码表就取文案", () => {
    const err = Object.assign(new Error("no such row"), {
      cause: { Code: "db.not_found", Msg: "no such row" },
    });
    expect(errorMessage(err)).toBe("记录不存在");
  });

  it("码不在表里（新增码忘了补文案）回退显示 Msg，不显示裸键", () => {
    const err = Object.assign(new Error("brand new failure"), {
      cause: { Code: "db.future_code", Msg: "brand new failure" },
    });
    expect(errorMessage(err)).toBe("brand new failure");
  });

  it("按当前语言取", async () => {
    await applyLanguage("en-US");
    const err = Object.assign(new Error("x"), { cause: { Code: "validation.failed", Msg: "x" } });
    expect(errorMessage(err)).toBe("Input did not pass validation");
    await applyLanguage("zh-CN");
  });
});
