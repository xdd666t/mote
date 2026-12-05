import React from "react";
import { LayoutGrid, Layers, Settings } from "lucide-react";
import {
  getRegisteredFeatureManifest,
  MainRouteIds,
  type MainRouteId,
} from "@mote/core-navigation";

export const RouteGlyph: React.FC<{
  readonly routeId: MainRouteId;
  readonly size?: number;
  readonly strokeWidth?: number;
}> = ({ routeId, size = 18, strokeWidth = 1.75 }) => {
  const manifest = getRegisteredFeatureManifest(routeId);
  if (manifest) {
    const Icon = manifest.icon;
    return <Icon size={size} strokeWidth={strokeWidth} />;
  }
  if (routeId === MainRouteIds.toolbox) {
    return <LayoutGrid size={size} strokeWidth={strokeWidth} />;
  }
  if (routeId === MainRouteIds.settings) {
    return <Settings size={size} strokeWidth={strokeWidth} />;
  }
  return <Layers size={size} strokeWidth={strokeWidth} />;
};
