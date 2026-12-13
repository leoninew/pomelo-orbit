import { describe, expect, it } from 'vitest';
import {
  canCleanOrphanStatusCheckItem,
  canSyncStatusCheckItem,
  routeProtocolBadgeTone,
  routeRuntimeStatusTone,
} from './routeStatusCheck';
import type { RouteStatusCheckItemResp } from '@/gen/proto/orbit/v1/route/route';

function item(overrides: Partial<RouteStatusCheckItemResp> = {}): RouteStatusCheckItemResp {
  return {
    route_id: 'route-1',
    route_name: 'api',
    protocol: 'http',
    recorded_enabled: true,
    sync_status: 'synced',
    runtime_status: 'consistent',
    expected_rule: '[http] Host(`api.example.com`) -> http://127.0.0.1:8080',
    observed_rule: '[http] Host(`api.example.com`) -> http://127.0.0.1:8080',
    differences: [],
    ...overrides,
  };
}

describe('routeStatusCheck helpers', () => {
  it('identifies syncable rows and cleanable orphan rows', () => {
    expect(canSyncStatusCheckItem(item({ runtime_status: 'not_effective' }))).toBe(true);
    expect(canSyncStatusCheckItem(item({ runtime_status: 'drifted' }))).toBe(true);
    expect(canSyncStatusCheckItem(item({ route_id: '', runtime_status: 'orphan' }))).toBe(false);
    expect(canSyncStatusCheckItem(item({ runtime_status: 'invalid_config' }))).toBe(false);

    expect(
      canCleanOrphanStatusCheckItem(
        item({ route_id: '', route_name: 'stale-route', runtime_status: 'orphan' })
      )
    ).toBe(true);
    expect(
      canCleanOrphanStatusCheckItem(
        item({ route_id: '', route_name: '', runtime_status: 'orphan' })
      )
    ).toBe(false);
    expect(canCleanOrphanStatusCheckItem(item({ runtime_status: 'drifted' }))).toBe(false);
  });

  it('maps runtime status and protocol to badge tones', () => {
    expect(routeRuntimeStatusTone('consistent')).toBe('success');
    expect(routeRuntimeStatusTone('not_effective')).toBe('warning');
    expect(routeRuntimeStatusTone('drifted')).toBe('warning');
    expect(routeRuntimeStatusTone('orphan')).toBe('error');
    expect(routeRuntimeStatusTone('invalid_config')).toBe('error');

    expect(routeProtocolBadgeTone('https')).toBe('info');
    expect(routeProtocolBadgeTone('tcp')).toBe('warning');
    expect(routeProtocolBadgeTone('http')).toBe('default');
  });
});
