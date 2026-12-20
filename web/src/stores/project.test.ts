// @vitest-environment happy-dom
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { projectApi } from '@/api/project/project';
import { ACTIVE_PROJECT_ID_KEY, ACTIVE_PROJECT_SUMMARY_KEY } from '@/constants/project';
import { useProjectStore } from './project';

vi.mock('@/api/project/project', () => ({
  projectApi: {
    list: vi.fn(),
    deprecate: vi.fn(),
    restore: vi.fn(),
    delete: vi.fn(),
  },
}));

describe('project store', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    localStorage.clear();
    vi.mocked(projectApi.list).mockReset();
    vi.mocked(projectApi.deprecate).mockReset();
    vi.mocked(projectApi.restore).mockReset();
    vi.mocked(projectApi.delete).mockReset();
  });

  it('only exposes active projects for selection and replaces a deprecated selection', async () => {
    vi.mocked(projectApi.list).mockResolvedValue({
      items: [
        {
          id: 'deprecated-project',
          name: 'Deprecated Project',
          code: 'deprecated',
          is_active: false,
          created_at: '',
          updated_at: '',
        },
        {
          id: 'active-project',
          name: 'Active Project',
          code: 'active',
          is_active: true,
          created_at: '',
          updated_at: '',
        },
      ],
    });
    const store = useProjectStore();
    store.setActiveProject('deprecated-project');

    await store.fetchProjects();

    expect(store.activeProjects.map((project) => project.id)).toEqual(['active-project']);
    expect(store.activeProjectId).toBe('active-project');
    expect(store.activeProjectName).toBe('Active Project');
  });

  it('shows the selected project name immediately after a reload and refreshes it from the API', async () => {
    const firstProject = {
      id: 'first-project',
      name: 'First Project',
      code: 'first',
      is_active: true,
      created_at: '',
      updated_at: '',
    };
    const secondProject = {
      ...firstProject,
      id: 'second-project',
      name: 'Second Project',
      code: 'second',
    };
    vi.mocked(projectApi.list).mockResolvedValueOnce({ items: [firstProject, secondProject] });
    const store = useProjectStore();
    await store.fetchProjects();
    store.setActiveProject(secondProject.id);

    expect(JSON.parse(localStorage.getItem(ACTIVE_PROJECT_ID_KEY) || 'null')).toBe(
      secondProject.id
    );
    expect(JSON.parse(localStorage.getItem(ACTIVE_PROJECT_SUMMARY_KEY) || 'null')).toEqual({
      id: secondProject.id,
      name: secondProject.name,
    });

    setActivePinia(createPinia());
    const restored = useProjectStore();
    expect(restored.activeProject).toBeUndefined();
    expect(restored.activeProjectId).toBe(secondProject.id);
    expect(restored.activeProjectName).toBe('Second Project');

    vi.mocked(projectApi.list).mockResolvedValueOnce({
      items: [firstProject, { ...secondProject, name: 'Renamed Project' }],
    });
    await restored.fetchProjects();
    expect(restored.activeProjectName).toBe('Renamed Project');
    expect(JSON.parse(localStorage.getItem(ACTIVE_PROJECT_SUMMARY_KEY) || 'null')).toEqual({
      id: secondProject.id,
      name: 'Renamed Project',
    });
  });

  it('keeps the project label when initialization reselects the restored project', () => {
    localStorage.setItem(ACTIVE_PROJECT_ID_KEY, JSON.stringify('current-project'));
    localStorage.setItem(
      ACTIVE_PROJECT_SUMMARY_KEY,
      JSON.stringify({ id: 'current-project', name: 'Current Project' })
    );
    const store = useProjectStore();

    store.setActiveProject('current-project');

    expect(store.activeProjectName).toBe('Current Project');
    expect(projectApi.list).not.toHaveBeenCalled();

    store.setActiveProject('another-project');

    expect(store.activeProjectName).toBeNull();
    expect(localStorage.getItem(ACTIVE_PROJECT_SUMMARY_KEY)).toBeNull();
  });

  it('removes a deprecated project from selectable projects and switches away from it', async () => {
    const defaultProject = {
      id: 'default-project',
      name: 'Default Project',
      code: 'default',
      is_active: true,
      created_at: '',
      updated_at: '',
    };
    const targetProject = {
      ...defaultProject,
      id: 'target-project',
      name: 'Target Project',
      code: 'target',
    };
    vi.mocked(projectApi.deprecate).mockResolvedValueOnce();
    vi.mocked(projectApi.list).mockResolvedValueOnce({
      items: [defaultProject, { ...targetProject, is_active: false }],
    });
    const store = useProjectStore();
    store.setActiveProject(targetProject.id);

    await store.deprecateProject(targetProject.id);

    expect(projectApi.deprecate).toHaveBeenCalledWith(targetProject.id, {});
    expect(store.activeProjects.map((project) => project.id)).toEqual([defaultProject.id]);
    expect(store.activeProjectId).toBe(defaultProject.id);
    expect(store.activeProjectName).toBe(defaultProject.name);
  });

  it('restores a deprecated project into selectable projects', async () => {
    const defaultProject = {
      id: 'default-project',
      name: 'Default Project',
      code: 'default',
      is_active: true,
      created_at: '',
      updated_at: '',
    };
    const targetProject = {
      ...defaultProject,
      id: 'target-project',
      name: 'Target Project',
      code: 'target',
      is_active: false,
    };
    vi.mocked(projectApi.restore).mockResolvedValueOnce();
    vi.mocked(projectApi.list).mockResolvedValueOnce({
      items: [defaultProject, { ...targetProject, is_active: true }],
    });
    const store = useProjectStore();
    store.setActiveProject(defaultProject.id);

    await store.restoreProject(targetProject.id);

    expect(projectApi.restore).toHaveBeenCalledWith(targetProject.id, {});
    expect(store.activeProjects.map((project) => project.id)).toEqual([
      defaultProject.id,
      targetProject.id,
    ]);
    expect(store.activeProjectId).toBe(defaultProject.id);
  });

  it('deletes a deprecated project and refreshes the project list', async () => {
    const defaultProject = {
      id: 'default-project',
      name: 'Default Project',
      code: 'default',
      is_active: true,
      created_at: '',
      updated_at: '',
    };
    vi.mocked(projectApi.delete).mockResolvedValueOnce();
    vi.mocked(projectApi.list).mockResolvedValueOnce({
      items: [defaultProject],
    });
    const store = useProjectStore();
    store.setActiveProject(defaultProject.id);

    await store.deleteProject('deprecated-project');

    expect(projectApi.delete).toHaveBeenCalledWith('deprecated-project');
    expect(store.projects.map((project) => project.id)).toEqual([defaultProject.id]);
    expect(store.activeProjectId).toBe(defaultProject.id);
  });

  it('keeps deprecated projects in the list when the last active project is deprecated', async () => {
    const onlyProject = {
      id: 'only-project',
      name: 'Only Project',
      code: 'only',
      is_active: true,
      created_at: '',
      updated_at: '',
    };
    vi.mocked(projectApi.deprecate).mockResolvedValueOnce();
    vi.mocked(projectApi.list).mockResolvedValueOnce({
      items: [{ ...onlyProject, is_active: false }],
    });
    const store = useProjectStore();
    store.setActiveProject(onlyProject.id);

    await store.deprecateProject(onlyProject.id);

    expect(store.projects).toHaveLength(1);
    expect(store.projects[0]?.id).toBe('only-project');
    expect(store.projects[0]?.is_active).toBe(false);
    expect(store.activeProjects).toEqual([]);
    expect(store.activeProjectId).toBeNull();
    expect(store.activeProjectName).toBeNull();
    expect(localStorage.getItem(ACTIVE_PROJECT_ID_KEY)).toBeNull();
    expect(localStorage.getItem(ACTIVE_PROJECT_SUMMARY_KEY)).toBeNull();
  });

  it('discards stale fetchProjects responses when a newer fetch resolves first', async () => {
    let resolveFirst!: (value: { items: Array<Record<string, unknown>> }) => void;
    const firstPromise = new Promise<{ items: Array<Record<string, unknown>> }>((resolve) => {
      resolveFirst = resolve;
    });
    const secondProject = {
      id: 'fresh-project',
      name: 'Fresh Project',
      code: 'fresh',
      is_active: true,
      created_at: '',
      updated_at: '',
    };
    const staleProject = {
      id: 'stale-project',
      name: 'Stale Project',
      code: 'stale',
      is_active: true,
      created_at: '',
      updated_at: '',
    };
    vi.mocked(projectApi.list)
      .mockReturnValueOnce(firstPromise as never)
      .mockResolvedValueOnce({ items: [secondProject] });

    const store = useProjectStore();
    const firstCall = store.fetchProjects();
    const secondCall = store.fetchProjects();
    await secondCall;

    resolveFirst({ items: [staleProject] });
    await firstCall;

    expect(store.projects.map((project) => project.id)).toEqual(['fresh-project']);
    expect(store.activeProjectId).toBe('fresh-project');
  });

  it('caches ensureProjectsLoaded per user, deduplicates concurrent calls, and resets on clearProjects', async () => {
    const project = {
      id: 'p-1',
      name: 'Project One',
      code: 'p1',
      is_active: true,
      created_at: '',
      updated_at: '',
    };
    let resolveList!: (value: { items: Array<typeof project> }) => void;
    vi.mocked(projectApi.list).mockReturnValueOnce(
      new Promise<{ items: Array<typeof project> }>((resolve) => {
        resolveList = resolve;
      }) as never
    );

    const store = useProjectStore();
    const first = store.ensureProjectsLoaded('user-1');
    const second = store.ensureProjectsLoaded('user-1');
    expect(projectApi.list).toHaveBeenCalledTimes(1);

    resolveList({ items: [project] });
    await Promise.all([first, second]);

    await store.ensureProjectsLoaded('user-1');
    expect(projectApi.list).toHaveBeenCalledTimes(1);

    store.clearProjects();
    expect(store.projects).toEqual([]);
    expect(store.activeProjectId).toBeNull();

    vi.mocked(projectApi.list).mockResolvedValueOnce({ items: [project] });
    await store.ensureProjectsLoaded('user-1');
    expect(projectApi.list).toHaveBeenCalledTimes(2);
  });

  it('does not cache ensureProjectsLoaded when clearProjects runs while in flight', async () => {
    const project = {
      id: 'p-1',
      name: 'Project One',
      code: 'p1',
      is_active: true,
      created_at: '',
      updated_at: '',
    };
    let resolveList!: (value: { items: Array<typeof project> }) => void;
    vi.mocked(projectApi.list).mockReturnValueOnce(
      new Promise<{ items: Array<typeof project> }>((resolve) => {
        resolveList = resolve;
      }) as never
    );

    const store = useProjectStore();
    const inflight = store.ensureProjectsLoaded('user-1');
    store.clearProjects();
    resolveList({ items: [project] });
    await inflight;

    vi.mocked(projectApi.list).mockResolvedValueOnce({ items: [project] });
    await store.ensureProjectsLoaded('user-1');
    expect(projectApi.list).toHaveBeenCalledTimes(2);
  });
});
