import { ref, type ComputedRef, type Ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';
import { deploymentApi } from '@/api/deployment/deployment';
import { useToast } from '@/composables/useToast';
import type { DeploymentResp } from '@/gen/proto/orbit/v1/deployment/deployment';
import { projectPath } from '@/router/projectScope';
import { useProjectStore } from '@/stores/project';

interface UseDeploymentDetailActionsOptions {
  deploymentId: ComputedRef<string>;
  deployment: Ref<DeploymentResp | undefined>;
  isActive: () => boolean;
  stopAutoRefresh: () => void;
}

export function useDeploymentDetailActions(options: UseDeploymentDetailActionsOptions) {
  const router = useRouter();
  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();

  const isCancelling = ref(false);
  const isDeleting = ref(false);
  const isCancelDialogOpen = ref(false);
  const cancelSubmitError = ref('');
  const isDeleteDialogOpen = ref(false);
  const deleteSubmitError = ref('');

  let cancelRequestSeq = 0;
  let deleteRequestSeq = 0;

  function cancelPendingActions() {
    cancelRequestSeq += 1;
    deleteRequestSeq += 1;
  }

  function resetActions() {
    cancelPendingActions();
    isCancelling.value = false;
    isDeleting.value = false;
    isCancelDialogOpen.value = false;
    cancelSubmitError.value = '';
    isDeleteDialogOpen.value = false;
    deleteSubmitError.value = '';
  }

  function openCancelDialog() {
    if (isCancelling.value) {
      return;
    }
    cancelSubmitError.value = '';
    isCancelDialogOpen.value = true;
  }

  function handleCancelDialogOpenChange(open: boolean) {
    if (!open && isCancelling.value) {
      return;
    }
    isCancelDialogOpen.value = open;
    if (!open) {
      cancelSubmitError.value = '';
    }
  }

  async function handleCancel() {
    if (isCancelling.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const currentDeploymentId = options.deploymentId.value;
    if (!projectId || !currentDeploymentId) {
      cancelSubmitError.value = t('application.toast.selectProjectRequired');
      return;
    }
    const requestSeq = ++cancelRequestSeq;
    cancelSubmitError.value = '';
    isCancelling.value = true;
    try {
      const updated = await deploymentApi.cancel(projectId, currentDeploymentId, {});
      if (
        !options.isActive() ||
        requestSeq !== cancelRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        options.deploymentId.value !== currentDeploymentId
      ) {
        return;
      }
      options.deployment.value = updated;
      options.stopAutoRefresh();
      isCancelDialogOpen.value = false;
      toast.success(t('deployment.toast.cancelSuccess'));
    } catch (err: unknown) {
      if (
        !options.isActive() ||
        requestSeq !== cancelRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        options.deploymentId.value !== currentDeploymentId
      ) {
        return;
      }
      cancelSubmitError.value =
        err instanceof Error ? err.message : t('deployment.toast.cancelFailed');
    } finally {
      if (options.isActive() && requestSeq === cancelRequestSeq) {
        isCancelling.value = false;
      }
    }
  }

  function openDeleteDialog() {
    if (isDeleting.value) {
      return;
    }
    deleteSubmitError.value = '';
    isDeleteDialogOpen.value = true;
  }

  function handleDeleteDialogOpenChange(open: boolean) {
    if (!open && isDeleting.value) {
      return;
    }
    isDeleteDialogOpen.value = open;
    if (!open) {
      deleteSubmitError.value = '';
    }
  }

  async function handleDelete() {
    if (isDeleting.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const currentDeploymentId = options.deploymentId.value;
    if (!projectId || !currentDeploymentId) {
      deleteSubmitError.value = t('application.toast.selectProjectRequired');
      return;
    }
    const requestSeq = ++deleteRequestSeq;
    deleteSubmitError.value = '';
    isDeleting.value = true;
    try {
      await deploymentApi.delete(projectId, currentDeploymentId);
      if (
        !options.isActive() ||
        requestSeq !== deleteRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        options.deploymentId.value !== currentDeploymentId
      ) {
        return;
      }
      options.stopAutoRefresh();
      isDeleteDialogOpen.value = false;
      toast.success(t('deployment.toast.deleteSuccess'));
      await router.replace(projectPath(projectId, '/deployments'));
    } catch (err: unknown) {
      if (
        !options.isActive() ||
        requestSeq !== deleteRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        options.deploymentId.value !== currentDeploymentId
      ) {
        return;
      }
      deleteSubmitError.value =
        err instanceof Error ? err.message : t('deployment.toast.deleteFailed');
    } finally {
      if (options.isActive() && requestSeq === deleteRequestSeq) {
        isDeleting.value = false;
      }
    }
  }

  return {
    isCancelling,
    isDeleting,
    isCancelDialogOpen,
    cancelSubmitError,
    isDeleteDialogOpen,
    deleteSubmitError,
    cancelPendingActions,
    resetActions,
    openCancelDialog,
    handleCancelDialogOpenChange,
    handleCancel,
    openDeleteDialog,
    handleDeleteDialogOpenChange,
    handleDelete,
  };
}
