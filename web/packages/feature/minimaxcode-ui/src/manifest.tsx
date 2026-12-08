import React, { Suspense } from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { MinimaxCodeIcon } from "./MinimaxCodeIcon";
const LazyMinimaxCodePage = React.lazy(() => import("./MinimaxCodePage").then((m) => ({ default: m.MinimaxCodePage })));

export const MINIMAXCODE_ROUTE_ID = "minimaxcode";

export const minimaxcodeFeatureManifest: FeatureManifest = {
  id: MINIMAXCODE_ROUTE_ID,
  order: 31,
  defaultPinned: false,
  route: {
    id: MINIMAXCODE_ROUTE_ID,
    label: "MiniMax Code",
    shortLabel: "MiniMax",
    description: "MiniMax Code 国内 (CN) / 国际 (EN) PKCE 设备码登录、套餐积分监控、每日签到与隔离多开",
    phaseStatus: "live",
    keywords: ["minimax", "minimaxcode", "minimax code", "mcode", "海螺", "签到"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <MinimaxCodeIcon size={size} />,
  renderPage: () => <Suspense fallback={null}><LazyMinimaxCodePage /></Suspense>,
};
