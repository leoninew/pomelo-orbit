<template>
  <div class="flex flex-col gap-4">
    <PipelineRunDetailHeader
      :run="detail.run"
      :run-id="runId"
      :retrying="actions.retrying"
      :canceling="actions.canceling"
      :deleting="actions.deleting"
      :is-polling="detail.isPolling"
      :can-read-assistant="canReadAssistant"
      @retry="actions.handleRetry"
      @cancel="actions.openCancelDialog"
      @delete="actions.openDeleteDialog"
      @toggle-polling="detail.togglePolling"
      @investigate="detail.investigateRun"
      @back="detail.goToPipelineRuns"
    />

    <AppLoadingState v-if="detail.loadStatus === 'loading'" size="section" />

    <div v-else-if="detail.run" class="flex flex-col gap-4">
      <PipelineRunInfoCards :run="detail.run" :project-id="projectStore.activeProjectId" />

      <PipelineRunStagesCard
        :context-key="contextKey"
        :snapshot="detail.snapshot"
        :snapshot-status="detail.snapshotStatus"
        :snapshot-error="detail.snapshotError"
        :stage-runs="detail.stageRuns"
        :archive-targets="detail.run.archive_targets"
        @retry-snapshot="detail.retryFetchSnapshot"
        @view-stage-log="openLogDrawer"
      />

      <DetailInfoCard :title="t('pipelineRun.variableSnapshot')">
        <VariableDeclarationsTable :variables="detail.runVariables" :readonly="true" />
      </DetailInfoCard>

      <PipelineRunOutputsSection
        :project-id="projectStore.activeProjectId ?? ''"
        :context-key="contextKey"
        :artifacts="detail.artifacts"
        :outputs="detail.outputs"
        :outputs-status="detail.outputsStatus"
        :outputs-error="detail.outputsError"
        @retry-outputs="detail.fetchOutputs(false)"
      />
    </div>

    <LogDrawer
      :open="showLogsDrawer"
      :title="`${currentStageRun?.stage_name ?? ''} - ${t('pipelineRun.log')}`"
      :state="stageLogState"
      @update:open="showLogsDrawer = $event"
    />

    <PipelineRunActionDialogs
      :cancel-open="actions.isCancelDialogOpen"
      :delete-open="actions.isDeleteDialogOpen"
      :run-id="runId"
      :canceling="actions.canceling"
      :deleting="actions.deleting"
      :cancel-error="actions.cancelSubmitError"
      :delete-error="actions.deleteSubmitError"
      @update:cancel-open="actions.handleCancelDialogOpenChange"
      @update:delete-open="actions.handleDeleteDialogOpenChange"
      @confirm-cancel="actions.handleCancel"
      @confirm-delete="actions.handleDelete"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import LogDrawer from '@/components/log/LogDrawer.vue';
  import VariableDeclarationsTable from '@/components/pipeline/VariableDeclarationsTable.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import { provideLogStreamCache, useLogStream } from '@/composables/useLogStream';
  import { useToast } from '@/composables/useToast';
  import { PERMISSIONS } from '@/constants/permissions';
  import type { PipelineStageRunResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_stage_run';
  import { useAuthStore } from '@/stores/auth';
  import { useProjectStore } from '@/stores/project';
  import PipelineRunActionDialogs from './components/PipelineRunActionDialogs.vue';
  import PipelineRunDetailHeader from './components/PipelineRunDetailHeader.vue';
  import PipelineRunInfoCards from './components/PipelineRunInfoCards.vue';
  import PipelineRunOutputsSection from './components/PipelineRunOutputsSection.vue';
  import PipelineRunStagesCard from './components/PipelineRunStagesCard.vue';
  import { usePipelineRunActions } from './usePipelineRunActions';
  import { usePipelineRunDetail } from './usePipelineRunDetail';

  const route = useRoute();
  const router = useRouter();
  const runId = computed(() => String(route.params.id ?? ''));
  const { t } = useI18n();
  const toast = useToast();
  const authStore = useAuthStore();
  const canReadAssistant = computed(() => authStore.hasPermission(PERMISSIONS.DIALOGUE_READ));
  const projectStore = useProjectStore();

  const currentStageRunResp = ref<PipelineStageRunResp>();
  const showLogsDrawer = ref(false);

  const detailState = usePipelineRunDetail({
    runId: () => runId.value,
    projectId: () => projectStore.activeProjectId,
    router,
    t,
    toast,
  });
  const detail = reactive(detailState);

  const contextKey = computed(() => `${projectStore.activeProjectId ?? ''}:${runId.value}`);
  const logCache = provideLogStreamCache(() => contextKey.value);
  const stageLogResource = computed(() => {
    const projectId = projectStore.activeProjectId;
    const currentRun = detail.run;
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

  const currentStageRun = computed(
    () =>
      detail.stageRuns.find((stageRun) => stageRun.id === currentStageRunResp.value?.id) ??
      currentStageRunResp.value
  );

  function openLogDrawer(stageRun: PipelineStageRunResp) {
    currentStageRunResp.value = stageRun;
    showLogsDrawer.value = true;
  }

  const actions = reactive(
    usePipelineRunActions({
      runId: () => runId.value,
      projectId: () => projectStore.activeProjectId,
      run: detailState.run,
      isActive: detailState.isActive,
      isCurrentContext: detailState.isCurrentContext,
      stopPolling: detailState.stopPolling,
      fetchOutputs: detailState.fetchOutputs,
      closeLogDrawer: () => {
        showLogsDrawer.value = false;
      },
      router,
      t,
      toast,
    })
  );

  function resetState() {
    detail.resetData();
    actions.resetActions();
    logCache.clear();
    showLogsDrawer.value = false;
    currentStageRunResp.value = undefined;
  }

  async function init() {
    resetState();
    await detail.loadRun();
  }

  watch(
    () => [runId.value, projectStore.activeProjectId] as const,
    () => {
      void init();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    detail.dispose();
    actions.disposeActions();
  });
</script>
