import { computed, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { credentialApi } from '@/api/credential/credential';
import type { CredentialResp } from '@/gen/proto/orbit/v1/credential/credential';
import { useProjectStore } from '@/stores/project';
import { isAbortError } from '@/utils/api-error';
import { getCredentialTypeOptions, type CredentialType } from './credentialForm';

export function useCredentialList(options: { isActive: () => boolean }) {
  const { t } = useI18n();
  const projectStore = useProjectStore();
  const projectId = computed(() => projectStore.activeProjectId);
  const typeOptions = computed(() => getCredentialTypeOptions(t));

  const credentials = ref<CredentialResp[]>([]);
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const totalPages = computed(() => Math.max(1, Math.ceil(pagination.total / pagination.pageSize)));
  const searchText = ref('');
  const appliedSearch = ref('');
  const typeFilter = ref<CredentialType | ''>('');
  const listLoading = ref(false);
  const listError = ref('');

  let listSeq = 0;
  let listAbort: AbortController | undefined;

  function cancelListRequests() {
    listSeq += 1;
    listAbort?.abort();
    listAbort = undefined;
  }

  function resetListState() {
    credentials.value = [];
    listError.value = '';
    searchText.value = '';
    appliedSearch.value = '';
    typeFilter.value = '';
    pagination.current = 1;
    pagination.total = 0;
  }

  async function fetchCredentials() {
    const currentProject = projectId.value;
    const selectedType = typeFilter.value;
    const seq = ++listSeq;
    listAbort?.abort();
    listAbort = undefined;
    if (!currentProject) {
      credentials.value = [];
      pagination.total = 0;
      listLoading.value = false;
      listError.value = '';
      return;
    }
    const controller = new AbortController();
    listAbort = controller;
    listLoading.value = true;
    listError.value = '';
    try {
      const res = await credentialApi.list(
        currentProject,
        {
          page: pagination.current,
          per_page: pagination.pageSize,
          search: appliedSearch.value || undefined,
          type: selectedType || undefined,
        },
        controller.signal
      );
      if (
        !options.isActive() ||
        seq !== listSeq ||
        projectId.value !== currentProject ||
        typeFilter.value !== selectedType
      ) {
        return;
      }
      credentials.value = res.items;
      pagination.total = res.total;
    } catch (error) {
      if (
        !options.isActive() ||
        seq !== listSeq ||
        projectId.value !== currentProject ||
        isAbortError(error)
      ) {
        return;
      }
      listError.value = error instanceof Error ? error.message : t('credential.loadFailed');
    } finally {
      if (listAbort === controller) {
        listAbort = undefined;
      }
      if (options.isActive() && seq === listSeq) {
        listLoading.value = false;
      }
    }
  }

  function handleSearch() {
    appliedSearch.value = searchText.value.trim();
    pagination.current = 1;
    void fetchCredentials();
  }

  function changeTypeFilter(type: CredentialType | '') {
    if (type === typeFilter.value) {
      return;
    }
    typeFilter.value = type;
    pagination.current = 1;
    void fetchCredentials();
  }

  function goPage(p: number) {
    if (p < 1 || p > totalPages.value || p === pagination.current) {
      return;
    }
    pagination.current = p;
    void fetchCredentials();
  }

  function handlePageSizeChange(pageSize: number) {
    if (pageSize === pagination.pageSize) {
      return;
    }
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchCredentials();
  }

  return {
    projectId,
    typeOptions,
    credentials,
    pagination,
    totalPages,
    searchText,
    appliedSearch,
    typeFilter,
    listLoading,
    listError,
    cancelListRequests,
    resetListState,
    fetchCredentials,
    handleSearch,
    changeTypeFilter,
    goPage,
    handlePageSizeChange,
  };
}
