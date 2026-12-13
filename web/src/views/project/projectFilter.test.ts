import { describe, expect, it } from 'vitest';
import type { ProjectResp } from '@/gen/proto/orbit/v1/project/project';
import { filterProjects, parseProjectStatusFilter } from './projectFilter';

function project(overrides: Partial<ProjectResp> = {}): ProjectResp {
  return {
    id: 'project-1',
    name: 'Alpha',
    code: 'alpha',
    is_active: true,
    created_at: '2026-12-13T00:00:00Z',
    updated_at: '2026-12-13T00:00:00Z',
    ...overrides,
  };
}

describe('projectFilter', () => {
  it('defaults to active when uncached and preserves explicit all or status values', () => {
    expect(parseProjectStatusFilter(null)).toBe('active');
    expect(parseProjectStatusFilter('')).toBe('');
    expect(parseProjectStatusFilter('active')).toBe('active');
    expect(parseProjectStatusFilter('deprecated')).toBe('deprecated');
    expect(parseProjectStatusFilter('unknown')).toBe('active');
  });

  it('filters projects by active status, deprecated status, all, and keyword', () => {
    const items = [
      project({ id: 'p-1', name: 'Orbit Core', code: 'orbit-core', is_active: true }),
      project({ id: 'p-2', name: 'Orbit Legacy', code: 'orbit-legacy', is_active: false }),
      project({ id: 'p-3', name: 'Other App', code: 'other', is_active: true }),
    ];

    expect(filterProjects(items, 'active', '').map((item) => item.id)).toEqual(['p-1', 'p-3']);
    expect(filterProjects(items, 'deprecated', '').map((item) => item.id)).toEqual(['p-2']);
    expect(filterProjects(items, '', '').map((item) => item.id)).toEqual(['p-1', 'p-2', 'p-3']);
    expect(filterProjects(items, 'active', 'orbit').map((item) => item.id)).toEqual(['p-1']);
    expect(filterProjects(items, 'deprecated', 'legacy').map((item) => item.id)).toEqual(['p-2']);
  });
});
