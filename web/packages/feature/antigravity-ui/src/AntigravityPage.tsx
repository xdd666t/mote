import React from "react";
import { StandardPlatformWorkbench } from "@mote/ai-workbench";
import { AntigravityCliBanner } from "./AntigravityCliBanner";

export const AntigravityPage: React.FC = () => (
  <StandardPlatformWorkbench platform="antigravity" aboveGrid={<AntigravityCliBanner />} />
);
