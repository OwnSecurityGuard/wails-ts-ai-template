## 改了什么

<!-- 一句话；说明影响哪一层 -->

## 为什么

<!-- 链接相关 issue，或说明它解决的使用者痛点 -->

## 验证

- [ ] `task check` 全绿（附上关键输出）
- [ ] 若是 Go 服务签名变更：已重新生成 `frontend/bindings/` 且无残留 diff
- [ ] 若新增页面/服务：中英 locale、namespace 登记、路由登记三处齐全
- [ ] 若改 Go model 字段：已加 migration
- [ ] `README.md` 的「改名清单」「已知限制」「测试计数」已同步（若受影响）
- [ ] `CHANGELOG.md` 的 `[Unreleased]` 已记录

## 对下游的影响

<!-- 会不会让已有 fork 需要手工迁移？如会，写清步骤 -->
