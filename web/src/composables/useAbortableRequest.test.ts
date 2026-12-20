// @vitest-environment happy-dom
import { effectScope, nextTick } from 'vue';
import { describe, expect, it, vi } from 'vitest';
import { useAbortableRequest } from './useAbortableRequest';

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

describe('useAbortableRequest', () => {
  it('ignores AbortError, leaves error undefined for non-Error throws, and supports abort/reset/dispose', async () => {
    const scope = effectScope();
    const state = scope.run(() => useAbortableRequest());
    if (!state) {
      throw new Error('Failed to create scope');
    }

    await expect(
      state.execute(() =>
        Promise.reject(Object.assign(new Error('aborted'), { name: 'AbortError' }))
      )
    ).rejects.toThrow('aborted');
    expect(state.status.value).toBe('idle');
    expect(state.error.value).toBeUndefined();

    await expect(state.execute(() => Promise.reject('raw string'))).rejects.toBe('raw string');
    expect(state.status.value).toBe('error');
    expect(state.error.value).toBeUndefined();

    state.reset();
    expect(state.status.value).toBe('idle');
    expect(state.error.value).toBeUndefined();

    const pending = deferred<void>();
    let capturedSignal: AbortSignal | undefined;
    const inflight = state.execute((signal) => {
      capturedSignal = signal;
      return pending.promise;
    });
    expect(state.loading.value).toBe(true);

    state.abort();
    expect(capturedSignal?.aborted).toBe(true);
    expect(state.loading.value).toBe(false);
    expect(state.status.value).toBe('idle');
    pending.resolve();
    await inflight;

    const onDispose = deferred<void>();
    let disposeSignal: AbortSignal | undefined;
    const runPromise = state.execute((signal) => {
      disposeSignal = signal;
      return onDispose.promise;
    });
    scope.stop();
    await nextTick();
    expect(disposeSignal?.aborted).toBe(true);
    onDispose.resolve();
    await runPromise;
  });

  it('forwards zero-argument callbacks and captures Error messages', async () => {
    const fn = vi.fn(() => Promise.reject(new Error('server down')));
    const state = useAbortableRequest();

    await expect(state.execute(fn)).rejects.toThrow('server down');
    expect(fn).toHaveBeenCalledTimes(1);
    expect(state.status.value).toBe('error');
    expect(state.error.value).toBe('server down');
  });
});
