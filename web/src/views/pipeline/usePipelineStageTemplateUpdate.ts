import { ref, type ComputedRef, type Ref } from 'vue';
import { pipelineApi } from '@/api/pipeline/pipeline';
import type { useToast } from '@/composables/useToast';
import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
import type { PipelineStageNodeResp } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';

export interface UsePipelineStageTemplateUpdateOptions {
  pipelineId: () => string;
  projectId: () => string | null;
  pipeline: Ref<PipelineResp | undefined>;
  outdatedStages: ComputedRef<PipelineStageNodeResp[]>;
  operating: ComputedRef<boolean>;
  localSaving: Ref<boolean>;
  isActive: () => boolean;
  fetchPipeline: () => Promise<void>;
  t: (key: string, params?: Record<string, unknown>) => string;
  toast: ReturnType<typeof useToast>;
}

export function usePipelineStageTemplateUpdate(options: UsePipelineStageTemplateUpdateOptions) {
  const {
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
  } = options;

  const updatingStages = ref(false);
  const updatedStageCount = ref(0);
  const stagesToUpdateCount = ref(0);

  let outdatedUpdateSeq = 0;

  function resetOutdatedUpdate() {
    outdatedUpdateSeq += 1;
    updatingStages.value = false;
    updatedStageCount.value = 0;
    stagesToUpdateCount.value = 0;
  }

  async function updateOutdatedStages() {
    const stages = [...outdatedStages.value];
    if (stages.length === 0 || operating.value) {
      return;
    }
    const projectId = getProjectId();
    const currentPipelineId = getPipelineId();
    if (!projectId || !currentPipelineId) {
      toast.error(t('pipeline.selectProjectFirst'));
      return;
    }

    const updateSeq = ++outdatedUpdateSeq;
    const isCurrentContext = () =>
      isActive() &&
      updateSeq === outdatedUpdateSeq &&
      getProjectId() === projectId &&
      getPipelineId() === currentPipelineId;

    let skippedCount = 0;
    let shouldRefetch = false;
    updatingStages.value = true;
    updatedStageCount.value = 0;
    stagesToUpdateCount.value = stages.length;
    localSaving.value = true;
    try {
      for (const stage of stages) {
        if (!isCurrentContext()) {
          return;
        }
        const preview = await pipelineApi.previewStageTemplateUpdate(
          projectId,
          currentPipelineId,
          stage.id
        );
        if (!isCurrentContext()) {
          return;
        }
        if (!preview.available) {
          skippedCount += 1;
          updatedStageCount.value += 1;
          shouldRefetch = true;
          continue;
        }
        const updated = await pipelineApi.updateStageTemplate(
          projectId,
          currentPipelineId,
          stage.id,
          {
            expected_source_template_stage_version: preview.expected_source_template_stage_version,
            target_template_stage_version: preview.target_template_stage_version,
          }
        );
        if (!isCurrentContext()) {
          return;
        }
        pipeline.value = updated;
        updatedStageCount.value += 1;
      }
      if (!isCurrentContext()) {
        return;
      }
      const updatedCount = stages.length - skippedCount;
      toast.success(
        skippedCount > 0
          ? t('pipeline.toast.stagesUpdatedWithSkipped', {
              updated: updatedCount,
              skipped: skippedCount,
            })
          : t('pipeline.toast.stagesUpdated', { count: updatedCount })
      );
    } catch (reason) {
      if (!isCurrentContext()) {
        return;
      }
      shouldRefetch = true;
      const completedCount = updatedStageCount.value - skippedCount;
      toast.error(
        `${reason instanceof Error ? reason.message : t('pipeline.toast.updateStagesFailed')}${
          completedCount > 0
            ? t('pipeline.toast.updateStagesPartialSuffix', { count: completedCount })
            : ''
        }`
      );
    } finally {
      if (isActive() && updateSeq === outdatedUpdateSeq) {
        updatingStages.value = false;
        updatedStageCount.value = 0;
        stagesToUpdateCount.value = 0;
        localSaving.value = false;
      }
      if (shouldRefetch && isCurrentContext()) {
        await fetchPipeline();
      }
    }
  }

  function disposeOutdatedUpdate() {
    outdatedUpdateSeq += 1;
  }

  return {
    updatingStages,
    updatedStageCount,
    stagesToUpdateCount,
    resetOutdatedUpdate,
    updateOutdatedStages,
    disposeOutdatedUpdate,
  };
}
