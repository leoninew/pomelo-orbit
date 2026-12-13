import type { BadgeTone } from '@/components/ui/AppBadge.vue';
import type { RouteStatusCheckItemResp } from '@/gen/proto/orbit/v1/route/route';

export interface RouteStatusSyncTarget {
  routeId?: string;
  orphanRouteName?: string;
}

export function canSyncStatusCheckItem(item: RouteStatusCheckItemResp): boolean {
  return (
    (item.runtime_status === 'not_effective' || item.runtime_status === 'drifted') &&
    Boolean(item.route_id)
  );
}

export function canCleanOrphanStatusCheckItem(item: RouteStatusCheckItemResp): boolean {
  return item.runtime_status === 'orphan' && Boolean(item.route_name);
}

export function routeRuntimeStatusTone(status: string): BadgeTone {
  switch (status) {
    case 'consistent':
      return 'success';
    case 'not_effective':
    case 'drifted':
      return 'warning';
    case 'orphan':
    case 'invalid_config':
      return 'error';
    default:
      return 'default';
  }
}

export function routeProtocolBadgeTone(protocol: string): BadgeTone {
  switch (protocol.toLowerCase()) {
    case 'https':
      return 'info';
    case 'tcp':
      return 'warning';
    default:
      return 'default';
  }
}
