// 与 internal/store/model.DefaultWorkspaceID 对齐：迁移把存量数据都放在这个 id 下。
// Go 的常量不绑到前端，所以这里写死一次；改后端时记得改这里。
// 独立成模块是为了让 ui-store 不必经过 api.ts——
// 大量页面测试 mock 了 @/lib/api，常量走那里会让整个模块加载失败。
export const DEFAULT_WORKSPACE_ID = 1;
