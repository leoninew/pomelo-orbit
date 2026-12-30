import { computed, ref, type ComputedRef, type Ref } from 'vue';
import type { Router } from 'vue-router';
import { pipelineApi } from '@/api/pipeline/pipeline';
import type { useToast } from '@/composables/useToast';
import type { VariableDeclarationReq, VariableResp } from '@/gen/proto/orbit/v1/common/common';
import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
import type { PipelineStageNodeResp } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
import { projectPath } from '@/router/projectScope';
import { editableVariableConfiguration } from '@/utils/variableDeclaration';
import { pipelineVariableRequestsWith, variableScopeKey } from './pipelineVariables';
import { usePipelineStageTemplateUpdate } from './usePipelineStageTemplateUpdate';

export interface UsePipelineDetailActionsOptions {
  pipelineId: () => string;
  projectId: () => string | null;
  pipeline: Ref<PipelineResp | undefined>;
  outdatedStages: ComputedRef<PipelineStageNodeResp[]>;
  pipelineCustomVariables: ComputedRef<VariableDeclarationReq[]>;
  isActive: () => boolean;
  fetchPipeline: () => Promise<void>;
  router: Router;
  t: (key: string, params?: Record<string, unknown>) => string;
  toast: ReturnType<typeof useToast>;
}

