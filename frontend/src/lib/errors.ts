import i18n from "@/i18n";

export type AppErrorShape = { code: string; msg: string };

// Wails 边界抛的是 RuntimeError：message = apperr 的 Msg，code 在 cause.Code（§0.8 H）。
// cause 是 Go 结构体 json.Marshal 的结果，键名就是 Go 的字段名 "Code"/"Msg"（没有 json tag）。
// 所以这两个字面量属于跨语言契约：改 apperr.Error 的字段名要同时改这里。
export function toAppError(err: unknown): AppErrorShape {
  const e = err as { cause?: unknown; message?: unknown } | null | undefined;
  const cause = e?.cause as { Code?: unknown; Msg?: unknown } | null | undefined;
  const code = typeof cause?.Code === "string" ? cause.Code : "";
  const msgFromCause = typeof cause?.Msg === "string" ? cause.Msg : "";
  const msg = msgFromCause || (typeof e?.message === "string" ? e.message : String(err));
  return { code, msg };
}

// 文案优先按码取（双语一致由 locales parity 测试保证），取不到退回后端原文。
// 未登记的码不许显示裸键：i18next 找不到键会原样返回 "errors:xxx"，
// 用户看到的就是一串内部标识——exists 先判一下，不判等于放弃了这条兜底。
// 不传 keySeparator：实例级已经关了（i18n/index.ts），再传一遍是给下一个读代码的人埋问号。
export function errorMessage(err: unknown): string {
  const { code, msg } = toAppError(err);
  if (!code) return msg;
  const key = `errors:${code}`;
  return i18n.exists(key) ? i18n.t(key) : msg;
}
