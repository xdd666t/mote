import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const WorkBuddyPage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="workbuddy" />
  </AIStoreBoundary>
);
