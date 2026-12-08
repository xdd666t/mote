import React, { Suspense } from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { ZedIcon } from "./ZedIcon";
const LazyZedPage = React.lazy(() => import("./ZedPage").then((m) => ({ default: m.ZedPage })));

export const ZED_ROUTE_ID = "zed";

export const zedFeatureManifest: FeatureManifest = {
  id: ZED_ROUTE_ID,
  order: 27,
  defaultPinned: false,
  route: {
    id: ZED_ROUTE_ID,
    label: "Zed",
    shortLabel: "Zed",
    description: "Zed 原生 RSA 回环 OAuth 登录、Token Spend / Edit Predictions 监控与系统凭据无缝切号",
    phaseStatus: "live",
    keywords: ["zed", "editor", "ide", "edit predictions", "token spend"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <ZedIcon size={size} />,
  renderPage: () => <Suspense fallback={null}><LazyZedPage /></Suspense>,
};
