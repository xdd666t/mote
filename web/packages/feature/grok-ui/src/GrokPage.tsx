import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const GrokPage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="grok" />
  </AIStoreBoundary>
);
