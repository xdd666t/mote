import React, { Suspense } from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { CodexIcon } from "./CodexIcon";
const LazyCodexPage = React.lazy(() => import("./CodexPage").then((m) => ({ default: m.CodexPage })));

export const CODEX_ROUTE_ID = "codex";

export const codexFeatureManifest: FeatureManifest = {
  id: CODEX_ROUTE_ID,
  order: 12,
  defaultPinned: true,
  route: {
    id: CODEX_ROUTE_ID,
    label: "Codex",
    shortLabel: "Codex",
    description: "ChatGPT OAuth 与 API Key 5h / 7d 实时配额推算、WSL 同步与账号级代理隔离",
    phaseStatus: "live",
    keywords: ["codex", "chatgpt", "openai", "oauth", "apikey", "wsl"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <CodexIcon size={size} />,
  renderPage: () => <Suspense fallback={null}><LazyCodexPage /></Suspense>,
};
