import React, { Suspense } from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { CodeBuddyIcon } from "./CodeBuddyIcon";
const LazyCodeBuddyPage = React.lazy(() => import("./CodeBuddyPage").then((m) => ({ default: m.CodeBuddyPage })));

export const CODEBUDDY_ROUTE_ID = "codebuddy";

export const codebuddyFeatureManifest: FeatureManifest = {
  id: CODEBUDDY_ROUTE_ID,
  order: 29,
  defaultPinned: false,
  route: {
    id: CODEBUDDY_ROUTE_ID,
    label: "CodeBuddy",
    shortLabel: "CodeBuddy",
    description: "CodeBuddy 国内版 (CN) / 国际版 (Global) 严格双区隔离、资源包积分监控、CN 每日签到与加密多开",
    phaseStatus: "live",
    keywords: ["codebuddy", "codebuddy cn", "tencent", "genie", "ide", "签到"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <CodeBuddyIcon size={size} />,
  renderPage: () => <Suspense fallback={null}><LazyCodeBuddyPage /></Suspense>,
};
