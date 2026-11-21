import i18n from "@/i18n";

// 数字与日期一律走 Intl，语言取 i18n.language（用户设定、存在库里的那个），
// 不是 navigator.language——后者会让设置页切了语言而数字没切。
export function formatCount(value: number): string {
  return new Intl.NumberFormat(i18n.language).format(value);
}

// 不带币种符号：demo 表的 price 没有货币单位，写 $ 或 ¥ 都是替模板用户做决定。
// 固定两位是把"金额"这个视觉约定给出来，不是精度处理——库里 float64 的精度另说。
export function formatMoney(value: number): string {
  return new Intl.NumberFormat(i18n.language, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(value);
}

export function formatDateTime(iso: string): string {
  if (iso === "") return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso; // 库里是脏值就原样显示，别抛 "Invalid Date"
  return new Intl.DateTimeFormat(i18n.language, { dateStyle: "medium", timeStyle: "short" }).format(date);
}
