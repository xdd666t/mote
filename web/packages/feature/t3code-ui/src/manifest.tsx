import React, { Suspense } from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { T3CodeIcon } from "./T3CodeIcon";
const LazyT3CodePage = React.lazy(() => import("./T3CodePage").then((m) => ({ default: m.T3CodePage })));

export const T3CODE_ROUTE_ID = "t3code";

export const t3codeFeatureManifest: FeatureManifest = {
  id: T3CODE_ROUTE_ID,
  order: 32,
  defaultPinned: false,
  route: {
    id: T3CODE_ROUTE_ID,
    label: "T3 Code",
    shortLabel: "T3 Code",
    description: "T3 Code Clerk 会话切号、Codex/Antigravity Provider 账号绑定、只读用量快照与隔离多开",
    phaseStatus: "live",
    keywords: ["t3", "t3code", "t3 code", "clerk", "provider"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <T3CodeIcon size={size} />,
  renderPage: () => <Suspense fallback={null}><LazyT3CodePage /></Suspense>,
};
