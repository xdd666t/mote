import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const CopilotPage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="copilot" />
  </AIStoreBoundary>
);
