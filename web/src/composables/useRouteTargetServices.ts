import { getCurrentScope, onScopeDispose, ref } from 'vue';
import { serviceApi } from '@/api/service/service';
import type { ServiceResp } from '@/gen/proto/orbit/v1/service/service';
import { isAbortError } from '@/utils/api-error';

const pageSize = 100;

export function useRouteTargetServices() {
  const services = ref<ServiceResp[]>([]);
  const loading = ref(false);
  let requestSeq = 0;
  let active = true;
  let activeController: AbortController | undefined;

  function abortCurrent() {
    activeController?.abort();
    activeController = undefined;
  }

  if (getCurrentScope()) {
    onScopeDispose(() => {
      active = false;
      requestSeq += 1;
      abortCurrent();
    });
  }

  async function load(projectId: string) {
    const seq = ++requestSeq;
    abortCurrent();
    if (!projectId) {
      services.value = [];
      loading.value = false;
      return;
    }

    const controller = new AbortController();
    activeController = controller;
    loading.value = true;

    try {
      const items: ServiceResp[] = [];
      let page = 1;
      let pages = 1;
      do {
        const response = await serviceApi.list(
          projectId,
          { page, per_page: pageSize },
          controller.signal
        );
        if (!active || seq !== requestSeq || controller.signal.aborted) {
          return;
        }
        items.push(...response.items);
        pages = response.pages;
        page += 1;
      } while (page <= pages);
      if (active && seq === requestSeq) {
        services.value = items;
      }
    } catch (error) {
      if (!active || seq !== requestSeq || isAbortError(error)) {
        return;
      }
      services.value = [];
      throw error;
    } finally {
      if (activeController === controller) {
        activeController = undefined;
      }
      if (active && seq === requestSeq) {
        loading.value = false;
      }
    }
  }

  return { services, loading, load };
}
