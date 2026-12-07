import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const GeminiDesktopPage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="geminidesktop" />
  </AIStoreBoundary>
);
