import { createPlatformFeatureManifest } from "@mote/aihub-workbench";
import { CodexPage } from "./CodexPage";

export const CODEX_ROUTE_ID = "codex";

export const codexFeatureManifest = createPlatformFeatureManifest({
  platform: "codex",
  order: 12,
  defaultPinned: true,
  description: "ChatGPT OAuth 与 API Key 5h / 7d 实时配额推算、WSL 同步与账号级代理隔离",
  keywords: ["chatgpt", "openai", "oauth", "apikey", "wsl"],
  renderPage: () => <CodexPage />,
});
