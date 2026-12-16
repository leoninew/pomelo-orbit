import { describe, expect, it } from 'vitest';
import { dnsZoneIdKey, resolveDNSZoneId } from './dnsZone';

describe('dnsZone', () => {
  it('builds a project-scoped storage key', () => {
    expect(dnsZoneIdKey('project-1')).toBe('pomelo_orbit_dns_zone_id:project-1');
  });

  it('prefers current zone, then cached zone, then falls back to the first zone', () => {
    const zones = [{ id: 'zone-1' }, { id: 'zone-2' }];

    expect(resolveDNSZoneId(zones, 'zone-2', 'zone-1')).toBe('zone-2');
    expect(resolveDNSZoneId(zones, '', 'zone-2')).toBe('zone-2');
    expect(resolveDNSZoneId(zones, 'stale', 'zone-2')).toBe('zone-2');
    expect(resolveDNSZoneId(zones, '', 'missing')).toBe('zone-1');
    expect(resolveDNSZoneId(zones, '', null)).toBe('zone-1');
    expect(resolveDNSZoneId([], 'zone-1', 'zone-2')).toBe('');
  });
});
