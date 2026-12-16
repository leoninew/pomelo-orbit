import type { ZoneResp } from '@/gen/proto/orbit/v1/dns/dns';

export function dnsZoneIdKey(projectId: string): string {
  return `pomelo_orbit_dns_zone_id:${projectId}`;
}

export function resolveDNSZoneId(
  zones: readonly Pick<ZoneResp, 'id'>[],
  currentZoneId: string,
  cachedZoneId: string | null
): string {
  if (zones.length === 0) {
    return '';
  }
  if (currentZoneId && zones.some((zone) => zone.id === currentZoneId)) {
    return currentZoneId;
  }
  if (cachedZoneId && zones.some((zone) => zone.id === cachedZoneId)) {
    return cachedZoneId;
  }
  return zones[0].id;
}
