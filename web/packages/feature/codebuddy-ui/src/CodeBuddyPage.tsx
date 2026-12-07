import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const CodeBuddyPage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="codebuddy" />
  </AIStoreBoundary>
);
