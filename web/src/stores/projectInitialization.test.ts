import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { projectInitializationApi } from '@/api/project/initialization';
import { useProjectInitializationStore } from './projectInitialization';

vi.mock('@/api/project/initialization', () => ({
  projectInitializationApi: {
    getStatus: vi.fn(),
    saveEnvironment: vi.fn(),
    prepareSSHEnvironment: vi.fn(),
    probeEnvironment: vi.fn(),
    createGateway: vi.fn(),
  },
}));

const baseStatus = {
  status: 'needs_environment',
  defaults: { local_workspace_root: '~/.pomelo-orbit' },
};

describe('projectInitialization store', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.mocked(projectInitializationApi.getStatus).mockReset();
    vi.mocked(projectInitializationApi.saveEnvironment).mockReset();
    vi.mocked(projectInitializationApi.getStatus).mockResolvedValue(baseStatus as never);
  });

  it('reuses a cached status instead of fetching again', async () => {
    const store = useProjectInitializationStore();
    await store.fetchStatus('project-1');
    await store.ensureStatus('project-1');
    expect(projectInitializationApi.getStatus).toHaveBeenCalledTimes(1);
  });

  it('updates cached status on saveEnvironment and resets cache on clear()', async () => {
    vi.mocked(projectInitializationApi.saveEnvironment).mockResolvedValueOnce({
      status: 'needs_gateway',
    } as never);

    const store = useProjectInitializationStore();
    await store.fetchStatus('project-1');
    expect(store.statusFor('project-1')?.status).toBe('needs_environment');

    await store.saveEnvironment('project-1', { target_type: 'local' } as never);
    expect(store.statusFor('project-1')?.status).toBe('needs_gateway');

    store.clear();
    expect(store.statusFor('project-1')).toBeUndefined();
  });
});
