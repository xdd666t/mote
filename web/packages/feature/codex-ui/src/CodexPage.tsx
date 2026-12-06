import React from "react";
import { AIStoreBoundary, StandardPlatformWorkbench } from "@mote/ai-workbench";

export const CodexPage: React.FC = () => (
  <AIStoreBoundary>
    <StandardPlatformWorkbench platform="codex" />
  </AIStoreBoundary>
);
