import React, { Suspense } from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { GrokIcon } from "./GrokIcon";
const LazyGrokPage = React.lazy(() => import("./GrokPage").then((m) => ({ default: m.GrokPage })));

export const GROK_ROUTE_ID = "grok";

export const grokFeatureManifest: FeatureManifest = {
  id: GROK_ROUTE_ID,
  order: 28,
  defaultPinned: false,
  route: {
    id: GROK_ROUTE_ID,
    label: "Grok CLI",
    shortLabel: "Grok",
    description: "Grok CLI xAI OIDC 设备码登录、API Key / 第三方模型配置、账单额度与 GROK_HOME 多开",
    phaseStatus: "live",
    keywords: ["grok", "xai", "cli", "supergrok", "api key"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <GrokIcon size={size} />,
  renderPage: () => <Suspense fallback={null}><LazyGrokPage /></Suspense>,
};
