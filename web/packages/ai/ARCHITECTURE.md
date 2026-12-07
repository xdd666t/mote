# Frontend AI Shared Layer (`web/packages/ai`)

## 核心设计原则：可组合积木 + 显式插件注册 + 零平台泄露

本目录提供与具体 AI 平台解耦的 3 个轻量共享包，严格执行单向 DAG 并受 `mote-cli arch check` 零平台泄露静态门禁物理约束：

```text
@mote/ai-sdk  (类型镜像 + AIPlatformClientPlugin 契约与注册表 + 作用域化 AIStore + 筛选/格式化/Hooks)
  └─► @mote/ai-usage  (PlatformUsageStrip + PlatformUsageView + 独立用量窗口 + 插件扩展 Tab 槽位)
        └─► @mote/ai-workbench  (Header/Filter/Batch/Grid/Panels/Dialogs + StandardPlatformWorkbench + AIRuntimeProvider)
```

## 平台前端自治规范

- 每个侧边栏 Tab 独占 1 个自治功能包：`web/packages/feature/ai-overview-ui` 与 16 大自治 AI 平台包 `web/packages/feature/<id>-ui`。
- 平台包通过 `AIPlatformClientPlugin<TPayload, TQuota, TSettings>` 声明图标、专属卡片、详情扩展、导入向导、自动守护与用量扩展 Tab（如平台专属积分账本等视图）。
- 平台包既可直接组合 `<StandardPlatformWorkbench platform="<id>" />`，也可完全放弃它并自由拼装 `@mote/ai-workbench` 中的细粒度积木。
- 新增 AI 平台时只需新建 `web/packages/feature/<id>-ui/`（附带真实 RTL `render()` + DOM 断言单测），在 `web/packages/desktop-app/src/featureRegistry.ts` 追加 1 行注册并登记至 `web/tsconfig.json`、`web/packages/desktop-app/package.json` 与 `arch` 门禁白名单（`vite.config.ts` 已自动扫描所有 `@mote/*` 工作区别名），`@mote/ai-*` 与 `ai-overview-ui` 0 行改动。
