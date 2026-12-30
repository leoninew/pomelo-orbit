import { computed, onUnmounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';
import { deploymentApi } from '@/api/deployment/deployment';
import { provideLogStreamCache, useLogStream } from '@/composables/useLogStream';
import { useToast } from '@/composables/useToast';
import { PERMISSIONS } from '@/constants/permissions';
import type { DeploymentResp } from '@/gen/proto/orbit/v1/deployment/deployment';
import { projectPath } from '@/router/projectScope';
import { useAuthStore } from '@/stores/auth';
import { useProjectStore } from '@/stores/project';
import { isComplete, statusTone } from '@/utils/status';
import { delayAsync } from '@/utils/time';
import {
  deploymentServiceLabel,
  isTerminalDeploymentRefreshError,
  parseDeploymentPullPolicy,
} from './deploymentDetail';
import { useDeploymentDetailActions } from './useDeploymentDetailActions';

export function useDeploymentDetail() {
  const route = useRoute();
  const router = useRouter();
  const { t } = useI18n();
  const deploymentId = computed(() => String(route.params.id ?? ''));
  const toast = useToast();
  const authStore = useAuthStore();
  const canReadAssistant = computed(() => authStore.hasPermission(PERMISSIONS.DIALOGUE_READ));
  const projectStore = useProjectStore();

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const deployment = ref<DeploymentResp>();
  const deploymentPullPolicy = computed(() =>
    parseDeploymentPullPolicy(deployment.value?.options_json)
  );
  const serviceLabel = computed(() => deploymentServiceLabel(deployment.value));
  const isContainerLogDrawerOpen = ref(false);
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
  const isAutoRefreshing = ref(false);

  let refreshAbort: AbortController | null = null;
  let refreshGeneration = 0;
  let loadRequestSeq = 0;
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

  const actions = useDeploymentDetailActions({
    deploymentId,
    deployment,
    isActive: () => active,
    stopAutoRefresh,
  });

  function resetState() {
    stopAutoRefresh();
    actions.resetActions();
    isContainerLogDrawerOpen.value = false;
    deployment.value = undefined;
    logCache.clear();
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
    actions.cancelPendingActions();
    stopAutoRefresh();
  });

  return {
    projectStore,
    deploymentId,
    canReadAssistant,
    loadStatus,
    deployment,
    deploymentPullPolicy,
    serviceLabel,
    isContainerLogDrawerOpen,
    operationLogState,
    containerLogState,
    isAutoRefreshing,
    backButtonText,
    deploymentStatusTone,
    isCompleteDeployment,
    isCancelable,
    investigateDeployment,
    goBack,
    toggleAutoRefresh,
    ...actions,
  };
}
