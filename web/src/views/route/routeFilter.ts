export type RouteStatusFilter = '' | 'enabled' | 'disabled';

export function routeStatusFilterKey(projectId: string): string {
  return `pomelo_orbit_route_status_filter:${projectId}`;
}

export function parseRouteStatusFilter(raw: string | null): RouteStatusFilter {
  if (raw === '' || raw === 'enabled' || raw === 'disabled') {
    return raw;
  }
  return 'enabled';
}
