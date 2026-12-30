import { ref, type Ref } from 'vue';
import type { Router } from 'vue-router';
import { pipelineRunApi } from '@/api/pipeline_run/pipeline_run';
import type { useToast } from '@/composables/useToast';
import type { PipelineRunResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_run';
import { ensureProjectExecutionReady } from '@/router/projectReadiness';
import { projectPath } from '@/router/projectScope';
import { isComplete } from '@/utils/status';

export interface UsePipelineRunActionsOptions {
  runId: () => string;
  projectId: () => string | null;
  run: Ref<PipelineRunResp | undefined>;
  isActive: () => boolean;
  isCurrentContext: (projectId: string, currentRunId: string) => boolean;
  stopPolling: () => void;
  fetchOutputs: (silent?: boolean) => Promise<void>;
  closeLogDrawer: () => void;
  router: Router;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

export function usePipelineRunActions(options: UsePipelineRunActionsOptions) {
  const {
    runId: getRunId,
    projectId: getProjectId,
    run,
    isActive,
    isCurrentContext,
    stopPolling,
    fetchOutputs,
    closeLogDrawer,
    router,
    t,
    toast,
  } = options;

  const retrying = ref(false);
  const canceling = ref(false);
  const deleting = ref(false);
  const isCancelDialogOpen = ref(false);
  const cancelSubmitError = ref('');
  const isDeleteDialogOpen = ref(false);
  const deleteSubmitError = ref('');

  let retryRequestSeq = 0;
  let cancelRequestSeq = 0;
  let deleteRequestSeq = 0;

  async function handleRetry() {
    if (retrying.value || deleting.value) {
      return;
    }
    const projectId = getProjectId();
    const currentRunId = getRunId();
    if (!projectId || !currentRunId) {
      toast.error(t('pipelineRun.toast.selectProjectRequired'));
      return;
    }
    const requestSeq = ++retryRequestSeq;
    retrying.value = true;
    try {
      if (!(await ensureProjectExecutionReady(projectId, router, 'ci'))) {
        return;
      }
      if (requestSeq !== retryRequestSeq || !isCurrentContext(projectId, currentRunId)) {
        return;
      }
      const newRun = await pipelineRunApi.retry(projectId, currentRunId, {});
      if (requestSeq !== retryRequestSeq || !isCurrentContext(projectId, currentRunId)) {
        return;
      }
      toast.success(t('pipelineRun.toast.retrySuccess'));
      await router.push(projectPath(projectId, `/pipeline-run/${newRun.id}`));
    } catch (error) {
      if (requestSeq === retryRequestSeq && isCurrentContext(projectId, currentRunId)) {
        toast.error(error instanceof Error ? error.message : t('pipelineRun.toast.retryFailed'));
      }
    } finally {
      if (isActive() && requestSeq === retryRequestSeq) {
        retrying.value = false;
      }
    }
  }

  function openCancelDialog() {
    if (canceling.value) {
      return;
    }
    cancelSubmitError.value = '';
    isCancelDialogOpen.value = true;
  }

  function handleCancelDialogOpenChange(open: boolean) {
    if (!open && canceling.value) {
      return;
    }
    isCancelDialogOpen.value = open;
    if (!open) {
      cancelSubmitError.value = '';
    }
  }

  async function handleCancel() {
    if (canceling.value) {
      return;
    }
    const projectId = getProjectId();
    const currentRunId = getRunId();
    if (!projectId || !currentRunId) {
      cancelSubmitError.value = t('pipelineRun.toast.selectProjectRequired');
      return;
    }
    const requestSeq = ++cancelRequestSeq;
    cancelSubmitError.value = '';
    canceling.value = true;
    try {
      const updated = await pipelineRunApi.cancel(projectId, currentRunId, {});
      if (requestSeq !== cancelRequestSeq || !isCurrentContext(projectId, currentRunId)) {
        return;
      }
      run.value = updated;
      stopPolling();
      isCancelDialogOpen.value = false;
      toast.success(t('pipelineRun.toast.cancelSuccess'));
      if (isComplete(updated.status)) {
        void fetchOutputs(true);
      }
    } catch (error) {
      if (requestSeq === cancelRequestSeq && isCurrentContext(projectId, currentRunId)) {
        cancelSubmitError.value =
          error instanceof Error ? error.message : t('pipelineRun.toast.cancelFailed');
      }
    } finally {
      if (isActive() && requestSeq === cancelRequestSeq) {
        canceling.value = false;
      }
    }
  }

  function openDeleteDialog() {
    if (deleting.value || retrying.value) {
      return;
    }
    deleteSubmitError.value = '';
    isDeleteDialogOpen.value = true;
  }

  function handleDeleteDialogOpenChange(open: boolean) {
    if (!open && deleting.value) {
      return;
    }
    isDeleteDialogOpen.value = open;
    if (!open) {
      deleteSubmitError.value = '';
    }
  }

  async function handleDelete() {
    if (deleting.value || retrying.value) {
      return;
    }
    const projectId = getProjectId();
    const currentRunId = getRunId();
    if (!projectId || !currentRunId) {
      deleteSubmitError.value = t('pipelineRun.toast.selectProjectRequired');
      return;
    }
    const requestSeq = ++deleteRequestSeq;
    deleteSubmitError.value = '';
    deleting.value = true;
    try {
      await pipelineRunApi.delete(projectId, currentRunId);
      if (requestSeq !== deleteRequestSeq || !isCurrentContext(projectId, currentRunId)) {
        return;
      }
      stopPolling();
      closeLogDrawer();
      isDeleteDialogOpen.value = false;
      toast.success(t('pipelineRun.toast.deleteSuccess'));
      await router.replace(projectPath(projectId, '/pipeline-run'));
    } catch (error) {
      if (requestSeq === deleteRequestSeq && isCurrentContext(projectId, currentRunId)) {
        deleteSubmitError.value =
          error instanceof Error ? error.message : t('pipelineRun.toast.deleteFailed');
      }
    } finally {
      if (isActive() && requestSeq === deleteRequestSeq) {
        deleting.value = false;
      }
    }
  }

  function resetActions() {
    retryRequestSeq += 1;
    cancelRequestSeq += 1;
    deleteRequestSeq += 1;
    retrying.value = false;
    canceling.value = false;
    deleting.value = false;
    isCancelDialogOpen.value = false;
    cancelSubmitError.value = '';
    isDeleteDialogOpen.value = false;
    deleteSubmitError.value = '';
  }

  function disposeActions() {
    retryRequestSeq += 1;
    cancelRequestSeq += 1;
    deleteRequestSeq += 1;
  }

  return {
    retrying,
    canceling,
    deleting,
    isCancelDialogOpen,
    cancelSubmitError,
    isDeleteDialogOpen,
    deleteSubmitError,
    handleRetry,
    openCancelDialog,
    handleCancelDialogOpenChange,
    handleCancel,
    openDeleteDialog,
    handleDeleteDialogOpenChange,
    handleDelete,
    resetActions,
    disposeActions,
  };
}
