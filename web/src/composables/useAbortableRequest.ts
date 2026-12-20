import { computed, getCurrentScope, onScopeDispose, ref } from 'vue';
import { isAbortError } from '@/utils/api-error';

export type AsyncStatus = 'idle' | 'loading' | 'loaded' | 'error';

export function useAbortableRequest() {
  const status = ref<AsyncStatus>('idle');
  const error = ref<string | undefined>(undefined);
  const loading = computed(() => status.value === 'loading');

  let active = true;
  let latestSeq = 0;
  let activeController: AbortController | undefined;

  async function execute<T>(fn: (signal: AbortSignal) => Promise<T>): Promise<T> {
    activeController?.abort();
    const controller = new AbortController();
    activeController = controller;
    const seq = ++latestSeq;
    status.value = 'loading';
    error.value = undefined;
    try {
      const result = await fn(controller.signal);
      if (active && seq === latestSeq) {
        status.value = 'loaded';
      }
      return result;
    } catch (reason: unknown) {
      if (active && seq === latestSeq && !isAbortError(reason)) {
        status.value = 'error';
        error.value = reason instanceof Error ? reason.message : undefined;
      } else if (active && seq === latestSeq && status.value === 'loading') {
        status.value = 'idle';
      }
      throw reason;
    } finally {
      if (activeController === controller) {
        activeController = undefined;
      }
    }
  }

  function abort() {
    latestSeq += 1;
    activeController?.abort();
    activeController = undefined;
    if (active && status.value === 'loading') {
      status.value = 'idle';
    }
  }

  function reset() {
    abort();
    if (active) {
      status.value = 'idle';
      error.value = undefined;
    }
  }

  if (getCurrentScope()) {
    onScopeDispose(() => {
      active = false;
      latestSeq += 1;
      activeController?.abort();
      activeController = undefined;
    });
  }

  return {
    status,
    loading,
    error,
    execute,
    abort,
    reset,
  };
}
