import path from "node:path";

import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  plugins: [react()],
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    // 两种后缀都收：只写 .test 的话，别人加一个 *.spec.ts 会得到"1 passed、退出 0"——
    // 一条永远不会执行的测试比一条红的测试更糟（实测）。
    include: ["src/**/*.{test,spec}.{ts,tsx}"],
  },
});
