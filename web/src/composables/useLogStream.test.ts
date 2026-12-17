// @vitest-environment happy-dom
import { createApp, h, ref } from 'vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LogResource } from '@/api/log/log';
import type { LogStreamEvent } from '@/gen/proto/orbit/v1/common/log_stream';
import { ApiError } from '@/utils/request';
import { provideLogStreamCache, useLogStream } from './useLogStream';

const { mockReadLogStream, mockToastError } = vi.hoisted(() => ({
  mockReadLogStream: vi.fn(),
  mockToastError: vi.fn(),
}));

vi.mock('@/api/log/log', () => ({
  logResourceKey: (resource: LogResource) =>
    JSON.stringify([resource.projectId, resource.kind, resource.path]),
  readLogStream: mockReadLogStream,
}));

vi.mock('@/composables/useToast', () => ({
  useToast: () => ({
    error: mockToastError,
    success: vi.fn(),
  }),
}));

vi.mock('@/utils/request', () => ({
  ApiError: class ApiError extends Error {
    constructor(
      message: string,
      public status?: number,
      public code?: string,
      public requestId?: string,
      public kind: 'api' | 'contract_mismatch' | 'network' = 'api'
    ) {
      super(message);
      this.name = 'ApiError';
    }
  },
}));

describe('useLogStream', () => {
  let container: HTMLDivElement;
  let unmount: (() => void) | undefined;

  beforeEach(() => {
    vi.resetAllMocks();
    vi.useFakeTimers();
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    container.remove();
    vi.useRealTimers();
  });

  function mountStream(initialResource: LogResource, initialActive = true) {
    const active = ref(initialActive);
    const resource = ref<LogResource | undefined>(initialResource);
    let streamResult: ReturnType<typeof useLogStream> | undefined;
    const app = createApp({
      setup() {
        provideLogStreamCache('scope-1');
        streamResult = useLogStream(resource, active);
        return () => h('div');
      },
    });
    app.mount(container);
    unmount = () => app.unmount();
    if (!streamResult) {
      throw new Error('useLogStream did not initialize');
    }
    return { active, resource, state: streamResult.state };
  }

  it('streams chunks, exposes removedLines, and marks complete cleanly', async () => {
    mockReadLogStream.mockImplementation(
      async (
        _resource: LogResource,
        _cursor: string,
        _signal: AbortSignal,
        onEvent: (event: LogStreamEvent) => void
      ) => {
        onEvent({ type: 'ready', status: 'running' } as LogStreamEvent);
        onEvent({
          type: 'chunk',
          source_id: 'file-1',
          data_base64: btoa('hello\n'),
          cursor: 'c1',
        } as LogStreamEvent);
        onEvent({ type: 'complete', status: 'succeeded', cursor: 'c2' } as LogStreamEvent);
      }
    );

    const { state } = mountStream({ projectId: 'p1', path: '/log', kind: 'file' });

    await Promise.resolve();
    await Promise.resolve();

    expect(state.value?.status).toBe('complete');
    expect(state.value?.text).toBe('hello\n');
    expect(state.value?.removedLines).toBe(0);
  });

  it('invalidates cursor on 400 with existing cursor and reloads from empty cursor on restart', async () => {
    let callCount = 0;
    mockReadLogStream.mockImplementation(
      async (
        _resource: LogResource,
        cursor: string,
        _signal: AbortSignal,
        onEvent: (event: LogStreamEvent) => void
      ) => {
        callCount += 1;
        if (callCount === 1) {
          onEvent({
            type: 'chunk',
            source_id: 'file-1',
            data_base64: btoa('line-1\n'),
            cursor: 'stale-cursor',
          } as LogStreamEvent);
          throw new ApiError('invalid cursor', 400, 'invalid_cursor');
        }
        expect(cursor).toBe('');
        onEvent({ type: 'complete', status: 'succeeded' } as LogStreamEvent);
      }
    );

    const { active, state } = mountStream({ projectId: 'p1', path: '/log', kind: 'file' });

    await Promise.resolve();
    await Promise.resolve();
    expect(state.value?.status).toBe('error');

    active.value = false;
    await Promise.resolve();
    active.value = true;
    await Promise.resolve();
    await Promise.resolve();

    expect(callCount).toBe(2);
    expect(state.value?.status).toBe('complete');
  });

  it('cancels retry timer when stopped during reconnecting state', async () => {
    mockReadLogStream.mockRejectedValue(new ApiError('server busy', 503, 'unavailable'));

    const { active, state } = mountStream({ projectId: 'p1', path: '/log', kind: 'file' });

    await Promise.resolve();
    await Promise.resolve();
    expect(state.value?.status).toBe('reconnecting');

    active.value = false;
    await Promise.resolve();
    vi.advanceTimersByTime(30_000);
    await Promise.resolve();

    expect(mockReadLogStream).toHaveBeenCalledTimes(1);
  });
});
