import { computed, onUnmounted, reactive, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';
import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
import { useToast } from '@/composables/useToast';
import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
import { projectPath } from '@/router/projectScope';
import { useProjectStore } from '@/stores/project';
import { isAbortError } from '@/utils/api-error';

export function useArtifactRegistryDetail(getRegistryId: () => string) {
  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();

  const registry = ref<ArtifactRegistryResp>();
  const detailLoading = ref(false);
  const detailError = ref('');
  const operating = ref(false);
  const isEditModalOpen = ref(false);
  const isDeleteModalOpen = ref(false);
  const deleteSubmitError = ref('');

  const artifacts = ref<ArtifactResp[]>([]);
  const artifactSearch = ref('');
  const appliedArtifactSearch = ref('');
  const artifactsLoading = ref(false);
  const artifactsError = ref('');
  const artifactPagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const artifactTotalPages = computed(() =>
    Math.max(1, Math.ceil(artifactPagination.total / artifactPagination.pageSize))
  );

  let active = true;
  let detailSeq = 0;
  let artifactRequestId = 0;
  let deleteSeq = 0;
  let detailAbort: AbortController | undefined;
  let deleteAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    detailSeq += 1;
    artifactRequestId += 1;
    deleteSeq += 1;
    detailAbort?.abort();
    deleteAbort?.abort();
  });

  function clearArtifactsState() {
    artifactRequestId += 1;
    artifacts.value = [];
    artifactPagination.total = 0;
    artifactsLoading.value = false;
    artifactsError.value = '';
  }

  async function fetchRegistry() {
    const projectId = projectStore.activeProjectId;
    const registryId = getRegistryId();
    const seq = ++detailSeq;
    detailAbort?.abort();
    detailAbort = undefined;
    if (!projectId) {
      registry.value = undefined;
      detailError.value = '';
      detailLoading.value = false;
      clearArtifactsState();
      return;
    }
    const controller = new AbortController();
    detailAbort = controller;
    detailLoading.value = true;
    detailError.value = '';
    try {
      const item = await artifactRegistryApi.get(projectId, registryId, controller.signal);
      if (
        !active ||
        seq !== detailSeq ||
        projectStore.activeProjectId !== projectId ||
        getRegistryId() !== registryId
      ) {
        return;
      }
      registry.value = item;
      void fetchArtifacts();
    } catch (error) {
      if (
        !active ||
        seq !== detailSeq ||
        projectStore.activeProjectId !== projectId ||
        getRegistryId() !== registryId ||
        isAbortError(error)
      ) {
        return;
      }
      registry.value = undefined;
      clearArtifactsState();
      detailError.value =
        error instanceof Error ? error.message : t('artifactRegistry.loadDetailFailed');
    } finally {
      if (detailAbort === controller) {
        detailAbort = undefined;
      }
      if (active && seq === detailSeq) {
        detailLoading.value = false;
      }
    }
  }

  async function fetchArtifacts() {
    const projectId = projectStore.activeProjectId;
    const registryId = getRegistryId();
    const requestId = ++artifactRequestId;
    if (!projectId || !registry.value) {
      artifacts.value = [];
      artifactPagination.total = 0;
      artifactsLoading.value = false;
      artifactsError.value = '';
      return;
    }
    artifactsLoading.value = true;
    artifactsError.value = '';
    try {
      const resp = await artifactRegistryApi.listArtifacts(projectId, registryId, {
        page: artifactPagination.current,
        per_page: artifactPagination.pageSize,
        search: appliedArtifactSearch.value || undefined,
      });
      if (
        !active ||
        requestId !== artifactRequestId ||
        projectStore.activeProjectId !== projectId ||
        getRegistryId() !== registryId
      ) {
        return;
      }
      artifacts.value = resp.items;
      artifactPagination.total = resp.total;
    } catch (error) {
      if (
        !active ||
        requestId !== artifactRequestId ||
        projectStore.activeProjectId !== projectId ||
        getRegistryId() !== registryId
      ) {
        return;
      }
      artifactsError.value =
        error instanceof Error ? error.message : t('artifactRegistry.loadArtifactsFailed');
    } finally {
      if (active && requestId === artifactRequestId) {
        artifactsLoading.value = false;
      }
    }
  }

  function handleArtifactSearch() {
    appliedArtifactSearch.value = artifactSearch.value.trim();
    artifactPagination.current = 1;
    void fetchArtifacts();
  }

  function goArtifactPage(page: number) {
    if (page < 1 || page > artifactTotalPages.value || page === artifactPagination.current) {
      return;
    }
    artifactPagination.current = page;
    void fetchArtifacts();
  }

  function handleArtifactPageSizeChange(pageSize: number) {
    if (pageSize === artifactPagination.pageSize) {
      return;
    }
    artifactPagination.pageSize = pageSize;
    artifactPagination.current = 1;
    void fetchArtifacts();
  }

  function goBack() {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, '/artifact-registry') : '/projects');
  }

  function openEditModal() {
    if (operating.value || !registry.value) {
      return;
    }
    isEditModalOpen.value = true;
  }

  function handleEdited(updated: ArtifactRegistryResp) {
    registry.value = updated;
  }

  function openDeleteModal() {
    if (operating.value || !registry.value) {
      return;
    }
    deleteSubmitError.value = '';
    isDeleteModalOpen.value = true;
  }

  function handleDeleteDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && !operating.value) {
      isDeleteModalOpen.value = false;
      deleteSubmitError.value = '';
    }
  }

  async function handleDelete() {
    if (operating.value) {
      return;
    }
    deleteSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    const registryId = getRegistryId();
    if (!projectId) {
      deleteSubmitError.value = t('artifactRegistry.selectProjectFirst');
      return;
    }
    const seq = ++deleteSeq;
    deleteAbort?.abort();
    const controller = new AbortController();
    deleteAbort = controller;
    operating.value = true;
    try {
      await artifactRegistryApi.delete(projectId, registryId, controller.signal);
      if (
        !active ||
        seq !== deleteSeq ||
        projectStore.activeProjectId !== projectId ||
        getRegistryId() !== registryId
      ) {
        return;
      }
      isDeleteModalOpen.value = false;
      deleteSubmitError.value = '';
      toast.success(t('artifactRegistry.deleted'));
      await router.push(projectPath(projectId, '/artifact-registry'));
    } catch (error) {
      if (
        active &&
        seq === deleteSeq &&
        projectStore.activeProjectId === projectId &&
        getRegistryId() === registryId &&
        !isAbortError(error)
      ) {
        deleteSubmitError.value =
          error instanceof Error ? error.message : t('artifactRegistry.deleteFailed');
      }
    } finally {
      if (deleteAbort === controller) {
        deleteAbort = undefined;
      }
      if (active && seq === deleteSeq) {
        operating.value = false;
      }
    }
  }

  watch(
    () => [projectStore.activeProjectId, getRegistryId()] as const,
    () => {
      deleteSeq += 1;
      deleteAbort?.abort();
      deleteAbort = undefined;
      operating.value = false;
      registry.value = undefined;
      detailError.value = '';
      isEditModalOpen.value = false;
      isDeleteModalOpen.value = false;
      deleteSubmitError.value = '';
      artifactSearch.value = '';
      appliedArtifactSearch.value = '';
      artifactPagination.current = 1;
      clearArtifactsState();
      void fetchRegistry();
    },
    { immediate: true }
  );

  return {
    projectStore,
    registry,
    detailLoading,
    detailError,
    operating,
    isEditModalOpen,
    isDeleteModalOpen,
    deleteSubmitError,
    artifacts,
    artifactSearch,
    artifactsLoading,
    artifactsError,
    artifactPagination,
    artifactTotalPages,
    fetchRegistry,
    fetchArtifacts,
    handleArtifactSearch,
    goArtifactPage,
    handleArtifactPageSizeChange,
    goBack,
    openEditModal,
    handleEdited,
    openDeleteModal,
    handleDeleteDialogOpenChange,
    handleDelete,
  };
}
