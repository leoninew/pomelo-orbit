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

  it('keeps loading true until all overlapping project fetches settle', async () => {
    let resolveFirst!: (value: unknown) => void;
    let resolveSecond!: (value: unknown) => void;
    vi.mocked(projectInitializationApi.getStatus)
      .mockReturnValueOnce(new Promise((resolve) => (resolveFirst = resolve)) as never)
      .mockReturnValueOnce(new Promise((resolve) => (resolveSecond = resolve)) as never);

    const store = useProjectInitializationStore();
    const first = store.fetchStatus('project-1');
    const second = store.fetchStatus('project-2');
    expect(store.loading).toBe(true);

    resolveFirst({ status: 'needs_environment' });
    await first;
    expect(store.loading).toBe(true);

    resolveSecond({ status: 'needs_gateway' });
    await second;
    expect(store.loading).toBe(false);
    expect(store.statusFor('project-1')?.status).toBe('needs_environment');
    expect(store.statusFor('project-2')?.status).toBe('needs_gateway');
  });

  it('prevents an in-flight fetchStatus from repopulating cache after clear()', async () => {
    let resolveFetch!: (value: unknown) => void;
    vi.mocked(projectInitializationApi.getStatus).mockReturnValueOnce(
      new Promise((resolve) => (resolveFetch = resolve)) as never
    );

    const store = useProjectInitializationStore();
    const pending = store.fetchStatus('project-1');
    store.clear();

    resolveFetch({ status: 'needs_gateway' });
    await pending;

    expect(store.statusFor('project-1')).toBeUndefined();
  });

  it('prevents a stale fetchStatus from overwriting a newer saveEnvironment result', async () => {
    let resolveFetch!: (value: unknown) => void;
    vi.mocked(projectInitializationApi.getStatus).mockReturnValueOnce(
      new Promise((resolve) => (resolveFetch = resolve)) as never
    );
    vi.mocked(projectInitializationApi.saveEnvironment).mockResolvedValueOnce({
      status: 'needs_gateway',
    } as never);

    const store = useProjectInitializationStore();
    const staleFetch = store.fetchStatus('project-1');
    await store.saveEnvironment('project-1', { target_type: 'local' } as never);

    resolveFetch({ status: 'needs_environment' });
    await staleFetch;

    expect(store.statusFor('project-1')?.status).toBe('needs_gateway');
  });
});
