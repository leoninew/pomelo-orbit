import { computed, reactive, ref } from 'vue';
import { pipelineApi } from '@/api/pipeline/pipeline';
import type { useToast } from '@/composables/useToast';
import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';

export interface UsePipelineListOptions {
  projectId: () => string | null;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

export function usePipelineList(options: UsePipelineListOptions) {
  const { projectId: getProjectId, t, toast } = options;

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const loadError = ref('');
  const pipelines = ref<PipelineResp[]>([]);
  const search = ref('');
  const kind = ref<'' | 'template' | 'application'>('');
  const pipelineKindOptions = computed(() => [
    { value: 'template', label: t('pipeline.kind.template') },
    { value: 'application', label: t('pipeline.kind.application') },
  ]);
  const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
  const totalPages = computed(() => Math.ceil(pagination.total / pagination.pageSize));

  let loadRequestSeq = 0;
  let active = true;

  function isActive() {
    return active;
  }

  async function fetchPipelines() {
    const requestSeq = ++loadRequestSeq;
    const projectId = getProjectId();
    if (!projectId) {
      pipelines.value = [];
      pagination.total = 0;
      loadError.value = '';
      loadStatus.value = 'idle';
      return;
    }
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const response = await pipelineApi.list(projectId, {
        kind: kind.value || undefined,
        search: search.value.trim() || undefined,
        page: pagination.current,
        per_page: pagination.pageSize,
      });
      if (!active || requestSeq !== loadRequestSeq || getProjectId() !== projectId) {
        return;
      }
      pipelines.value = response.items;
      pagination.total = response.total;
      loadStatus.value = 'success';
    } catch (reason) {
      if (!active || requestSeq !== loadRequestSeq || getProjectId() !== projectId) {
        return;
      }
      const message = reason instanceof Error ? reason.message : t('pipeline.toast.loadFailed');
      loadError.value = message;
      loadStatus.value = 'error';
      toast.error(message);
    }
  }

  function searchPipelines() {
    pagination.current = 1;
    void fetchPipelines();
  }

  function updatePipelineKind(value: string | number) {
    if (value !== '' && value !== 'template' && value !== 'application') {
      return;
    }
    kind.value = value;
    searchPipelines();
  }

  function goPage(page: number) {
    pagination.current = page;
    void fetchPipelines();
  }

  function changePageSize(pageSize: number) {
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchPipelines();
  }

  function resetList() {
    pipelines.value = [];
    pagination.current = 1;
    pagination.total = 0;
  }

  function disposeList() {
    active = false;
    loadRequestSeq += 1;
  }

  return {
    loadStatus,
    loadError,
    pipelines,
    search,
    kind,
    pipelineKindOptions,
    pagination,
    totalPages,
    isActive,
    fetchPipelines,
    searchPipelines,
    updatePipelineKind,
    goPage,
    changePageSize,
    resetList,
    disposeList,
  };
}
