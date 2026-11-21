import js from "@eslint/js";
import globals from "globals";
import tseslint from "typescript-eslint";

export default tseslint.config(
  {
    // 两处生成物：bindings/ 是 wails3 生成的，src/components/ui/ 是 shadcn 生成的。
    // 生成物不归我们审；shadcn 的 ui/ 里必有未用 import（见 tsconfig 的 noUnusedLocals=false），
    // 不 ignore 的话 npm run lint 永远红。
    ignores: [
      "bindings/**",
      "src/components/ui/**",
      "dist/**",
      "node_modules/**",
    ],
  },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    // 根目录脚本与 src/test 里读源码的那组用例跑在 node 下，不是浏览器。
    files: ["scripts/**/*.mjs", "src/test/**/*.{ts,tsx}"],
    languageOptions: {
      ecmaVersion: 2022,
      sourceType: "module",
      globals: globals.node,
    },
  },
  {
    files: ["src/**/*.{ts,tsx}"],
    languageOptions: {
      ecmaVersion: 2022,
      sourceType: "module",
      globals: globals.browser,
    },
    rules: {
      // 绑定层要接 {"Code","Msg"} 这种未知形状（§0.3），禁 any 只会逼人写 as。
      "@typescript-eslint/no-explicit-any": "off",
      // tsconfig 让开的这道门在这里补上：未用变量/未用参数一律报。
      "@typescript-eslint/no-unused-vars": [
        "error",
        { argsIgnorePattern: "^_", varsIgnorePattern: "^_" },
      ],
    },
  },
);
