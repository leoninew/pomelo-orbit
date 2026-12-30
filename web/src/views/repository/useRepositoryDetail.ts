import { computed, onUnmounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';
import { repositoryApi } from '@/api/repository/repository';
import { useAbortableRequest } from '@/composables/useAbortableRequest';
import { useToast } from '@/composables/useToast';
import type { RepositoryResp } from '@/gen/proto/orbit/v1/repository/repository';
import { projectPath } from '@/router/projectScope';
import { useProjectStore } from '@/stores/project';
import type { RepositoryFormSubmitPayload } from './components/RepositoryFormDialog.vue';
import { repositoryFormFeedback, type RepositoryFormErrors } from './repositoryForm';

export function useRepositoryDetail() {
  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();
  const { loading: operating, execute: executeOp } = useAbortableRequest();

  let active = true;
  let fetchRequestSeq = 0;

  onUnmounted(() => {
    active = false;
    fetchRequestSeq += 1;
  });

  const repositoryId = computed(() => {
    const raw = route.params.id;
    return String(Array.isArray(raw) ? (raw[0] ?? '') : (raw ?? ''));
  });

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const loadError = ref('');
  const repository = ref<RepositoryResp>();

  const isEditDialogOpen = ref(false);
  const editFieldErrors = ref<RepositoryFormErrors>({});
  const editFormError = ref('');

  const isDeleteDialogOpen = ref(false);
  const deleteSubmitError = ref('');

  function isCurrentContext(projectId: string, targetRepoId: string): boolean {
    return (
      active && projectStore.activeProjectId === projectId && repositoryId.value === targetRepoId
    );
  }

  function resetAllState(onReset?: () => void) {
    repository.value = undefined;
    loadError.value = '';
    isEditDialogOpen.value = false;
    editFieldErrors.value = {};
    editFormError.value = '';
    isDeleteDialogOpen.value = false;
    deleteSubmitError.value = '';
    onReset?.();
  }

  async function fetchRepository() {
    const projectId = projectStore.activeProjectId;
    const targetRepoId = repositoryId.value;
    const seq = ++fetchRequestSeq;
    if (!projectId || !targetRepoId) {
      loadStatus.value = 'idle';
      loadError.value = '';
      return;
    }
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const result = await repositoryApi.get(projectId, targetRepoId);
      if (!isCurrentContext(projectId, targetRepoId) || seq !== fetchRequestSeq) {
        return;
      }
      repository.value = result;
      loadStatus.value = 'success';
    } catch (error: unknown) {
      if (!isCurrentContext(projectId, targetRepoId) || seq !== fetchRequestSeq) {
        return;
      }
      repository.value = undefined;
      loadError.value = error instanceof Error ? error.message : t('repository.loadDetailFailed');
      loadStatus.value = 'error';
    }
  }

  function openEditDialog() {
    if (operating.value || !repository.value) {
      return;
    }
    editFieldErrors.value = {};
    editFormError.value = '';
    isEditDialogOpen.value = true;
  }

  function handleEditDialogOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isEditDialogOpen.value = open;
    if (!open) {
      editFieldErrors.value = {};
      editFormError.value = '';
    }
  }

  async function handleEditOk(payload: RepositoryFormSubmitPayload) {
    if (operating.value) {
      return;
    }
    editFieldErrors.value = {};
    editFormError.value = '';
    const projectId = projectStore.activeProjectId;
    const targetRepoId = repositoryId.value;
    if (!projectId) {
      editFormError.value = t('repository.selectProjectFirst');
      return;
    }
    try {
      await executeOp(async () => {
        const updated = await repositoryApi.update(projectId, targetRepoId, {
          name: payload.name,
          repository_type: payload.repository_type,
          repository_url: payload.repository_url,
          git_credential_id:
            payload.repository_type === 'remote_git' ? payload.git_credential_id : '',
          default_branch: payload.default_branch,
        });
        if (!isCurrentContext(projectId, targetRepoId)) {
          return;
        }
        repository.value = updated;
        toast.success(t('repository.updateSuccess'));
        isEditDialogOpen.value = false;
      });
    } catch (error: unknown) {
      if (!isCurrentContext(projectId, targetRepoId)) {
        return;
      }
      const feedback = repositoryFormFeedback(error, t);
      if (feedback?.kind === 'field') {
        editFieldErrors.value = { ...feedback.errors };
      } else if (feedback?.kind === 'form') {
        editFormError.value = feedback.message;
      } else {
        editFormError.value = error instanceof Error ? error.message : t('repository.updateFailed');
      }
    }
  }

  function openDeleteDialog() {
    if (operating.value || !repository.value) {
      return;
    }
    deleteSubmitError.value = '';
    isDeleteDialogOpen.value = true;
  }

  function handleDeleteDialogOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isDeleteDialogOpen.value = open;
    if (!open) {
      deleteSubmitError.value = '';
    }
  }

  function goToRepositories() {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, '/repository') : '/projects');
  }

  async function handleDeleteOk() {
    if (operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const targetRepoId = repositoryId.value;
    if (!projectId) {
      deleteSubmitError.value = t('repository.selectProjectFirst');
      return;
    }
    deleteSubmitError.value = '';
    try {
      await executeOp(async () => {
        await repositoryApi.delete(projectId, targetRepoId);
        if (!isCurrentContext(projectId, targetRepoId)) {
          return;
        }
        toast.success(t('repository.deleteSuccess'));
        isDeleteDialogOpen.value = false;
        await router.push(projectPath(projectId, '/repository'));
      });
    } catch (error: unknown) {
      if (!isCurrentContext(projectId, targetRepoId)) {
        return;
      }
      deleteSubmitError.value =
        error instanceof Error ? error.message : t('repository.deleteFailed');
    }
  }

  function startWatching(onReset?: () => void) {
    watch(
      [repositoryId, () => projectStore.activeProjectId],
      () => {
        fetchRequestSeq += 1;
        resetAllState(onReset);
        void fetchRepository();
      },
      { immediate: true }
    );
  }

  return {
    projectStore,
    repositoryId,
    loadStatus,
    loadError,
    repository,
    operating,
    executeOp,
    isCurrentContext,
    isEditDialogOpen,
    editFieldErrors,
    editFormError,
    isDeleteDialogOpen,
    deleteSubmitError,
    fetchRepository,
    openEditDialog,
    handleEditDialogOpenChange,
    handleEditOk,
    openDeleteDialog,
    handleDeleteDialogOpenChange,
    goToRepositories,
    handleDeleteOk,
    startWatching,
  };
}
