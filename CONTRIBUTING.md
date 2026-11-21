# 贡献指南

这是个模板项目，贡献的目标只有两个：**让 fresh clone 更容易跑起来**，以及**让照抄某一屏的开发者不容易抄错**。功能膨胀不属于这个仓库。

## 开工前

1. 读 `README.md`，尤其是第一节「改名清单」、第三节架构图、第八节已知限制。
2. 读 `docs/superpowers/specs/` 的设计文档和对应 plan 末尾的「勘误/实测」表格。那些表格是带文件行号的证据，不是注释。
3. 确认前置版本：Go 1.26+、Node 版本见 `.nvmrc`、wails3 CLI v3.1.0。

## 本地门禁

改完必须跑通全部门禁，CI 跑的是同一组命令：

```bash
task check
```

没有 GNU Task 时用 `wails3 task check`。要单独跑某一侧，见 `README.md` 第九节。

**不要**手动改 `frontend/bindings/`——它是生成物且被 gitignore。Go 服务签名变了就跑 `wails3 generate bindings -ts -i -d frontend/bindings`（`-i` 与 Taskfile 内部口径一致），CI 会验证重新生成后无 diff。

## 提交与 PR

- 一个独立的改动一个提交；提交信息前加类型前缀：`feat:` / `fix:` / `docs:` / `chore:` / `test:`。
- PR 描述里写清：改了哪一层（Go / 绑定 / 前端 / 文档）、新增或删除了哪些测试、是否影响「改名清单」的条目数。
- 新增页面/服务必须同时改中英两份 locale、在 `src/i18n/index.ts` 登记 namespace、在 `src/routes/index.tsx` 登记路由。parity 测试会挡住前两项，第三项只能自己看一眼。
- 改 Go model 字段必须加 migration（见 `internal/store/migrations.go`），否则存量库没有升级路径。

## 报告问题

用 GitHub Issue 模板。模板特有的问题（改名漏了、fresh clone 断裂、parity 测试红）请附上 `task check` 的完整输出和工具链版本。
