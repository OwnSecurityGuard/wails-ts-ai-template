import i18n from "i18next";
import { initReactI18next } from "react-i18next";

import zhChat from "./locales/zh-CN/chat.json";
import zhCommon from "./locales/zh-CN/common.json";
import zhDemo from "./locales/zh-CN/demo.json";
import zhErrors from "./locales/zh-CN/errors.json";
import zhNav from "./locales/zh-CN/nav.json";
import zhSettings from "./locales/zh-CN/settings.json";
import zhTrace from "./locales/zh-CN/trace.json";
import zhUpdate from "./locales/zh-CN/update.json";
import zhWorkspace from "./locales/zh-CN/workspace.json";
import enChat from "./locales/en-US/chat.json";
import enCommon from "./locales/en-US/common.json";
import enDemo from "./locales/en-US/demo.json";
import enErrors from "./locales/en-US/errors.json";
import enNav from "./locales/en-US/nav.json";
import enSettings from "./locales/en-US/settings.json";
import enTrace from "./locales/en-US/trace.json";
import enUpdate from "./locales/en-US/update.json";
import enWorkspace from "./locales/en-US/workspace.json";

// 语言清单与 internal/service/settings_service.go 的 supportedLangs 一一对应，
// 一致性由 internal/service/locales_parity_test.go 钉住（Go→前端方向），
// 反方向由 src/test/locales.test.ts 钉（前端资源树里每个语言都得有目录）。
export const SUPPORTED_LANGS = ["zh-CN", "en-US"] as const;
export type Lang = (typeof SUPPORTED_LANGS)[number];

// 默认值要和 model.DefaultLang（"zh-CN"）保持一致；
// applyLanguage 的兜底也用它，两处不同步就会出现"库里说中文、首屏是英文"。
export const DEFAULT_LANG: Lang = "zh-CN";

i18n.use(initReactI18next).init({
  resources: {
    "zh-CN": { nav: zhNav, common: zhCommon, errors: zhErrors, settings: zhSettings, demo: zhDemo, chat: zhChat, workspace: zhWorkspace, trace: zhTrace, update: zhUpdate },
    "en-US": { nav: enNav, common: enCommon, errors: enErrors, settings: enSettings, demo: enDemo, chat: enChat, workspace: enWorkspace, trace: enTrace, update: enUpdate },
  },
  lng: DEFAULT_LANG,
  fallbackLng: DEFAULT_LANG,
  ns: ["common", "nav", "errors", "settings", "demo", "chat", "workspace", "trace", "update"],
  defaultNS: "common",
  // 错误码本身就是带点的字符串（db.init_failed）。keySeparator 不关掉的话
  // t("errors:db.init_failed") 会被当成 errors → db → init_failed 的嵌套路径，永远查不到。
  keySeparator: false,
  nsSeparator: ":",
  interpolation: { escapeValue: false },
});

export function isSupportedLang(value: string): value is Lang {
  return (SUPPORTED_LANGS as readonly string[]).includes(value);
}

// 回落必须发生在这一层：Go 的读路径没有回落（§0.5），
// 缺行返回 ""，而库里的值还可能被手工改成任意字符串（比如 fr-FR）。
// 返回实际生效的语言，调用方（main.tsx / LangSwitch）据此再同步一次。
export async function applyLanguage(value: string): Promise<Lang> {
  const next = isSupportedLang(value) ? value : DEFAULT_LANG;
  if (i18n.language !== next) {
    await i18n.changeLanguage(next);
  }
  // index.html 里写死的 lang 只是首帧；真正跟着设置走的是这里。
  document.documentElement.lang = next;
  return next;
}

export default i18n;
