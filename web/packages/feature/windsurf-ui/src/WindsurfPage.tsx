import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const WindsurfPage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="windsurf" />
  </AIStoreBoundary>
);
