import { describe, expect, it } from "vitest";

import i18n, { applyLanguage, SUPPORTED_LANGS } from "@/i18n";
import { routeViews } from "@/routes";

// eager glob：新增 namespace（Task 26 的 settings、27 的 demo、28 的 chat）自动进这条门，
// 不用每加一页就改一次测试——那是最容易被忘掉的 parity。
const modules = import.meta.glob("../i18n/locales/*/*.json", { eager: true }) as Record<
  string,
  { default: Record<string, string> }
>;

function flatten(value: unknown, prefix = ""): string[] {
  if (value === null || typeof value !== "object") return [prefix];
  return Object.entries(value as Record<string, unknown>).flatMap(([k, v]) =>
    flatten(v, prefix === "" ? k : `${prefix}.${k}`),
  );
}

// "../i18n/locales/zh-CN/nav.json" → { lang: "zh-CN", ns: "nav" }
function parse(path: string): { lang: string; ns: string } {
  const parts = path.split("/");
  const lang = parts[parts.length - 2];
  const ns = parts[parts.length - 1].replace(/\.json$/, "");
  return { lang, ns };
}

const byNs = new Map<string, Map<string, Record<string, string>>>();
for (const [path, mod] of Object.entries(modules)) {
  const { lang, ns } = parse(path);
  const group = byNs.get(ns) ?? new Map<string, Record<string, string>>();
  group.set(lang, mod.default);
  byNs.set(ns, group);
}

describe("资源树", () => {
  it("每个 namespace 的两种语言键集合完全相同", () => {
    for (const [ns, perLang] of byNs) {
      const langs = [...perLang.keys()];
      expect(langs.sort(), `${ns} 少一种语言`).toEqual([...SUPPORTED_LANGS].sort());
      const baseline = flatten(perLang.get(langs[0])!).sort();
      for (const lang of langs.slice(1)) {
        expect(flatten(perLang.get(lang)!).sort(), `${ns} 在 ${lang} 的键不一致`).toEqual(baseline);
      }
    }
  });

  it("所有值都是非空字符串（空串会让界面显示空白而不是回退）", () => {
    for (const [ns, perLang] of byNs) {
      for (const [lang, table] of perLang) {
        for (const key of Object.keys(table)) {
          expect(typeof table[key], `${ns}/${lang}/${key} 不是字符串`).toBe("string");
          expect(table[key].trim(), `${ns}/${lang}/${key} 是空串`).not.toBe("");
        }
      }
    }
  });

  // 语言清单和目录的一致性由 Go 侧的 TestLocaleDirsMatchSupportedLangs 守（Step 1）；
  // 这里守另一头：SUPPORTED_LANGS 里每个语言都得有目录，否则 applyLanguage 会切到空资源。
  it("SUPPORTED_LANGS 每个语言都有 nav 与 common 资源", () => {
    for (const lang of SUPPORTED_LANGS) {
      expect(byNs.get("nav")?.has(lang), `${lang} 缺 nav`).toBe(true);
      expect(byNs.get("common")?.has(lang), `${lang} 缺 common`).toBe(true);
    }
  });

  it("导航 labelKey 在两种语言的 nav 树里都存在", () => {
    const nav = byNs.get("nav")!;
    for (const view of routeViews) {
      const [ns, key] = view.labelKey.split(":");
      expect(ns).toBe("nav");
      for (const lang of SUPPORTED_LANGS) {
        expect(Object.keys(nav.get(lang)!), `${lang} 缺 ${key}`).toContain(key);
      }
    }
  });

  // 资源树里有这个 namespace、但没进 i18n 实例的 resources，界面就显示裸键；
  // 上面四条只比键集合，抓不到它。Task 27（demo）、28（chat）各加一棵树，
  // 这条门因此是给未来的任务用的，不只是今天补 settings。
  it("资源树里的每个 namespace 都注册进了 i18n 实例", () => {
    const registered = new Set((i18n.options.ns ?? []) as string[]);
    for (const ns of byNs.keys()) {
      expect(registered.has(ns), `${ns} 有资源文件但没挂进 i18n（界面会显示裸键）`).toBe(true);
    }
  });
});

describe("applyLanguage", () => {
  it("非法值与空串都回落默认语言，并同步 <html lang>", async () => {
    expect(await applyLanguage("fr-FR")).toBe("zh-CN");
    expect(document.documentElement.lang).toBe("zh-CN");
    expect(await applyLanguage("")).toBe("zh-CN");
    expect(await applyLanguage("en-US")).toBe("en-US");
    expect(i18n.language).toBe("en-US");
    await applyLanguage("zh-CN"); // 收尾复位，别把默认中文的状态留给后面的用例
  });
});
