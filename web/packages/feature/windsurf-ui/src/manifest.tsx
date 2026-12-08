import React, { Suspense } from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { WindsurfIcon } from "./WindsurfIcon";
const LazyWindsurfPage = React.lazy(() => import("./WindsurfPage").then((m) => ({ default: m.WindsurfPage })));

export const WINDSURF_ROUTE_ID = "windsurf";

export const windsurfFeatureManifest: FeatureManifest = {
  id: WINDSURF_ROUTE_ID,
  order: 26,
  defaultPinned: false,
  route: {
    id: WINDSURF_ROUTE_ID,
    label: "Windsurf",
    shortLabel: "Windsurf",
    description: "Windsurf Devin Auth & Firebase 双体系账号切换、Prompt/Add-on 积分监控与多开隔离",
    phaseStatus: "live",
    keywords: ["windsurf", "codeium", "devin", "cascade", "ide"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <WindsurfIcon size={size} />,
  renderPage: () => <Suspense fallback={null}><LazyWindsurfPage /></Suspense>,
};
