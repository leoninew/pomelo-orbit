import { computed, ref } from 'vue';
import type { Router } from 'vue-router';
import { pipelineApi } from '@/api/pipeline/pipeline';
import { pipelineRunApi } from '@/api/pipeline_run/pipeline_run';
import type { useToast } from '@/composables/useToast';
import type { PipelineSnapshotResp } from '@/gen/proto/orbit/v1/pipeline/snapshot';
import type {
  ArtifactResp,
  PipelineRunOutputResp,
} from '@/gen/proto/orbit/v1/pipeline_run/artifact';
import type { PipelineRunResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_run';
import { projectPath } from '@/router/projectScope';
import { isComplete } from '@/utils/status';
import { delayAsync } from '@/utils/time';
import { isTerminalPipelineRunPollError } from './pipelineRunDetail';

export interface UsePipelineRunDetailOptions {
  runId: () => string;
  projectId: () => string | null;
  router: Router;
  t: (key: string, params?: Record<string, unknown>) => string;
  toast: ReturnType<typeof useToast>;
}

export function usePipelineRunDetail(options: UsePipelineRunDetailOptions) {
  const { runId: getRunId, projectId: getProjectId, router, t, toast } = options;

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const snapshotStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const snapshotError = ref('');
  const outputsStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const outputsError = ref('');

  const run = ref<PipelineRunResp>();
  const snapshot = ref<PipelineSnapshotResp>();
  const artifacts = ref<ArtifactResp[]>([]);
  const outputs = ref<PipelineRunOutputResp[]>([]);
  const isPolling = ref(false);

  let pollAbort: AbortController | null = null;
  let pollGeneration = 0;
  let runRequestSeq = 0;
  let snapshotRequestSeq = 0;
  let outputsRequestSeq = 0;
  let active = true;

  const runVariables = computed(() => run.value?.variables ?? []);
  const stageRuns = computed(() => run.value?.pipeline_stage_runs ?? []);

  function isActive() {
    return active;
  }

  function isCurrentContext(projectId: string, currentRunId: string) {
    return active && getProjectId() === projectId && getRunId() === currentRunId;
  }

  function isCurrentPoll(
    generation: number,
    signal: AbortSignal,
    boundProjectId: string,
    boundRunId: string
  ) {
    return (
      !signal.aborted &&
      generation === pollGeneration &&
      isCurrentContext(boundProjectId, boundRunId)
    );
  }

  function stopPolling() {
    pollGeneration += 1;
    pollAbort?.abort();
    pollAbort = null;
    isPolling.value = false;
  }

  async function fetchOutputs(silent = false, config?: { signal?: AbortSignal }) {
    const requestSeq = ++outputsRequestSeq;
    const projectId = getProjectId();
    const currentRunId = getRunId();
    if (!projectId || !currentRunId) {
      if (!silent) {
        outputsStatus.value = 'idle';
      }
      return;
    }
    if (!silent) {
      outputsStatus.value = 'loading';
      outputsError.value = '';
    }
    try {
      const resp = await pipelineRunApi.listOutputs(projectId, currentRunId, config);
      if (requestSeq !== outputsRequestSeq || !isCurrentContext(projectId, currentRunId)) {
        return;
      }
      artifacts.value = resp.artifacts;
      outputs.value = resp.outputs;
      outputsError.value = '';
      outputsStatus.value = 'success';
    } catch (reason) {
      if (requestSeq !== outputsRequestSeq || !isCurrentContext(projectId, currentRunId)) {
        return;
      }
      if (!silent) {
        outputsError.value =
          reason instanceof Error ? reason.message : t('pipelineRun.toast.loadOutputsFailed');
        outputsStatus.value = 'error';
      }
    }
  }

  function startPolling() {
    const boundProjectId = getProjectId();
    const boundRunId = getRunId();
    if (!active || !boundProjectId || !boundRunId || !run.value || isComplete(run.value.status)) {
      return;
    }
    stopPolling();
    const generation = ++pollGeneration;
    const controller = new AbortController();
    const { signal } = controller;
    pollAbort = controller;
    isPolling.value = true;
    void (async () => {
      while (isCurrentPoll(generation, signal, boundProjectId, boundRunId)) {
        await delayAsync(2000, signal);
        if (!isCurrentPoll(generation, signal, boundProjectId, boundRunId)) {
          break;
        }
        try {
          const updatedRun = await pipelineRunApi.get(boundProjectId, boundRunId, { signal });
          if (!isCurrentPoll(generation, signal, boundProjectId, boundRunId)) {
            break;
          }
          run.value = updatedRun;
          await fetchOutputs(true, { signal });
          if (
            !isCurrentPoll(generation, signal, boundProjectId, boundRunId) ||
            isComplete(updatedRun.status)
          ) {
            break;
          }
        } catch (err: unknown) {
          if (
            !isCurrentPoll(generation, signal, boundProjectId, boundRunId) ||
            isTerminalPipelineRunPollError(err)
          ) {
            break;
          }
        }
      }
      if (active && generation === pollGeneration) {
        pollAbort = null;
        isPolling.value = false;
      }
    })();
  }

  function togglePolling() {
    if (isPolling.value) {
      stopPolling();
    } else {
      startPolling();
    }
  }

  async function fetchRun(): Promise<PipelineRunResp | undefined> {
    const requestSeq = ++runRequestSeq;
    const projectId = getProjectId();
    const currentRunId = getRunId();
    if (!projectId || !currentRunId) {
      loadStatus.value = 'idle';
      return undefined;
    }
    loadStatus.value = 'loading';
    try {
      const data = await pipelineRunApi.get(projectId, currentRunId);
      if (requestSeq !== runRequestSeq || !isCurrentContext(projectId, currentRunId)) {
        return undefined;
      }
      run.value = data;
      loadStatus.value = 'success';
      return data;
    } catch {
      if (requestSeq !== runRequestSeq || !isCurrentContext(projectId, currentRunId)) {
        return undefined;
      }
      loadStatus.value = 'error';
      toast.error(t('pipelineRun.toast.loadDetailFailed'));
      await router.push(projectPath(projectId, '/pipeline-run'));
      return undefined;
    }
  }

  async function fetchSnapshot(snapshotId: string) {
    const requestSeq = ++snapshotRequestSeq;
    const projectId = getProjectId();
    const currentRunId = getRunId();
    if (!projectId || !currentRunId || !snapshotId) {
      snapshotStatus.value = 'idle';
      return;
    }
    snapshotStatus.value = 'loading';
    snapshotError.value = '';
    try {
      const data = await pipelineApi.getSnapshot(projectId, snapshotId);
      if (requestSeq !== snapshotRequestSeq || !isCurrentContext(projectId, currentRunId)) {
        return;
      }
      snapshot.value = data;
      snapshotStatus.value = 'success';
    } catch (reason) {
      if (requestSeq !== snapshotRequestSeq || !isCurrentContext(projectId, currentRunId)) {
        return;
      }
      snapshotError.value =
        reason instanceof Error ? reason.message : t('pipelineRun.toast.loadSnapshotFailed');
      snapshotStatus.value = 'error';
    }
  }

  function retryFetchSnapshot() {
    if (run.value?.snapshot_id) {
      void fetchSnapshot(run.value.snapshot_id);
    }
  }

  function goToPipelineRuns() {
    const projectId = getProjectId();
    void router.push(projectId ? projectPath(projectId, '/pipeline-run') : '/projects');
  }

  function investigateRun(currentRun: PipelineRunResp) {
    const projectId = getProjectId();
    if (!projectId) {
      return;
    }
    void router.push({
      path: projectPath(projectId, '/assistant'),
      query: {
        scope: 'ci',
        readonly: '1',
        prompt: t('assistant.investigatePipelineRunPrompt', {
          runId: currentRun.id,
          pipelineName: currentRun.pipeline_name,
          status: currentRun.status,
        }),
      },
    });
  }

  function resetData() {
    stopPolling();
    snapshotRequestSeq += 1;
    outputsRequestSeq += 1;
    run.value = undefined;
    snapshot.value = undefined;
    snapshotStatus.value = 'idle';
    snapshotError.value = '';
    artifacts.value = [];
    outputs.value = [];
    outputsStatus.value = 'idle';
    outputsError.value = '';
  }

  async function loadRun() {
    const projectId = getProjectId();
    const currentRunId = getRunId();
    if (!projectId || !currentRunId) {
      runRequestSeq += 1;
      loadStatus.value = 'idle';
      return;
    }
    const currentRun = await fetchRun();
    if (!currentRun || !isCurrentContext(projectId, currentRunId)) {
      return;
    }
    await Promise.all([
      currentRun.snapshot_id ? fetchSnapshot(currentRun.snapshot_id) : Promise.resolve(),
      fetchOutputs(false),
    ]);
    if (isCurrentContext(projectId, currentRunId) && run.value && !isComplete(run.value.status)) {
      startPolling();
    }
  }

  function dispose() {
    active = false;
    runRequestSeq += 1;
    snapshotRequestSeq += 1;
    outputsRequestSeq += 1;
    stopPolling();
  }

  return {
    loadStatus,
    snapshotStatus,
    snapshotError,
    outputsStatus,
    outputsError,
    run,
    snapshot,
    artifacts,
    outputs,
    isPolling,
    runVariables,
    stageRuns,
    isActive,
    isCurrentContext,
    stopPolling,
    togglePolling,
    fetchOutputs,
    retryFetchSnapshot,
    goToPipelineRuns,
    investigateRun,
    resetData,
    loadRun,
    dispose,
  };
}
