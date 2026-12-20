// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { RouteLocationNormalizedGeneric } from 'vue-router';

const { mockAuthStore, mockProjectStore, mockToastError } = vi.hoisted(() => ({
  mockAuthStore: {
    isAuthenticated: true,
    user: { id: 'user-1' } as { id: string } | null,
    syncToken: vi.fn(),
    fetchUser: vi.fn(),
    hasPermission: vi.fn(() => true),
  },
  mockProjectStore: {
    activeProjectId: 'proj-1' as string | null,
    activeProjects: [] as Array<{ id: string; is_active: boolean }>,
    ensureProjectsLoaded: vi.fn(),
    setActiveProject: vi.fn(),
  },
  mockToastError: vi.fn(),
}));

vi.mock('@/stores/auth', () => ({ useAuthStore: () => mockAuthStore }));
vi.mock('@/stores/project', () => ({ useProjectStore: () => mockProjectStore }));
vi.mock('@/composables/useToast', () => ({ useToast: () => ({ error: mockToastError }) }));
vi.mock('@/views/home/Home.vue', () => ({ default: {} }));
vi.mock('@/views/project/ProjectPage.vue', () => ({ default: {} }));
vi.mock('@/views/repository/RepositoryPage.vue', () => ({ default: {} }));
vi.mock('@/views/repository/RepositoryDetail.vue', () => ({ default: {} }));

import router from './index';

describe('domain routes', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockAuthStore.isAuthenticated = true;
    mockAuthStore.user = { id: 'user-1' };
    mockAuthStore.hasPermission.mockReturnValue(true);
    mockProjectStore.activeProjectId = 'proj-1';
    mockProjectStore.activeProjects = [
      { id: 'proj-1', is_active: true },
      { id: 'proj-2', is_active: true },
    ];
    mockProjectStore.ensureProjectsLoaded.mockResolvedValue(mockProjectStore.activeProjects);
    mockProjectStore.setActiveProject.mockImplementation((id: string) => {
      mockProjectStore.activeProjectId = id;
    });
  });

  it.each([
    ['/p/proj-1', 'Home'],
    ['/p/proj-1/pipeline', 'Pipelines'],
    ['/p/proj-1/pipeline/snapshot/snap-1', 'PipelineSnapshotDetail'],
    ['/p/proj-1/pipeline/pipe-1', 'PipelineDetail'],
    ['/p/proj-1/pipeline-run/42', 'PipelineRunDetail'],
    ['/p/proj-1/artifact', 'Artifacts'],
    ['/p/proj-1/artifact/42', 'ArtifactDetail'],
    ['/p/proj-1/application/42', 'ApplicationDetail'],
    ['/p/proj-1/gateway', 'Gateway'],
    ['/p/proj-1/routes', 'Route'],
    ['/p/proj-1/route/traefik', 'TraefikRoutes'],
    ['/p/proj-1/route/42', 'RouteDetail'],
    ['/p/proj-1/environment', 'Environment'],
    ['/project/abc/initialization', 'ProjectInitialization'],
  ])('resolves %s to %s', (path, name) => {
    expect(router.resolve(path).name).toBe(name);
  });

  it('does not keep unprefixed project routes registered', () => {
    const paths = new Set(router.getRoutes().map((route) => route.path));
    expect(paths.has('/gateway')).toBe(false);
    expect(paths.has('/repository')).toBe(false);
    expect(paths.has('/environment')).toBe(false);
  });

  it('passes only id prop to ArtifactRegistryDetail and CredentialDetail', () => {
    const registryRoute = router.resolve('/p/proj-1/artifact-registry/reg-1');
    const credentialRoute = router.resolve('/p/proj-1/repository-credential/cred-1');
    const registryProps = registryRoute.matched.at(-1)?.props?.default;
    const credentialProps = credentialRoute.matched.at(-1)?.props?.default;
    expect(
      typeof registryProps === 'function'
        ? registryProps(registryRoute as unknown as RouteLocationNormalizedGeneric)
        : null
    ).toEqual({
      id: 'reg-1',
    });
    expect(
      typeof credentialProps === 'function'
        ? credentialProps(credentialRoute as unknown as RouteLocationNormalizedGeneric)
        : null
    ).toEqual({
      id: 'cred-1',
    });
  });

  it('selects the matching sidebar entry for each route list', () => {
    expect(router.resolve('/p/proj-1/artifact').meta.menuKey).toBe('artifacts');
    expect(router.resolve('/p/proj-1/artifact/42').meta.menuKey).toBe('artifacts');
    expect(router.resolve('/p/proj-1/routes').meta.menuKey).toBe('route');
    expect(router.resolve('/p/proj-1/route/traefik').meta.menuKey).toBe('traefikroutes');
  });

  it('redirects / to the active project root and falls back to /projects when no active projects exist', async () => {
    await router.push('/');
    expect(mockProjectStore.ensureProjectsLoaded).toHaveBeenCalledWith('user-1');
    expect(router.currentRoute.value.fullPath).toBe('/p/proj-1');

    mockProjectStore.activeProjectId = null;
    mockProjectStore.activeProjects = [];
    await router.push('/');
    expect(router.currentRoute.value.name).toBe('Projects');
  });

  it('syncs activeProjectId from a valid URL and falls back without entity id when invalid or deprecated', async () => {
    await router.push('/p/proj-2/repository');
    expect(router.currentRoute.value.fullPath).toBe('/p/proj-2/repository');
    expect(mockProjectStore.setActiveProject).toHaveBeenCalledWith('proj-2');

    await router.push('/p/deprecated-proj/repository/repo-9');
    expect(router.currentRoute.value.fullPath).toBe('/p/proj-2/repository');
  });
});
