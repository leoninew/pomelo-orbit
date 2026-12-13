import { describe, expect, it } from 'vitest';
import { parseRouteStatusFilter, routeStatusFilterKey } from './routeFilter';

describe('routeFilter', () => {
  it('builds a project-scoped storage key', () => {
    expect(routeStatusFilterKey('project-1')).toBe('pomelo_orbit_route_status_filter:project-1');
  });

  it('defaults to enabled when uncached and preserves explicit all or status values', () => {
    expect(parseRouteStatusFilter(null)).toBe('enabled');
    expect(parseRouteStatusFilter('')).toBe('');
    expect(parseRouteStatusFilter('enabled')).toBe('enabled');
    expect(parseRouteStatusFilter('disabled')).toBe('disabled');
    expect(parseRouteStatusFilter('unknown')).toBe('enabled');
  });
});
