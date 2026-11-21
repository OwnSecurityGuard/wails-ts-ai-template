/// <reference types="node" />
import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

// 模板工程本身的"元数据 parity"：CI、门禁入口、版本、工具链、初始化钩子。
// 这些文件不参与运行时，但它们是"克隆下来就能用"的承诺本身——
// 靠读源码断言钉住，避免改了一处忘了另一处（同 locales.test.ts / startup-theme.test.tsx 的做法）。
const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, "../../..");

function read(relative: string): string {
  return readFileSync(path.join(repo, relative), "utf8");
}

const ci = (): string => read(".github/workflows/ci.yml");
const taskfile = (): string => read("Taskfile.yml");
const version = (): string => read("VERSION").trim();
const pkg = (): Record<string, unknown> =>
  JSON.parse(read("frontend/package.json")) as Record<string, unknown>;

describe("开源模板初始化", () => {
  describe("CI 与门禁", () => {
    it("有 GitHub Actions workflow，且覆盖 Go 与前端两道门", () => {
      // CI 不重复抄门禁命令——命令只在 scripts/check.sh 里有一份事实源，
      // 这里验证"CI 调它"+"脚本里确实有那些门"两件事。
      const yml = ci();
      expect(yml).toContain("scripts/check.sh");
      const gate = read("scripts/check.sh");
      for (const cmd of ["go test ./internal/... .", "npm --prefix frontend run typecheck", "npm --prefix frontend run lint", "npm --prefix frontend run test", "npm --prefix frontend run build"]) {
        expect(gate).toContain(cmd);
      }
    });

    it("CI 先生成 bindings 再跑门禁，并用 .nvmrc 固定 Node", () => {
      const yml = ci();
      expect(yml).toContain("generate bindings");
      expect(yml).toContain("node-version-file");
      expect(yml).toContain(".nvmrc");
      expect(yml.indexOf("run: wails3 generate bindings")).toBeLessThan(yml.indexOf("run: bash scripts/check.sh"));
    });

    it("根 Taskfile 有统一的 check 入口", () => {
      expect(taskfile()).toContain("  check:");
    });

    it("有门禁脚本，且 CI 与 Taskfile 都指向它（本地/CI 同源）", () => {
      expect(read("scripts/check.sh")).toContain("go test ./internal/... .");
      expect(ci()).toContain("scripts/check.sh");
      expect(taskfile()).toContain("scripts/check.sh");
    });
  });

  describe("版本单一来源", () => {
    it("VERSION 存在，build/config.yml 与 package.json 跟它一致", () => {
      const v = version();
      expect(v).toMatch(/^\d+\.\d+\.\d+$/);
      expect(read("build/config.yml")).toContain(`version: "${v}"`);
      expect(pkg().version).toBe(v);
    });

    it("有同步脚本，且门禁会校验无漂移", () => {
      expect(read("scripts/sync-version.mjs")).toContain("--check");
      expect(read("scripts/check.sh")).toContain("sync-version.mjs --check");
    });

    it("版本同步只动项目自身两处，不碰任何依赖的版本", () => {
      // 回归守卫：早期用 /^(\s*"version")/gm 通配，把 500 个依赖版本全改成了项目版本。
      const lock = JSON.parse(read("frontend/package-lock.json")) as {
        version: string;
        packages: Record<string, { version?: string }>;
      };
      expect(lock.version).toBe(version());
      expect(lock.packages[""].version).toBe(version());
      const deps = Object.entries(lock.packages).filter(([key]) => key !== "");
      expect(deps.some(([, value]) => value.version === version())).toBe(false);
    });
  });

  describe("fresh clone 体验", () => {
    it("npm 的 build/typecheck/test 前置钩子会自动补 bindings", () => {
      const scripts = pkg().scripts as Record<string, string>;
      expect(scripts.prebuild).toContain("ensure-bindings");
      expect(scripts.pretypecheck).toContain("ensure-bindings");
      expect(scripts.pretest).toContain("ensure-bindings");
    });

    it("ensure-bindings 脚本存在，且/bindings/ 下无 .ts 时才生成", () => {
      const src = read("frontend/scripts/ensure-bindings.mjs");
      expect(src).toContain("generate bindings");
      expect(src).toContain(".ts");
      // 快路径：已有绑定时不调 CLI（本地开发与 CI 重复跑钩子不会变慢）。
      expect(src).toContain("existsSync");
    });

    it("有 .nvmrc，且 Node 版本落在 engines.node 允许的区间", () => {
      const nvmrc = read(".nvmrc").trim();
      expect(nvmrc).toMatch(/^\d+\.\d+\.\d+$/);
      const engines = (pkg().engines as Record<string, string>).node;
      expect(engines).toContain(`^${nvmrc}`);
    });

    it("有 .env.example，只放占位符，不含真实凭据", () => {
      const example = read(".env.example");
      expect(example).toContain("WAILS_AI_API_KEY=");
      // 占位值必须为空或明确的 PLACEHOLDER，防止误提交真 key。
      expect(example).not.toMatch(/WAILS_AI_API_KEY=.+/);
    });

    it("LICENSE 与贡献文档都在，README 引用它们", () => {
      expect(read("LICENSE")).toContain("MIT License");
      expect(read("CONTRIBUTING.md")).toContain("task check");
      expect(read("README.md")).toContain("CONTRIBUTING.md");
    });
  });

  describe("跨平台文本", () => {
    it(".gitattributes 锁定 shell 脚本为 LF，避免 Linux 构建时 shebang 失效", () => {
      expect(read(".gitattributes")).toContain("*.sh text eol=lf");
    });
  });
});
