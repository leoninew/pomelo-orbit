import type { ProjectResp } from '@/gen/proto/orbit/v1/project/project';

export const PROJECT_STATUS_FILTER_KEY = 'pomelo_orbit_project_status_filter';

export type ProjectStatusFilter = '' | 'active' | 'deprecated';

export function parseProjectStatusFilter(raw: string | null): ProjectStatusFilter {
  if (raw === '' || raw === 'active' || raw === 'deprecated') {
    return raw;
  }
  return 'active';
}

export function filterProjects(
  projects: ProjectResp[],
  statusFilter: ProjectStatusFilter,
  keyword: string
): ProjectResp[] {
  const normalized = keyword.trim().toLowerCase();
  return projects.filter((project) => {
    if (statusFilter === 'active' && !project.is_active) {
      return false;
    }
    if (statusFilter === 'deprecated' && project.is_active) {
      return false;
    }
    if (!normalized) {
      return true;
    }
    return (
      project.name.toLowerCase().includes(normalized) ||
      project.code.toLowerCase().includes(normalized)
    );
  });
}
