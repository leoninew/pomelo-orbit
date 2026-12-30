import { computed, ref } from 'vue';
import type { Router } from 'vue-router';
import { pipelineApi } from '@/api/pipeline/pipeline';
import type { useToast } from '@/composables/useToast';
import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
import type { PipelineStageNodeResp } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
import { projectPath } from '@/router/projectScope';
import type { PipelineImageOutput } from './components/PipelineImagePushCard.vue';
import { pipelineConfigurationRequests } from './pipelineVariables';

export interface UsePipelineDetailOptions {
  pipelineId: () => string;
  projectId: () => string | null;
  router: Router;
  t: (key: string, params?: Record<string, unknown>) => string;
  toast: ReturnType<typeof useToast>;
}

function isStageOutdated(stage: PipelineStageNodeResp) {
  return (
    stage.latest_template_stage_version !== undefined && stage.latest_template_stage_version > 0
  );
}

export function usePipelineDetail(options: UsePipelineDetailOptions) {
  const { pipelineId: getPipelineId, projectId: getProjectId, router, t, toast } = options;

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const pipeline = ref<PipelineResp>();
  const stagesView = ref<'list' | 'dag'>('list');

  let loadRequestSeq = 0;
  let active = true;

  function isActive(): boolean {
    return active;
  }

  const isTemplate = computed(() => pipeline.value?.kind === 'template');
  const hasApplicationBinding = computed(() =>
    Boolean(pipeline.value?.application_id && pipeline.value.application_name)
  );
  const orderedStages = computed(() =>
    [...(pipeline.value?.stage_nodes || [])].sort(
      (left, right) => left.sort_order - right.sort_order
    )
  );
  const imageOutputs = computed<PipelineImageOutput[]>(() =>
    orderedStages.value.flatMap((stage) =>
      stage.artifacts
        .filter((artifact) => artifact.collector === 'docker_image')
        .map((artifact) => ({ stage, artifact }))
    )
  );
  const outdatedStages = computed(() => orderedStages.value.filter(isStageOutdated));
  const versionStrategyLabel = computed(() =>
    pipeline.value?.version_fork_strategy === 'fixed'
      ? t('pipeline.versionStrategy.fixedWithLabel', {
          label: pipeline.value.fixed_version_label || '',
        })
      : pipeline.value?.version_fork_strategy === 'latest'
        ? t('pipeline.versionStrategy.latest')
        : t('pipeline.versionStrategy.unboundComponents')
  );
  const pipelineVariableRows = computed(() => pipeline.value?.variables ?? []);
  const pipelineCustomVariables = computed(() =>
    pipelineConfigurationRequests(pipelineVariableRows.value)
  );

  async function fetchPipeline() {
    const requestSeq = ++loadRequestSeq;
    const projectId = getProjectId();
    const currentPipelineId = getPipelineId();
    if (!projectId || !currentPipelineId) {
      pipeline.value = undefined;
      loadStatus.value = 'idle';
      return;
    }
    loadStatus.value = 'loading';
    try {
      const data = await pipelineApi.get(projectId, currentPipelineId);
      if (
        !active ||
        requestSeq !== loadRequestSeq ||
        getProjectId() !== projectId ||
        getPipelineId() !== currentPipelineId
      ) {
        return;
      }
      pipeline.value = data;
      loadStatus.value = 'success';
    } catch (reason) {
      if (
        !active ||
        requestSeq !== loadRequestSeq ||
        getProjectId() !== projectId ||
        getPipelineId() !== currentPipelineId
      ) {
        return;
      }
      loadStatus.value = 'error';
      toast.error(reason instanceof Error ? reason.message : t('pipeline.toast.loadFailed'));
      await router.push(projectPath(projectId, '/pipeline'));
    }
  }

  function goToPipelines() {
    const projectId = getProjectId();
    void router.push(projectId ? projectPath(projectId, '/pipeline') : '/projects');
  }

  async function handlePipelineTriggered(runId: string) {
    const projectId = getProjectId();
    if (!active || !projectId) {
      return;
    }
    await router.push(projectPath(projectId, `/pipeline-run/${runId}`));
  }

  function dispose() {
    active = false;
    loadRequestSeq += 1;
  }

  return {
    loadStatus,
    pipeline,
    stagesView,
    isTemplate,
    hasApplicationBinding,
    orderedStages,
    imageOutputs,
    outdatedStages,
    versionStrategyLabel,
    pipelineVariableRows,
    pipelineCustomVariables,
    isActive,
    fetchPipeline,
    goToPipelines,
    handlePipelineTriggered,
    dispose,
  };
}
