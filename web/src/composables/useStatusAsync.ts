import { ref } from 'vue';

export type AsyncStatus = 'idle' | 'loading' | 'loaded' | 'error';

export function useStatusAsync() {
  const status = ref<AsyncStatus>('idle');
  const error = ref<string>();
  const loading = ref(false);
  let latestSeq = 0;

  async function execute<T>(fn: () => Promise<T>): Promise<T | undefined> {
    const seq = ++latestSeq;
    status.value = 'loading';
    loading.value = true;
    error.value = undefined;
    try {
      const result = await fn();
      if (seq === latestSeq) {
        status.value = 'loaded';
      }
      return result;
    } catch (e) {
      if (seq === latestSeq) {
        status.value = 'error';
        error.value = e instanceof Error ? e.message : 'Request failed';
      }
      throw e;
    } finally {
      if (seq === latestSeq) {
        loading.value = false;
      }
    }
  }

  return { status, loading, error, execute };
}