export function usePipelineDetailActions(options: UsePipelineDetailActionsOptions) {
  const {
    pipelineId: getPipelineId,
    projectId: getProjectId,
    pipeline,
    outdatedStages,
    pipelineCustomVariables,
    isActive,
    fetchPipeline,
    router,
    t,
    toast,
  } = options;

  const localSaving = ref(false);
  const infoBusy = ref(false);
  const stageBusy = ref(false);
  const imagePushBusy = ref(false);
  const runBusy = ref(false);
  const variableBusy = ref(false);
  const operating = computed(
    () =>
      localSaving.value ||
      infoBusy.value ||
      stageBusy.value ||
      imagePushBusy.value ||
      runBusy.value ||
      variableBusy.value
  );

  const infoOpen = ref(false);
  const stageOpen = ref(false);
  const editingStage = ref<PipelineStageNodeResp>();
  const runOpen = ref(false);
  const variableOpen = ref(false);
  const variableDialogMode = ref<'add' | 'edit' | 'override'>('add');
  const targetVariable = ref<VariableResp>();
  const deleteOpen = ref(false);
  const deleteError = ref('');

  const {
    updatingStages,
    updatedStageCount,
    stagesToUpdateCount,
    resetOutdatedUpdate,
    updateOutdatedStages,
    disposeOutdatedUpdate,
  } = usePipelineStageTemplateUpdate({
    pipelineId: getPipelineId,
    projectId: getProjectId,
    pipeline,
    outdatedStages,
    operating,
    localSaving,
    isActive,
    fetchPipeline,
    t,
    toast,
  });

  function closeOverlays() {
    infoOpen.value = false;
    stageOpen.value = false;
    editingStage.value = undefined;
    runOpen.value = false;
    variableOpen.value = false;
    targetVariable.value = undefined;
    deleteOpen.value = false;
    deleteError.value = '';
  }

  function openInfoDialog() {
    if (!pipeline.value || operating.value) {
      return;
    }
    infoOpen.value = true;
  }

  function openStageDialog(stage?: PipelineStageNodeResp) {
    if (operating.value) {
      return;
    }
    editingStage.value = stage;
    stageOpen.value = true;
  }

  function openRunDialog() {
    if (!pipeline.value?.repository_id || operating.value) {
      return;
    }
    runOpen.value = true;
  }

  function openAddVariableDialog() {
    if (operating.value) {
      return;
    }
    variableDialogMode.value = 'add';
    targetVariable.value = undefined;
    variableOpen.value = true;
  }

  function openEditVariableDialog(variable: VariableResp) {
    if (operating.value || !editableVariableConfiguration(variable)) {
      return;
    }
    variableDialogMode.value = 'edit';
    targetVariable.value = variable;
    variableOpen.value = true;
  }

  function openOverrideVariableDialog(variable: VariableResp) {
    if (
      operating.value ||
      variable.scope !== 'stage' ||
      !variable.stage_binding ||
      variable.configuration?.editable ||
      variable.stage_override?.editable
    ) {
      return;
    }
    variableDialogMode.value = 'override';
    targetVariable.value = variable;
    variableOpen.value = true;
  }

  async function deleteVariable(variable: VariableResp) {
    if (operating.value) {
      return;
    }
    const projectId = getProjectId();
    if (!projectId) {
      toast.error(t('pipeline.selectProjectFirst'));
      return;
    }
    const currentPipelineId = getPipelineId();
    localSaving.value = true;
    try {
      const updated = await pipelineApi.update(projectId, currentPipelineId, {
        variable_declarations: {
          items: pipelineVariableRequestsWith(
            pipelineCustomVariables.value,
            undefined,
            variableScopeKey(variable)
          ),
        },
      });
      if (!isActive() || getProjectId() !== projectId || getPipelineId() !== currentPipelineId) {
        return;
      }
      pipeline.value = updated;
      toast.success(t('pipeline.variableDialog.reset'));
    } catch (reason) {
      if (isActive()) {
        toast.error(
          reason instanceof Error ? reason.message : t('pipeline.variableDialog.resetFailed')
        );
      }
    } finally {
      if (isActive()) {
        localSaving.value = false;
      }
    }
  }

  async function removeStage(stage: PipelineStageNodeResp) {
    if (operating.value) {
      return;
    }
    const projectId = getProjectId();
    if (!projectId) {
      toast.error(t('pipeline.selectProjectFirst'));
      return;
    }
    const currentPipelineId = getPipelineId();
    localSaving.value = true;
    try {
      const updated = await pipelineApi.deleteStage(projectId, currentPipelineId, stage.id);
      if (!isActive() || getProjectId() !== projectId || getPipelineId() !== currentPipelineId) {
        return;
      }
      pipeline.value = updated;
      toast.success(t('pipeline.toast.stageDeleted'));
    } catch (reason) {
      if (isActive()) {
        toast.error(
          reason instanceof Error ? reason.message : t('pipeline.toast.deleteStageFailed')
        );
      }
    } finally {
      if (isActive()) {
        localSaving.value = false;
      }
    }
  }

  function goToInstantiation() {
    const projectId = getProjectId();
    if (operating.value || !projectId) {
      return;
    }
    void router.push({
      path: projectPath(projectId, '/pipeline'),
      query: { instantiate: getPipelineId() },
    });
  }

  function openDeleteDialog() {
    if (operating.value) {
      return;
    }
    deleteError.value = '';
    deleteOpen.value = true;
  }

  async function deletePipeline() {
    if (operating.value) {
      return;
    }
    deleteError.value = '';
    const projectId = getProjectId();
    const currentPipelineId = getPipelineId();
    if (!projectId) {
      deleteError.value = t('pipeline.selectProjectFirst');
      return;
    }
    localSaving.value = true;
    try {
      await pipelineApi.delete(projectId, currentPipelineId);
      if (!isActive() || getProjectId() !== projectId || getPipelineId() !== currentPipelineId) {
        return;
      }
      deleteOpen.value = false;
      toast.success(t('pipeline.toast.deleted'));
      await router.push(projectPath(projectId, '/pipeline'));
    } catch (reason) {
      if (isActive() && getProjectId() === projectId && getPipelineId() === currentPipelineId) {
        deleteError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.deleteFailed');
      }
    } finally {
      if (isActive()) {
        localSaving.value = false;
      }
    }
  }

  function dispose() {
    disposeOutdatedUpdate();
  }

  return {
    infoBusy,
    stageBusy,
    imagePushBusy,
    runBusy,
    variableBusy,
    operating,
    updatingStages,
    updatedStageCount,
    stagesToUpdateCount,
    infoOpen,
    stageOpen,
    editingStage,
    runOpen,
    variableOpen,
    variableDialogMode,
    targetVariable,
    deleteOpen,
    deleteError,
    closeOverlays,
    resetOutdatedUpdate,
    openInfoDialog,
    openStageDialog,
    openRunDialog,
    openAddVariableDialog,
    openEditVariableDialog,
    openOverrideVariableDialog,
    deleteVariable,
    removeStage,
    updateOutdatedStages,
    goToInstantiation,
    openDeleteDialog,
    deletePipeline,
    dispose,
  };
}
