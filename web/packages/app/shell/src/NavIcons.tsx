import React from "react";
import {
  Cpu,
  FileText,
  Film,
  Image as ImageIcon,
  LayoutGrid,
  Settings,
  Sparkles,
  Terminal,
} from "lucide-react";
import type { MainRouteId } from "@mote/core-navigation";

export const RouteGlyph: React.FC<{
  readonly routeId: MainRouteId;
  readonly size?: number;
  readonly strokeWidth?: number;
}> = ({ routeId, size = 18, strokeWidth = 1.75 }) => {
  switch (routeId) {
    case "aihub":
      return <Sparkles size={size} strokeWidth={strokeWidth} />;
    case "vision":
      return <ImageIcon size={size} strokeWidth={strokeWidth} />;
    case "doc":
      return <FileText size={size} strokeWidth={strokeWidth} />;
    case "media":
      return <Film size={size} strokeWidth={strokeWidth} />;
    case "sysgeek":
      return <Terminal size={size} strokeWidth={strokeWidth} />;
    case "engines":
      return <Cpu size={size} strokeWidth={strokeWidth} />;
    case "toolbox":
      return <LayoutGrid size={size} strokeWidth={strokeWidth} />;
    case "settings":
      return <Settings size={size} strokeWidth={strokeWidth} />;
  }
};
