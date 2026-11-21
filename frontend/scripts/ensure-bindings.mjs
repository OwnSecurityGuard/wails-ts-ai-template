// fresh clone 后 frontend/bindings/ 不存在（gitignore 生成物），而 typecheck/test/build
// 全都 import 它——直接跑 npm 脚本会得到一堆"找不到模块"。这里在 npm 的 pre* 钩子里
// 检查：已有绑定就立刻返回（本地开发与 CI 重复跑钩子零成本），缺失才调 wails3 生成。
//
// 用 -i 与 build/Taskfile.yml:191 的口径一致；README 那条不带 -i 的命令是 class 模式，
// 两种都能被 api.ts 接住，但混着用会让 diff 看起来像坏了。
import { existsSync, readdirSync } from "node:fs";
import { spawnSync } from "node:child_process";
import path from "node:path";
import { fileURLToPath } from "node:url";

const frontend = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const repo = path.resolve(frontend, "..");
const bindings = path.join(frontend, "bindings");

function hasBindings(dir) {
  if (!existsSync(dir)) return false;
  return readdirSync(dir, { withFileTypes: true }).some((entry) => entry.isDirectory());
}

if (hasBindings(bindings)) process.exit(0);

console.log("bindings 缺失，正在生成（wails3 generate bindings -ts -i -d frontend/bindings）…");
const result = spawnSync(
  process.platform === "win32" ? "wails3.exe" : "wails3",
  ["generate", "bindings", "-ts", "-i", "-d", "frontend/bindings"],
  { cwd: repo, stdio: "inherit", shell: process.platform === "win32" },
);
if (result.error) {
  console.error(`无法生成 bindings：${result.error.message}`);
  console.error("先安装 wails3 CLI v3.1.0，或从仓库根目录跑 wails3 generate bindings -ts -i -d frontend/bindings");
}
process.exit(result.status ?? 1);
