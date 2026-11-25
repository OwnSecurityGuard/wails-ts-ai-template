// fresh clone 后 frontend/bindings/ 不存在（gitignore 生成物），而 typecheck/test/build
// 全都 import 它——直接跑 npm 脚本会得到一堆"找不到模块"。这里在 npm 的 pre* 钩子里
// 检查：已有健康绑定就立刻返回（本地开发与 CI 重复跑钩子零成本），缺失或坏了才生成。
//
// 用 -i 与 build/Taskfile.yml:191 的口径一致；README 那条不带 -i 的命令是 class 模式，
// 两种都能被 api.ts 接住，但混着用会让 diff 看起来像坏了。
//
// "健康"判据是 bindings/events/index.ts：v3.1 产出 .ts，v3.0 alpha 只产出 .js。
// 只看目录是否存在会把 alpha 留下的 .js 误判成有效绑定，typecheck 于是报一堆
// TS7016（找不到声明文件）——那不是绑定缺失，是 wails3 版本不对。
import { existsSync, readdirSync, rmSync } from "node:fs";
import { spawnSync } from "node:child_process";
import path from "node:path";
import { fileURLToPath } from "node:url";

const frontend = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const repo = path.resolve(frontend, "..");
const bindings = path.join(frontend, "bindings");
const healthy = path.join(bindings, "events", "index.ts");
const cli = process.platform === "win32" ? "wails3.exe" : "wails3";

if (existsSync(healthy)) process.exit(0);

// 目录在但不是健康绑定（典型：alpha 版 wails3 覆盖成的 .js）→ 先清掉再生成，
// 否则残留的 .js 会继续让 typecheck 报找不到声明。bindings 是 gitignore 生成物，删了可重建。
if (existsSync(bindings)) {
  const stale = readdirSync(bindings, { withFileTypes: true }).some((e) => e.isDirectory());
  if (stale) console.log("检测到不兼容的旧 bindings（缺 events/index.ts），清理后重新生成…");
  rmSync(bindings, { recursive: true, force: true });
}

console.log("bindings 缺失或不健康，正在生成（wails3 generate bindings -ts -i -d frontend/bindings）…");
const result = spawnSync(cli,
  ["generate", "bindings", "-ts", "-i", "-d", "frontend/bindings"],
  { cwd: repo, stdio: "inherit", shell: process.platform === "win32" },
);
if (result.error) {
  console.error(`无法生成 bindings：${result.error.message}`);
  console.error("先安装 wails3 CLI v3.1.0，或从仓库根目录跑 wails3 generate bindings -ts -i -d frontend/bindings");
  process.exit(1);
}
if (result.status !== 0) process.exit(result.status ?? 1);

// 生成命令返回 0 但产物仍不健康：几乎都是 PATH 里那个旧版 wails3（v3.0 alpha 只产 .js）。
// 这里给明确诊断，别把问题留给 typecheck 去报一堆看不懂的 TS7016。
if (!existsSync(healthy)) {
  console.error("wails3 生成成功但 bindings 缺 events/index.ts —— 当前 CLI 版本不兼容：v3.0 alpha 只产出 .js（无类型声明），或产出结构不同。");
  console.error("检查版本：wails3 version（需要 v3.1.0）。PATH 里若有旧版，请把 v3.1.0 放到前面后重试。");
  process.exit(1);
}
