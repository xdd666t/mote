import {
  registerFeatureManifests,
  unregisterFeatureManifests,
  type FeatureManifest,
} from "@mote/core-navigation";
import { BoundlessWorkshopHost } from "./BoundlessWorkshopHost";
import {
  buildBoundlessFeatureManifest,
  type BoundlessStatusSnapshot,
} from "./fusionBridge";

const activeBoundlessRouteIds = new Set<string>();

/**
 * 将无界模块最新状态快照幂等同步到 Mote 导航注册表：
 * - 已挂载且运行中：注册/更新启用中的工坊节点
 * - 卸载或禁用：立即从导航注册表移除，并在卸载时彻底清理侧栏固定与嗅探规则
 */
export function syncBoundlessSnapshotToRegistry(snapshot: BoundlessStatusSnapshot): void {
  const manifest = snapshot.manifest;
  const shouldExpose =
    snapshot.installed &&
    snapshot.running &&
    Boolean(snapshot.endpointUrl) &&
    Boolean(manifest?.workshops?.length);

  if (!shouldExpose || !manifest) {
    const prevIds = Array.from(activeBoundlessRouteIds);
    activeBoundlessRouteIds.clear();
    if (prevIds.length > 0) {
      unregisterFeatureManifests(prevIds, { purgePinned: !snapshot.installed });
    }
    return;
  }

  const enabledSet =
    snapshot.enabledWorkshops.length > 0 ? new Set(snapshot.enabledWorkshops) : null;
  const nextWorkshops = manifest.workshops.filter((ws) => !enabledSet || enabledSet.has(ws.id));
  const nextIds = new Set(nextWorkshops.map((ws) => ws.id));

  const removedIds: string[] = [];
  for (const id of activeBoundlessRouteIds) {
    if (!nextIds.has(id)) {
      removedIds.push(id);
      activeBoundlessRouteIds.delete(id);
    }
  }
  if (removedIds.length > 0) {
    unregisterFeatureManifests(removedIds, { purgePinned: true });
  }

  const endpointUrl = snapshot.endpointUrl;
  const sessionToken = snapshot.sessionToken;
  const nativeBackend = snapshot.nativeBackend;

  const featureManifests: FeatureManifest[] = nextWorkshops.map((ws) => {
    activeBoundlessRouteIds.add(ws.id);
    return buildBoundlessFeatureManifest(ws, {
      nativeBackend,
      renderPage: () => (
        <BoundlessWorkshopHost
          workshop={ws}
          endpointUrl={endpointUrl}
          sessionToken={sessionToken}
          nativeBackend={nativeBackend}
        />
      ),
    });
  });

  if (featureManifests.length > 0) {
    registerFeatureManifests(featureManifests);
  }
}

export function clearBoundlessRegisteredRoutes(purgePinned = false): void {
  const prevIds = Array.from(activeBoundlessRouteIds);
  activeBoundlessRouteIds.clear();
  if (prevIds.length > 0) {
    unregisterFeatureManifests(prevIds, { purgePinned });
  }
}
