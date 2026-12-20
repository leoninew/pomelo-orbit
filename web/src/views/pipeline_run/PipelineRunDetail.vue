<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="t('pipelineRun.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="run?.status === 'faulted'"
          type="button"
          :disabled="retrying || deleting"
          class="app-button-primary"
          @click="handleRetry"
        >
          <RotateCcw class="size-4" />
          {{ t('pipelineRun.retry') }}
        </button>
        <button
          v-if="run && !isComplete(run.status)"
          type="button"
          :disabled="canceling"
          class="app-button-destructive"
          @click="openCancelDialog"
        >
          <X class="size-4" />
          {{ t('common.cancel') }}
        </button>
        <button
          v-if="run && isComplete(run.status)"
          type="button"
          :disabled="deleting || retrying"
          class="app-button-danger"
          @click="openDeleteDialog"
        >
          <Trash2 class="size-4" />
          {{ t('common.delete') }}
        </button>
        <button
          v-if="run && !isComplete(run.status)"
          type="button"
          class="app-button"
          :aria-pressed="isPolling"
          @click="togglePolling"
        >
          <Loader2 class="size-4" :class="isPolling ? 'animate-spin' : ''" />
          {{ isPolling ? t('pipelineRun.autoRefreshing') : t('pipelineRun.refreshPaused') }}
        </button>
        <button
          v-if="canReadAssistant && run && run.id === runId"
          type="button"
          class="app-button"
          @click="investigateRun(run)"
        >
          {{ t('assistant.investigateWithAI') }}
        </button>
        <button type="button" class="app-button" @click="goToPipelineRuns">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loadStatus === 'loading'" size="section" />

    <div v-else-if="run" class="flex flex-col gap-4">
      <DetailInfoCard :title="t('pipelineRun.basicInfo')">
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('pipelineRun.fields.runId') }}</dt>
            <dd class="break-all">{{ run.id }}</dd>
          </div>
          <div>
            <dt>{{ t('pipelineRun.fields.pipeline') }}</dt>
            <dd>
              <router-link
                :to="
                  projectStore.activeProjectId
                    ? projectPath(projectStore.activeProjectId, `/pipeline/${run.pipeline_id}`)
                    : '/projects'
                "
                class="app-link"
              >
                {{ run.pipeline_name }}
              </router-link>
            </dd>
          </div>
          <div>
            <dt>{{ t('pipelineRun.fields.repository') }}</dt>
            <dd>
              <router-link
                :to="
                  projectStore.activeProjectId
                    ? projectPath(projectStore.activeProjectId, `/repository/${run.repository_id}`)
                    : '/projects'
                "
                class="app-link"
              >
                {{ run.repository_name }}
              </router-link>
            </dd>
          </div>
          <div>
            <dt>{{ t('pipelineRun.fields.triggerBranch') }}</dt>
            <dd>{{ run.repository_ref }}</dd>
          </div>
          <div>
            <dt>{{ t('common.status') }}</dt>
            <dd>
              <AppBadge variant="status" :tone="pipelineStatusTone">
                {{ run.status }}
              </AppBadge>
            </dd>
          </div>
          <div>
            <dt>{{ t('pipelineRun.fields.configVersion') }}</dt>
            <dd>
              <AppBadge>v{{ run.pipeline_version }}</AppBadge>
            </dd>
          </div>
          <div v-if="run.started_at">
            <dt>{{ t('pipelineRun.fields.startTime') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(run.started_at) }}</dd>
          </div>
          <div>
            <dt>{{ t('common.createdAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(run.created_at) }}</dd>
          </div>
          <div v-if="run.started_at && run.finished_at">
            <dt>{{ t('pipelineRun.fields.duration') }}</dt>
            <dd class="text-muted-foreground">
              {{ formatDuration(run.started_at, run.finished_at) }}
            </dd>
          </div>
          <div v-if="run.error_message" class="sm:col-span-2">
            <dt>{{ t('pipelineRun.fields.errorMessage') }}</dt>
            <dd class="app-code-content whitespace-pre-wrap break-words text-destructive">
              {{ run.error_message }}
            </dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard :title="t('pipelineRun.executionConfig')">
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('pipelineRun.fields.triggerType') }}</dt>
            <dd>
              <AppBadge variant="pill">{{ run.trigger }}</AppBadge>
            </dd>
          </div>
          <div v-if="run.environment_id">
            <dt>{{ t('pipelineRun.fields.executionEnvironment') }}</dt>
            <dd>
              <router-link
                :to="
                  projectStore.activeProjectId
                    ? projectPath(projectStore.activeProjectId, '/environment')
                    : '/projects'
                "
                class="app-link"
              >
                {{ t('nav.environment') }}
              </router-link>
              <span v-if="run.environment_target_type" class="text-muted-foreground">
                · {{ t(`project.environment.targetTypes.${run.environment_target_type}`) }}
              </span>
            </dd>
          </div>
          <div>
            <dt>{{ t('pipelineRun.fields.snapshot') }}</dt>
            <dd>
              <router-link
                :to="
                  projectStore.activeProjectId
                    ? projectPath(
                        projectStore.activeProjectId,
                        `/pipeline/snapshot/${run.snapshot_id}`
                      )
                    : '/projects'
                "
                class="app-link break-all"
              >
                {{ run.snapshot_id }}
              </router-link>
            </dd>
          </div>
          <div v-if="run.retry_of">
            <dt>{{ t('pipelineRun.fields.retryOf') }}</dt>
            <dd>
              <router-link
                :to="
                  projectStore.activeProjectId
                    ? projectPath(projectStore.activeProjectId, `/pipeline-run/${run.retry_of}`)
                    : '/projects'
                "
                class="app-link break-all"
              >
                {{ run.retry_of }}
              </router-link>
            </dd>
          </div>
        </dl>
      </DetailInfoCard>

      <PipelineRunStagesCard
        :context-key="contextKey"
        :snapshot="snapshot"
        :snapshot-status="snapshotStatus"
        :snapshot-error="snapshotError"
        :stage-runs="stageRuns"
        :archive-targets="run.archive_targets"
        @retry-snapshot="retryFetchSnapshot"
        @view-stage-log="openLogDrawer"
      />

      <DetailInfoCard :title="t('pipelineRun.variableSnapshot')">
        <VariableDeclarationsTable :variables="runVariables" :readonly="true" />
      </DetailInfoCard>

      <PipelineRunOutputsSection
        :project-id="projectStore.activeProjectId ?? ''"
        :context-key="contextKey"
        :artifacts="artifacts"
        :outputs="outputs"
        :outputs-status="outputsStatus"
        :outputs-error="outputsError"
        @retry-outputs="fetchOutputs(false)"
      />
    </div>

    <LogDrawer
      :open="showLogsDrawer"
      :title="`${currentStageRun?.stage_name ?? ''} - ${t('pipelineRun.log')}`"
      :state="stageLogState"
      @update:open="showLogsDrawer = $event"
    />

    <PipelineRunActionDialogs
      :cancel-open="isCancelDialogOpen"
      :delete-open="isDeleteDialogOpen"
      :run-id="runId"
      :canceling="canceling"
      :deleting="deleting"
      :cancel-error="cancelSubmitError"
      :delete-error="deleteSubmitError"
      @update:cancel-open="handleCancelDialogOpenChange"
      @update:delete-open="handleDeleteDialogOpenChange"
      @confirm-cancel="handleCancel"
      @confirm-delete="handleDelete"
    />
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, Loader2, RotateCcw, Trash2, X } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { pipelineApi } from '@/api/pipeline/pipeline';
  import { pipelineRunApi } from '@/api/pipeline_run/pipeline_run';
  import LogDrawer from '@/components/log/LogDrawer.vue';
  import VariableDeclarationsTable from '@/components/pipeline/VariableDeclarationsTable.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { provideLogStreamCache, useLogStream } from '@/composables/useLogStream';
  import { useToast } from '@/composables/useToast';
  import { PERMISSIONS } from '@/constants/permissions';
  import type { PipelineSnapshotResp } from '@/gen/proto/orbit/v1/pipeline/snapshot';
  import type {
    ArtifactResp,
    PipelineRunOutputResp,
  } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
  import type { PipelineRunResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_run';
  import type { PipelineStageRunResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_stage_run';
  import { ensureProjectExecutionReady } from '@/router/projectReadiness';
  import { useAuthStore } from '@/stores/auth';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { isComplete, statusTone } from '@/utils/status';
  import { delayAsync, formatDuration, formatTime } from '@/utils/time';
  import PipelineRunActionDialogs from './components/PipelineRunActionDialogs.vue';
  import PipelineRunOutputsSection from './components/PipelineRunOutputsSection.vue';
  import PipelineRunStagesCard from './components/PipelineRunStagesCard.vue';
  import { isTerminalPipelineRunPollError } from './pipelineRunDetail';

  const route = useRoute();
  const router = useRouter();
  const runId = computed(() => String(route.params.id ?? ''));
  const { t } = useI18n();
  const toast = useToast();
  const authStore = useAuthStore();
  const canReadAssistant = computed(() => authStore.hasPermission(PERMISSIONS.DIALOGUE_READ));
  const projectStore = useProjectStore();

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const snapshotStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const snapshotError = ref('');
  const outputsStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const outputsError = ref('');
  const retrying = ref(false);
  const canceling = ref(false);
  const deleting = ref(false);

  const run = ref<PipelineRunResp>();
  const snapshot = ref<PipelineSnapshotResp>();
  const artifacts = ref<ArtifactResp[]>([]);
  const outputs = ref<PipelineRunOutputResp[]>([]);
  const currentStageRunResp = ref<PipelineStageRunResp>();
  const showLogsDrawer = ref(false);
  const isCancelDialogOpen = ref(false);
  const cancelSubmitError = ref('');
  const isDeleteDialogOpen = ref(false);
  const deleteSubmitError = ref('');
  const isPolling = ref(false);

  let pollAbort: AbortController | null = null;
  let pollGeneration = 0;
  let runRequestSeq = 0;
  let snapshotRequestSeq = 0;
  let outputsRequestSeq = 0;
  let retryRequestSeq = 0;
  let cancelRequestSeq = 0;
  let deleteRequestSeq = 0;
  let active = true;

  const contextKey = computed(() => `${projectStore.activeProjectId ?? ''}:${runId.value}`);
  const logCache = provideLogStreamCache(() => contextKey.value);
  const stageLogResource = computed(() => {
    const projectId = projectStore.activeProjectId;
    const currentRun = run.value;
    const stageRun = currentStageRunResp.value;
    if (
      !projectId ||
      !currentRun ||
      !stageRun ||
      currentRun.id !== runId.value ||
      stageRun.pipeline_run_id !== runId.value
    ) {
      return undefined;
    }
    return {
      projectId,
      path: `/api/pipeline-run/${runId.value}/stage/${stageRun.id}/log/stream`,
      kind: 'file' as const,
    };
  });
  const { state: stageLogState } = useLogStream(stageLogResource, showLogsDrawer);

  const runVariables = computed(() => run.value?.variables ?? []);
  const stageRuns = computed(() => run.value?.pipeline_stage_runs ?? []);
  const currentStageRun = computed(
    () =>
      stageRuns.value.find((stageRun) => stageRun.id === currentStageRunResp.value?.id) ??
      currentStageRunResp.value
  );
  const pipelineStatusTone = computed(() => (run.value ? statusTone(run.value.status) : 'default'));

  function isCurrentContext(projectId: string, currentRunId: string) {
    return active && projectStore.activeProjectId === projectId && runId.value === currentRunId;
  }

  function openLogDrawer(stageRun: PipelineStageRunResp) {
    currentStageRunResp.value = stageRun;
    showLogsDrawer.value = true;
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

  function startPolling() {
    const boundProjectId = projectStore.activeProjectId;
    const boundRunId = runId.value;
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
    const projectId = projectStore.activeProjectId;
    const currentRunId = runId.value;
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
    const projectId = projectStore.activeProjectId;
    const currentRunId = runId.value;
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

  async function fetchOutputs(silent = false, config?: { signal?: AbortSignal }) {
    const requestSeq = ++outputsRequestSeq;
    const projectId = projectStore.activeProjectId;
    const currentRunId = runId.value;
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

  function goToPipelineRuns() {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, '/pipeline-run') : '/projects');
  }

  function investigateRun(currentRun: PipelineRunResp) {
    const projectId = projectStore.activeProjectId;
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

  async function handleRetry() {
    if (retrying.value || deleting.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const currentRunId = runId.value;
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
      if (active && requestSeq === retryRequestSeq) {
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
    const projectId = projectStore.activeProjectId;
    const currentRunId = runId.value;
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
      if (active && requestSeq === cancelRequestSeq) {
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
    const projectId = projectStore.activeProjectId;
    const currentRunId = runId.value;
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
      showLogsDrawer.value = false;
      isDeleteDialogOpen.value = false;
      toast.success(t('pipelineRun.toast.deleteSuccess'));
      await router.replace(projectPath(projectId, '/pipeline-run'));
    } catch (error) {
      if (requestSeq === deleteRequestSeq && isCurrentContext(projectId, currentRunId)) {
        deleteSubmitError.value =
          error instanceof Error ? error.message : t('pipelineRun.toast.deleteFailed');
      }
    } finally {
      if (active && requestSeq === deleteRequestSeq) {
        deleting.value = false;
      }
    }
  }

  function resetState() {
    stopPolling();
    snapshotRequestSeq += 1;
    outputsRequestSeq += 1;
    retryRequestSeq += 1;
    cancelRequestSeq += 1;
    deleteRequestSeq += 1;
    retrying.value = false;
    canceling.value = false;
    deleting.value = false;
    logCache.clear();
    showLogsDrawer.value = false;
    currentStageRunResp.value = undefined;
    run.value = undefined;
    snapshot.value = undefined;
    snapshotStatus.value = 'idle';
    snapshotError.value = '';
    artifacts.value = [];
    outputs.value = [];
    outputsStatus.value = 'idle';
    outputsError.value = '';
    isCancelDialogOpen.value = false;
    cancelSubmitError.value = '';
    isDeleteDialogOpen.value = false;
    deleteSubmitError.value = '';
  }

  async function init() {
    resetState();
    const projectId = projectStore.activeProjectId;
    const currentRunId = runId.value;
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

  watch(
    () => [runId.value, projectStore.activeProjectId] as const,
    () => {
      void init();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    runRequestSeq += 1;
    snapshotRequestSeq += 1;
    outputsRequestSeq += 1;
    retryRequestSeq += 1;
    cancelRequestSeq += 1;
    deleteRequestSeq += 1;
    stopPolling();
  });
</script>
