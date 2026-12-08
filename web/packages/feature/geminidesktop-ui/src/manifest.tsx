import React, { Suspense } from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { GeminiDesktopIcon } from "./GeminiDesktopIcon";
const LazyGeminiDesktopPage = React.lazy(() => import("./GeminiDesktopPage").then((m) => ({ default: m.GeminiDesktopPage })));

export const GEMINIDESKTOP_ROUTE_ID = "geminidesktop";

export const geminidesktopFeatureManifest: FeatureManifest = {
  id: GEMINIDESKTOP_ROUTE_ID,
  order: 33,
  defaultPinned: false,
  route: {
    id: GEMINIDESKTOP_ROUTE_ID,
    label: "Gemini Desktop",
    shortLabel: "Gemini",
    description: "Gemini Desktop macOS 原生加密容器切号与跨平台 RobinService 5h/周限/AI Credits 实时额度监控",
    phaseStatus: "live",
    keywords: ["gemini", "gemini desktop", "geminidesktop", "robin", "google", "macos"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <GeminiDesktopIcon size={size} />,
  renderPage: () => <Suspense fallback={null}><LazyGeminiDesktopPage /></Suspense>,
};
