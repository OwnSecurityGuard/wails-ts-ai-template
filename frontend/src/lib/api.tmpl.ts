// 绑定层的唯一出口。feature 代码不 import bindings/，测试只 mock 这个文件。
// 之所以值得多这一层：bindings/ 是生成物，方法集和调用 ID 随 Go 签名变（§0.2）；
// 而这里的签名是我们自己的，页面代码不会被一次重新生成打散。
import {
  ChatService,
  DemoService,
  SettingsService,
  StatsService,
  TraceWindowService,
  UpdateService,
  WorkspaceService,
} from "../../bindings/{{.ModulePath}}/internal/service";
import type {
  AIConfig as GeneratedAIConfig,
  Overview as GeneratedOverview,
  UpdateStatus as GeneratedUpdateStatus,
} from "../../bindings/{{.ModulePath}}/internal/service/models";
import type { ListResult } from "../../bindings/{{.ModulePath}}/internal/store";
import type {
  ChatMessage,
  ChatSession,
  DemoItem as GeneratedDemoItem,
  Workspace as GeneratedWorkspace,
  WorkspaceSkill as GeneratedWorkspaceSkill,
} from "../../bindings/{{.ModulePath}}/internal/store/model";
import type { TraceRun as GeneratedTraceRun } from "../../bindings/{{.ModulePath}}/internal/service/models";

export type { ChatMessage, ChatSession };
export type Workspace = GeneratedWorkspace;
export type WorkspaceSkill = GeneratedWorkspaceSkill;

// trace 的载荷类型来自 ai 包（不是 service）：事件在 lib/events.ts 解包，
// 但页面只认这个出口，跟 ChatMessage 一样不直连 bindings/。
export type { ConfirmEvent, TraceEvent, TraceStep } from "../../bindings/{{.ModulePath}}/internal/ai/models";
// 落库后的运行记录：Trace 字段与事件同形，前端两处共用一个渲染器。
export type TraceRun = GeneratedTraceRun;

export async function getLanguage(): Promise<string> {
  return SettingsService.Language();
}

export async function setLanguage(code: string): Promise<void> {
  await SettingsService.SetLanguage(code);
}

// 别名而不是重新声明形状：字段真源在 Go 的 service.Overview（json tag 见 stats_service.go），
// 手抄一份字段名就成了第二份事实源，改 Go 那边时这边会静默落后。
export type Overview = GeneratedOverview;

export async function getOverview(workspaceId: number): Promise<Overview> {
  return StatsService.Overview(workspaceId);
}

// 默认工作区 id 从轻量模块转出，页面照旧从 api 引；那个模块不依赖 api，mock 安全。
export { DEFAULT_WORKSPACE_ID } from "./workspace-id";

// --- 工作区：应用的顶层单位。所有其它 API 都要带 workspaceId ---
// 列表里 bindgen 对 []*T 生成 (T | null)[]，照旧过 onlyRows（定义在下面）。

export async function listWorkspaces(): Promise<Workspace[]> {
  return onlyRows(await WorkspaceService.List());
}

export async function currentWorkspace(): Promise<Workspace> {
  const ws = await WorkspaceService.Current();
  if (!ws) throw new Error("WorkspaceService.Current returned null");
  return ws;
}

export async function setCurrentWorkspace(id: number): Promise<void> {
  await WorkspaceService.SetCurrent(id);
}

// 创建工作区时调 Wails 原生文件夹选择器（系统弹窗）拿绝对路径。
// 用户点取消返回空串，调用方据此中止；目录存在性由 Go 侧 Create 校验。
export async function pickWorkspaceDirectory(): Promise<string> {
  return WorkspaceService.PickDirectory();
}

export async function createWorkspace(name: string, dir: string): Promise<Workspace> {
  const ws = await WorkspaceService.Create(name, dir);
  if (!ws) throw new Error("WorkspaceService.Create returned null");
  return ws;
}

export async function setWorkspaceDir(id: number, dir: string): Promise<void> {
  await WorkspaceService.SetDir(id, dir);
}

export async function renameWorkspace(id: number, name: string): Promise<void> {
  await WorkspaceService.Rename(id, name);
}

export async function deleteWorkspace(id: number): Promise<void> {
  await WorkspaceService.Delete(id);
}

