import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const CursorPage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="cursor" />
  </AIStoreBoundary>
);
