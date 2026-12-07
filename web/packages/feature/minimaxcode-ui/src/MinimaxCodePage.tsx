import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const MinimaxCodePage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="minimaxcode" />
  </AIStoreBoundary>
);