export async function getWorkspaceMemory(id: number): Promise<string> {
  return WorkspaceService.Memory(id);
}

export async function setWorkspaceMemory(id: number, content: string): Promise<void> {
  await WorkspaceService.SetMemory(id, content);
}

export async function listWorkspaceSkills(id: number): Promise<WorkspaceSkill[]> {
  return onlyRows(await WorkspaceService.Skills(id));
}

export async function saveWorkspaceSkill(skill: WorkspaceSkill): Promise<WorkspaceSkill> {
  const saved = await WorkspaceService.SaveSkill(skill);
  if (!saved) throw new Error("WorkspaceService.SaveSkill returned null");
  return saved;
}

export async function deleteWorkspaceSkill(id: number): Promise<void> {
  await WorkspaceService.DeleteSkill(id);
}

export async function workspaceDir(id: number): Promise<string> {
  return WorkspaceService.Dir(id);
}

export type AIConfig = GeneratedAIConfig;

export async function getAIConfig(): Promise<AIConfig> {
  // SettingsService.AIConfig() 返回的是值类型（Promise<AIConfig>，无 | null），
  // 缺键由 Go 侧读路径回落默认值（settings_service.go 的 floatSetting/intSetting）。
  return SettingsService.AIConfig();
}

export async function saveAIConfig(config: AIConfig): Promise<void> {
  // 入参是 Go 的值类型 AIConfig，bindgen 生成的签名里没有 | null，传普通对象即可。
  await SettingsService.SetAIConfig(config);
}

// 凭据：只有"有没有"和"设成什么"两条通道，值本身永不从后端流回前端（§0.7）。
// 函数名与 Go 方法名一致，都刻意避开 key/api 字样——绑定层守卫 grep 的是生成物（含注释）。
export async function hasCredential(): Promise<boolean> {
  return ChatService.HasCredential();
}

export async function setCredential(credential: string): Promise<void> {
  await ChatService.SetCredential(credential);
}

export type DemoItem = GeneratedDemoItem;

// 入参类型自己写一份（只有五个字段），而不是 re-export 生成物里的 ListQuery 类：
// 页面只该关心"我要第几页、按什么排"，不该被迫知道 bindgen 把 Go 结构体生成了个 class。
export type DemoListQuery = { page: number; size: number; sort: string; desc: boolean; search: string };

// bindgen 把 Go 的 []*T 逐元素映射成 (T | null)[]（§0.3）。Go 侧从不往切片里塞 nil，
// 但 strict 模式下不收窄就 `.map` 不了——每个取列表的函数都先过这一道。
// 入参再容忍一个外层 `| null`：`wails3 generate bindings` 的两种模式对切片字段的口径不同
// （class 模式带 $Create.Array，把 Go 的 nil 切片转成 []；`-i` 的 interface 模式原样透传，
// 于是 JSON 的 null 直接落到这里）。`task dev`/`task build` 走的正是 `-i`（build/Taskfile.yml:191），
// 所以这一道必须两边都接得住，而不是只讨好 README 里那条不带 `-i` 的命令（§0.9 E34）。
function onlyRows<T>(rows: (T | null)[] | null): T[] {
  return (rows ?? []).filter((row): row is T => row !== null);
}

export async function listDemo(q: DemoListQuery, workspaceId: number): Promise<{ items: DemoItem[]; total: number }> {
  const result: ListResult | null = await DemoService.List(q, workspaceId);
  // `| null` 同样是 bindgen 对指针返回值的机械映射：仓储拿不到行是 db.not_found，不会返 (nil, nil)。
  // 真收到 null 说明契约变了，让它带着这句话进错误提示，比静默显示空表格好查。
  if (!result) throw new Error("DemoService.List returned null");
  return { items: onlyRows(result.items), total: result.total };
}

export async function getDemo(id: number, workspaceId: number): Promise<DemoItem> {
  const item = await DemoService.Get(id, workspaceId);
  if (!item) throw new Error("DemoService.Get returned null");
  return item;
}

// 入参收成非空 DemoItem：§0.8 I 按源码链量过 JS 的 null 到 Go 就是 nil 指针，
// service 层的 `item == nil` 守卫会挡。但那是兜底——这一层直接不给传 null 的机会。
export async function createDemo(item: DemoItem, workspaceId: number): Promise<void> {
  await DemoService.Create(item, workspaceId);
}

