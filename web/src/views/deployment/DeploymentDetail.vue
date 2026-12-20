<template>
  <div class="flex h-full min-h-0 flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="t('deployment.detail.title')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="deployment && !isCompleteDeployment"
          type="button"
          class="app-icon-button size-9"
          :title="t(isAutoRefreshing ? 'logs.pauseDetailRefresh' : 'logs.resumeDetailRefresh')"
          :aria-label="t(isAutoRefreshing ? 'logs.pauseDetailRefresh' : 'logs.resumeDetailRefresh')"
          :aria-pressed="isAutoRefreshing"
          @click="toggleAutoRefresh"
        >
          <Loader2 class="size-4" :class="isAutoRefreshing ? 'animate-spin' : ''" />
        </button>
        <button
          v-if="isCancelable"
          type="button"
          class="app-button-danger"
          :disabled="isCancelling"
          @click="openCancelDialog"
        >
          <X class="size-4" />
          {{ t('common.cancel') }}
        </button>
        <button
          v-if="deployment && isCompleteDeployment"
          type="button"
          class="app-button-danger"
          :disabled="isDeleting"
          @click="openDeleteDialog"
        >
          <Trash2 class="size-4" />
          {{ t('common.delete') }}
        </button>
        <button
          v-if="canReadAssistant && deployment && deployment.id === deploymentId"
          type="button"
          class="app-button"
          @click="investigateDeployment(deployment)"
        >
          {{ t('assistant.investigateWithAI') }}
        </button>
        <button type="button" class="app-button" @click="goBack">
          <ArrowLeft class="size-4" />
          {{ backButtonText }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loadStatus === 'loading'" size="section" />

    <div v-else-if="deployment" class="flex min-h-0 flex-1 flex-col gap-4">
      <DetailInfoCard class="shrink-0" :title="t('deployment.detail.sections.overview')">
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('deployment.fields.deploymentId') }}</dt>
            <dd class="break-all">{{ deploymentId }}</dd>
          </div>
          <div>
            <dt>{{ t('deployment.fields.service') }}</dt>
            <dd v-if="deployment.service_id">
              <router-link
                :to="
                  projectStore.activeProjectId
                    ? projectPath(projectStore.activeProjectId, `/service/${deployment.service_id}`)
                    : '/projects'
                "
                class="app-link"
              >
                {{ serviceLabel }}
              </router-link>
            </dd>
            <dd v-else class="text-muted-foreground">-</dd>
          </div>
          <div>
            <dt>{{ t('common.status') }}</dt>
            <dd>
              <AppBadge variant="status" :tone="deploymentStatusTone">
                {{ deployment.status }}
              </AppBadge>
            </dd>
          </div>
          <div v-if="deployment.started_at">
            <dt>{{ t('deployment.fields.startTime') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(deployment.started_at) }}</dd>
          </div>
          <div v-if="deployment.finished_at">
            <dt>{{ t('deployment.fields.finishTime') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(deployment.finished_at) }}</dd>
          </div>
          <div v-if="deployment.started_at && deployment.finished_at">
            <dt>{{ t('deployment.fields.duration') }}</dt>
            <dd class="text-muted-foreground">
              {{ formatDuration(deployment.started_at, deployment.finished_at) }}
            </dd>
          </div>
          <div v-if="deployment.error_message" class="sm:col-span-2">
            <dt>{{ t('deployment.fields.errorMessage') }}</dt>
            <dd class="text-destructive">
              <pre class="app-code-content whitespace-pre-wrap break-words">{{
                deployment.error_message
              }}</pre>
            </dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard class="shrink-0" :title="t('deployment.detail.sections.executionConfig')">
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('deployment.fields.operationType') }}</dt>
            <dd>
              <AppBadge variant="pill">{{ deployment.operation_type }}</AppBadge>
            </dd>
          </div>
          <div>
            <dt>{{ t('deployment.fields.triggerType') }}</dt>
            <dd>
              <AppBadge variant="pill">{{ deployment.trigger_type }}</AppBadge>
            </dd>
          </div>
          <div class="sm:col-span-2">
            <dt>{{ t('deployment.fields.commandText') }}</dt>
            <dd class="break-all">
              {{ deployment.command_text || t('deployment.detail.unrecorded') }}
            </dd>
          </div>
          <div v-if="deploymentPullPolicy">
            <dt>{{ t('deployment.fields.pullPolicy') }}</dt>
            <dd>{{ deploymentPullPolicy }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard
        class="flex min-h-[360px] min-w-0 flex-1 flex-col"
        :title="t('deployment.detail.sections.operationLogs')"
      >
        <template #actions>
          <LogActions
            :state="operationLogState"
            @find="operationLogView?.find()"
            @follow="operationLogView?.follow()"
          />
          <button
            v-if="deployment.operation_type !== 'stop'"
            type="button"
            class="app-icon-button"
            :title="t('service.logs.title')"
            :aria-label="t('service.logs.title')"
            @click="isContainerLogDrawerOpen = true"
          >
            <ScrollText class="size-4" />
          </button>
        </template>
        <LogView ref="operationLogView" :state="operationLogState" />
      </DetailInfoCard>
    </div>

    <LogDrawer
      v-model:open="isContainerLogDrawerOpen"
      :title="t('service.logs.title')"
      :state="containerLogState"
    />

    <DeploymentActionDialogs
      :cancel-open="isCancelDialogOpen"
      :delete-open="isDeleteDialogOpen"
      :deployment-id="deploymentId"
      :service-label="serviceLabel"
      :is-cancelling="isCancelling"
      :is-deleting="isDeleting"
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
  import { ArrowLeft, Loader2, ScrollText, Trash2, X } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { deploymentApi } from '@/api/deployment/deployment';
  import LogActions from '@/components/log/LogActions.vue';
  import LogDrawer from '@/components/log/LogDrawer.vue';
  import LogView from '@/components/log/LogView.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { provideLogStreamCache, useLogStream } from '@/composables/useLogStream';
  import { useToast } from '@/composables/useToast';
  import { PERMISSIONS } from '@/constants/permissions';
  import type { DeploymentResp } from '@/gen/proto/orbit/v1/deployment/deployment';
  import { useAuthStore } from '@/stores/auth';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { isComplete, statusTone } from '@/utils/status';
  import { delayAsync, formatDuration, formatTime } from '@/utils/time';
  import DeploymentActionDialogs from './components/DeploymentActionDialogs.vue';
  import {
    deploymentServiceLabel,
    isTerminalDeploymentRefreshError,
    parseDeploymentPullPolicy,
  } from './deploymentDetail';

  const route = useRoute();
  const router = useRouter();
  const { t } = useI18n();
  const deploymentId = computed(() => String(route.params.id ?? ''));
  const toast = useToast();
  const authStore = useAuthStore();
  const canReadAssistant = computed(() => authStore.hasPermission(PERMISSIONS.DIALOGUE_READ));
  const projectStore = useProjectStore();

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const isCancelling = ref(false);
  const isDeleting = ref(false);

  const deployment = ref<DeploymentResp>();
  const deploymentPullPolicy = computed(() =>
    parseDeploymentPullPolicy(deployment.value?.options_json)
  );
  const serviceLabel = computed(() => deploymentServiceLabel(deployment.value));
  const isContainerLogDrawerOpen = ref(false);
  const operationLogView = ref<InstanceType<typeof LogView>>();
  const logCache = provideLogStreamCache(
    () => `${projectStore.activeProjectId}:${deploymentId.value}`
  );
  const operationLogResource = computed(() =>
    projectStore.activeProjectId && deployment.value
      ? {
          projectId: projectStore.activeProjectId,
          path: `/api/deployment/${deploymentId.value}/log/stream`,
          kind: 'file' as const,
        }
      : undefined
  );
  const containerLogResource = computed(() =>
    projectStore.activeProjectId && deployment.value && deployment.value.operation_type !== 'stop'
      ? {
          projectId: projectStore.activeProjectId,
          path: `/api/deployment/${deploymentId.value}/container-log/stream`,
          kind: 'container' as const,
        }
      : undefined
  );
  const { state: operationLogState } = useLogStream(operationLogResource, () => !!deployment.value);
  const { state: containerLogState } = useLogStream(
    containerLogResource,
    () => isContainerLogDrawerOpen.value
  );
  const isCancelDialogOpen = ref(false);
  const cancelSubmitError = ref('');
  const isDeleteDialogOpen = ref(false);
  const deleteSubmitError = ref('');
  const isAutoRefreshing = ref(false);

  let refreshAbort: AbortController | null = null;
  let refreshGeneration = 0;
  let loadRequestSeq = 0;
  let cancelRequestSeq = 0;
  let deleteRequestSeq = 0;
  let active = true;

  const backButtonText = computed(() => {
    if (route.query.from === 'application') {
      return t('deployment.detail.backToApplication');
    }
    if (route.query.from === 'versions') {
      return t('deployment.detail.backToVersions');
    }
    return t('common.back');
  });

  function investigateDeployment(currentDeployment: DeploymentResp) {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    void router.push({
      path: projectPath(projectId, '/assistant'),
      query: {
        scope: 'cd',
        readonly: '1',
        prompt: t('assistant.investigateDeploymentPrompt', {
          deploymentId: currentDeployment.id,
          serviceName: serviceLabel.value,
          status: currentDeployment.status,
        }),
      },
    });
  }

  function goBack() {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      void router.push('/projects');
      return;
    }
    if (route.query.from === 'application' && deployment.value?.application_id) {
      void router.push(projectPath(projectId, `/application/${deployment.value.application_id}`));
      return;
    }
    if (route.query.from === 'versions' && deployment.value?.application_id) {
      void router.push({
        path: projectPath(projectId, '/versions'),
        query: { application_id: deployment.value.application_id },
      });
      return;
    }
    void router.push(projectPath(projectId, '/deployments'));
  }

  const deploymentStatusTone = computed(() =>
    deployment.value ? statusTone(deployment.value.status) : 'default'
  );
  const isCompleteDeployment = computed(() => isComplete(deployment.value?.status ?? ''));
  const isCancelable = computed(() =>
    deployment.value ? !isComplete(deployment.value.status) : false
  );

  function isCurrentRefresh(
    generation: number,
    signal: AbortSignal,
    boundProjectId: string,
    boundDeploymentId: string
  ) {
    return (
      active &&
      !signal.aborted &&
      generation === refreshGeneration &&
      projectStore.activeProjectId === boundProjectId &&
      deploymentId.value === boundDeploymentId
    );
  }

  function stopAutoRefresh() {
    refreshGeneration++;
    refreshAbort?.abort();
    refreshAbort = null;
    isAutoRefreshing.value = false;
  }

  function startAutoRefresh() {
    const boundProjectId = projectStore.activeProjectId;
    const boundDeploymentId = deploymentId.value;
    if (
      !active ||
      !boundProjectId ||
      !boundDeploymentId ||
      isAutoRefreshing.value ||
      !deployment.value ||
      isCompleteDeployment.value
    ) {
      return;
    }
    const generation = ++refreshGeneration;
    const controller = new AbortController();
    const { signal } = controller;
    refreshAbort = controller;
    isAutoRefreshing.value = true;
    void (async () => {
      while (isCurrentRefresh(generation, signal, boundProjectId, boundDeploymentId)) {
        await delayAsync(2000, signal);
        if (!isCurrentRefresh(generation, signal, boundProjectId, boundDeploymentId)) {
          break;
        }
        try {
          const data = await deploymentApi.get(boundProjectId, boundDeploymentId, { signal });
          if (!isCurrentRefresh(generation, signal, boundProjectId, boundDeploymentId)) {
            break;
          }
          deployment.value = data;
          if (isComplete(data.status)) {
            break;
          }
        } catch (err: unknown) {
          if (
            !isCurrentRefresh(generation, signal, boundProjectId, boundDeploymentId) ||
            isTerminalDeploymentRefreshError(err)
          ) {
            break;
          }
          // Continue refreshing after a transient detail request failure.
        }
      }
      if (active && generation === refreshGeneration) {
        refreshAbort = null;
        isAutoRefreshing.value = false;
      }
    })();
  }

  function toggleAutoRefresh() {
    if (isAutoRefreshing.value) {
      stopAutoRefresh();
      return;
    }
    startAutoRefresh();
  }

  function resetState() {
    stopAutoRefresh();
    cancelRequestSeq += 1;
    deleteRequestSeq += 1;
    isCancelling.value = false;
    isDeleting.value = false;
    isContainerLogDrawerOpen.value = false;
    deployment.value = undefined;
    logCache.clear();
    isCancelDialogOpen.value = false;
    cancelSubmitError.value = '';
    isDeleteDialogOpen.value = false;
    deleteSubmitError.value = '';
  }

  async function loadDeployment() {
    const requestSeq = ++loadRequestSeq;
    resetState();
    const projectId = projectStore.activeProjectId;
    const currentDeploymentId = deploymentId.value;
    if (!projectId || !currentDeploymentId) {
      loadStatus.value = 'idle';
      return;
    }
    loadStatus.value = 'loading';
    try {
      const currentDeployment = await deploymentApi.get(projectId, currentDeploymentId);
      if (
        !active ||
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        deploymentId.value !== currentDeploymentId
      ) {
        return;
      }
      deployment.value = currentDeployment;
      loadStatus.value = 'success';
    } catch {
      if (
        !active ||
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        deploymentId.value !== currentDeploymentId
      ) {
        return;
      }
      loadStatus.value = 'error';
      toast.error(t('deployment.toast.loadFailed'));
      await router.push(projectPath(projectId, '/deployments'));
      return;
    }
    if (!isCompleteDeployment.value) {
      startAutoRefresh();
    }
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
    const currentDeploymentId = deploymentId.value;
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
        !active ||
        requestSeq !== cancelRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        deploymentId.value !== currentDeploymentId
      ) {
        return;
      }
      deployment.value = updated;
      stopAutoRefresh();
      isCancelDialogOpen.value = false;
      toast.success(t('deployment.toast.cancelSuccess'));
    } catch (err: unknown) {
      if (
        !active ||
        requestSeq !== cancelRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        deploymentId.value !== currentDeploymentId
      ) {
        return;
      }
      cancelSubmitError.value =
        err instanceof Error ? err.message : t('deployment.toast.cancelFailed');
    } finally {
      if (active && requestSeq === cancelRequestSeq) {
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
    const currentDeploymentId = deploymentId.value;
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
        !active ||
        requestSeq !== deleteRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        deploymentId.value !== currentDeploymentId
      ) {
        return;
      }
      stopAutoRefresh();
      isDeleteDialogOpen.value = false;
      toast.success(t('deployment.toast.deleteSuccess'));
      await router.replace(projectPath(projectId, '/deployments'));
    } catch (err: unknown) {
      if (
        !active ||
        requestSeq !== deleteRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        deploymentId.value !== currentDeploymentId
      ) {
        return;
      }
      deleteSubmitError.value =
        err instanceof Error ? err.message : t('deployment.toast.deleteFailed');
    } finally {
      if (active && requestSeq === deleteRequestSeq) {
        isDeleting.value = false;
      }
    }
  }

  watch(
    () => [deploymentId.value, projectStore.activeProjectId] as const,
    () => {
      void loadDeployment();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    loadRequestSeq += 1;
    cancelRequestSeq += 1;
    deleteRequestSeq += 1;
    stopAutoRefresh();
  });
</script>
