// @vitest-environment happy-dom
import { effectScope } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { serviceApi } from '@/api/service/service';
import type { ServicePaginatedResp, ServiceResp } from '@/gen/proto/orbit/v1/service/service';
import { useRouteTargetServices } from './useRouteTargetServices';

vi.mock('@/api/service/service', () => ({
  serviceApi: {
    list: vi.fn(),
  },
}));

function makeService(id: string): ServiceResp {
  return {
    id,
    project_id: 'proj-1',
    application_id: 'app-1',
    version_id: 'ver-1',
    name: id,
    code: id,
    status: 'running',
    created_at: '',
    updated_at: '',
    components: [],
  } as unknown as ServiceResp;
}

describe('useRouteTargetServices', () => {
  beforeEach(() => {
    vi.mocked(serviceApi.list).mockReset();
  });

  it('loads all pages, aborts superseded requests, and clears services on real errors', async () => {
    let resolveFirst!: (value: ServicePaginatedResp) => void;
    const firstPromise = new Promise<ServicePaginatedResp>((resolve) => {
      resolveFirst = resolve;
    });
    vi.mocked(serviceApi.list)
      .mockReturnValueOnce(firstPromise)
      .mockResolvedValueOnce({
        items: [makeService('svc-1')],
        page: 1,
        per_page: 100,
        total: 2,
        pages: 2,
      })
      .mockResolvedValueOnce({
        items: [makeService('svc-2')],
        page: 2,
        per_page: 100,
        total: 2,
        pages: 2,
      });

    const scope = effectScope();
    const state = scope.run(() => useRouteTargetServices());
    if (!state) {
      throw new Error('Failed to initialize composable');
    }

    const firstLoad = state.load('proj-old');
    const firstSignal = vi.mocked(serviceApi.list).mock.calls[0]?.[2] as AbortSignal;
    expect(firstSignal.aborted).toBe(false);

    const secondLoad = state.load('proj-new');
    expect(firstSignal.aborted).toBe(true);
    await secondLoad;

    resolveFirst({
      items: [makeService('stale')],
      page: 1,
      per_page: 100,
      total: 1,
      pages: 1,
    });
    await firstLoad;

    expect(state.services.value.map((item) => item.id)).toEqual(['svc-1', 'svc-2']);
    expect(state.loading.value).toBe(false);

    vi.mocked(serviceApi.list).mockRejectedValueOnce(new Error('backend down'));
    await expect(state.load('proj-new')).rejects.toThrow('backend down');
    expect(state.services.value).toEqual([]);
    expect(state.loading.value).toBe(false);

    // Abort in-flight request when scope is disposed
    vi.mocked(serviceApi.list).mockReturnValueOnce(new Promise(() => {}));
    void state.load('proj-dispose');
    const disposeSignal = vi.mocked(serviceApi.list).mock.calls.at(-1)?.[2] as AbortSignal;
    expect(disposeSignal.aborted).toBe(false);
    scope.stop();
    expect(disposeSignal.aborted).toBe(true);
  });
});