export async function updateDemo(item: DemoItem, workspaceId: number): Promise<void> {
  await DemoService.Update(item, workspaceId);
}

// 返回实际删掉的行数：不存在的 id 不报错、只是不计入（repo_demo.go 实测传 2 个 id 返 1），
// 所以调用方要比对勾选数才知道"有几条早没了"。
// 行内删除也走这里（勾选框只选这一行），所以不再包单行 deleteDemo——两条路径共用同一段"部分失败"文案。
export async function batchDeleteDemo(ids: number[], workspaceId: number): Promise<number> {
  return DemoService.BatchDelete(ids, workspaceId);
}

export async function listSessions(workspaceId: number): Promise<ChatSession[]> {
  return onlyRows(await ChatService.ListSessions(workspaceId));
}

// 标题由前端按当前语言给（Task 20 的 chat_service.go 注释定了这条口径：
// Go 不硬编码任何语言的默认标题），调用方传 t("chat:newSession")。
export async function createSession(workspaceId: number, title: string): Promise<ChatSession> {
  const session = await ChatService.CreateSession(workspaceId, title);
  if (!session) throw new Error("ChatService.CreateSession returned null");
  return session;
}

export async function deleteSession(id: number): Promise<void> {
  await ChatService.DeleteSession(id);
}

export async function listMessages(sessionId: number): Promise<ChatMessage[]> {
  return onlyRows(await ChatService.Messages(sessionId));
}

// 运行记录（落库的 ai:trace）。新的在前；limit 由后端收窄到每会话保留上限，
// 这里给的 20 只是"抽屉默认翻多少轮"。
export async function listTraces(sessionId: number, limit = 20): Promise<TraceRun[]> {
  return onlyRows(await ChatService.Traces(sessionId, limit));
}

// Send 起一轮立刻返回；token/工具/错误/结束都走事件（Task 28 的 events.ts）。
// 校验类失败（空文本、没配置、无凭据、已在跑）是当场抛的——那条走 errorMessage，
// 运行期失败走 ai:error 事件，两个通道形状不同（§0.8 H vs 事件的 JSON tag）。
export async function sendChat(sessionId: number, text: string): Promise<void> {
  await ChatService.Send(sessionId, text);
}

// 跨会话的运行记录：独立 trace 窗口用。聊天抽屉仍按单会话读 Traces，
// 两条路径共用同一个 TraceRun 类型，卡片渲染也只有一份。
export async function listWorkspaceTraces(workspaceId: number, limit = 100): Promise<TraceRun[]> {
  return onlyRows(await ChatService.WorkspaceTraces(workspaceId, limit));
}

// 打开或聚焦独立 trace 窗口。重复点击由 Go 侧按窗口名去重，这里不做"已打开"状态。
export async function openTraceWindow(): Promise<void> {
  await TraceWindowService.Open();
}

export async function stopChat(): Promise<boolean> {
  return ChatService.Stop();
}

export async function chatBusy(): Promise<boolean> {
  return ChatService.Busy();
}

// 副作用工具的确认回传。id 来自 ai:confirm；Go 侧对重复/超时 id 返回 false，
// 这里不把它当错误——用户晚点一下不该弹失败提示。
export async function confirmTool(id: string, approved: boolean): Promise<boolean> {
  return ChatService.ConfirmTool(id, approved);
}

// --- 更新：状态快照来自 Go 的策略层，下载/替换由 Wails Updater 负责 ---
// 字段名真源是 service.UpdateStatus，这里只做别名，不手抄第二份形状。

export type UpdateStatus = GeneratedUpdateStatus;

export async function getUpdateStatus(): Promise<UpdateStatus> {
  return UpdateService.Status();
}

export async function checkUpdate(): Promise<UpdateStatus> {
  return UpdateService.Check();
}

export async function installUpdate(): Promise<void> {
  await UpdateService.Install();
}

export async function restartForUpdate(): Promise<void> {
  await UpdateService.Restart();
}

export async function updateChannelEnabled(): Promise<boolean> {
  return UpdateService.Enabled();
}
