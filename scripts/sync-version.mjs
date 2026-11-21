// 版本号单一来源是根目录 VERSION；build/config.yml 与 frontend/package.json 是它的两份镜像。
// 默认写入镜像；--check 只校验不写（CI 门禁用，漂移就报错）。
//
// 为什么不用 npm version：那是 npm 包的语义，跟 Wails 的 info.version 无关；
// 为什么不让 wails3 自己管：v3.1.0 只在使用处读，没有"设置版本"的命令。
import { readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, "..");
const checkOnly = process.argv.includes("--check");

const version = readFileSync(path.join(repo, "VERSION"), "utf8").trim();
if (!/^\d+\.\d+\.\d+$/.test(version)) {
  console.error(`VERSION 内容不是 x.y.z：${version}`);
  process.exit(1);
}

const targets = [
  {
    file: "build/config.yml",
    pattern: /^(\s+version:\s*)"[^"]+"(\s*#.*)?$/m,
    replacement: `$1"${version}"$2`,
  },
  {
    file: "frontend/package.json",
    pattern: /^(\s*"version":\s*)"[^"]+",?$/m,
    replacement: `$1"${version}",`,
  },
];

let drift = false;

// package-lock.json 有两处属于本项目的版本：**顶层**与 `packages[""]`。
// 绝对不能用 /^(\s*"version")/gm 通配——那会把 500 多个依赖的版本全改成项目版本。
// 做法：只替换文件开头到第一个依赖条目之前的两处，且第二处必须紧跟 `"": {`。
const lockFile = path.join(repo, "frontend/package-lock.json");
const lockBefore = readFileSync(lockFile, "utf8");
const lockAfter = lockBefore.replace(
  /^(\{\s*\n\s*"name":\s*"[^"]+",\s*\n\s*"version":\s*)"[^"]+"(\s*,\s*\n\s*"lockfileVersion")/,
  `$1"${version}"$2`,
).replace(
  /^(\s{4}"":\s*\{\s*\n\s*"name":\s*"[^"]+",\s*\n\s*"version":\s*)"[^"]+"/m,
  `$1"${version}"`,
);
if (lockBefore === lockAfter && !lockBefore.includes(`"version": "${version}"`)) {
  console.error("frontend/package-lock.json 的项目版本字段结构变了，别用宽松正则硬塞");
  process.exit(1);
}
if (lockBefore !== lockAfter) {
  if (checkOnly) {
    console.error(`frontend/package-lock.json 的版本与 VERSION (${version}) 不一致，跑 sync-version.mjs 同步`);
    drift = true;
  } else {
    writeFileSync(lockFile, lockAfter);
    console.log(`frontend/package-lock.json → ${version}`);
  }
}

for (const target of targets) {
  const file = path.join(repo, target.file);
  const before = readFileSync(file, "utf8");
  if (!target.pattern.test(before)) {
    console.error(`${target.file} 找不到 version 字段（模板结构可能已变，别硬塞）`);
    process.exit(1);
  }
  const after = before.replace(target.pattern, target.replacement);
  if (before === after) continue;
  if (checkOnly) {
    console.error(`${target.file} 的版本与 VERSION (${version}) 不一致，跑 node scripts/sync-version.mjs 同步`);
    drift = true;
  } else {
    writeFileSync(file, after);
    console.log(`${target.file} → ${version}`);
  }
}
if (drift) process.exit(1);
