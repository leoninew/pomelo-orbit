import { computed, ref } from 'vue';
import type { RouteLocationNormalizedLoaded, Router } from 'vue-router';
import { findActiveEnvironmentAccess } from '@/components/environment/environmentAccessGuards';
import { environmentFormDirty } from '@/components/environment/environmentForm';
import { useAbortableRequest } from '@/composables/useAbortableRequest';
import type { useToast } from '@/composables/useToast';
import {
  defaultReadyRedirect,
  resolveInitializationCompletionRedirect,
} from '@/router/projectReadiness';
import type { useProjectStore } from '@/stores/project';
import {
  READY_INITIALIZATION_STATUS,
  type useProjectInitializationStore,
} from '@/stores/projectInitialization';
import { ApiError } from '@/utils/api-error';
import { useProjectInitializationEnvironment } from './useProjectInitializationEnvironment';
import { useProjectInitializationGateway } from './useProjectInitializationGateway';
import { useProjectInitializationSsh } from './useProjectInitializationSsh';

export interface UseProjectInitializationOptions {
  route: RouteLocationNormalizedLoaded;
  router: Router;
  projectStore: ReturnType<typeof useProjectStore>;
  initializationStore: ReturnType<typeof useProjectInitializationStore>;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

function stepFromStatus(value?: string): number {
  return value === 'needs_gateway' || value === READY_INITIALIZATION_STATUS ? 3 : 1;
}

export function useProjectInitialization(options: UseProjectInitializationOptions) {
  const { route, router, projectStore, initializationStore, t, toast } = options;
  const { loading: operating, execute: executeOperation } = useAbortableRequest();

  let active = true;
  let loadRequestSeq = 0;
  let opRequestSeq = 0;

  const activeOperation = ref<'idle' | 'saving' | 'probing' | 'creating'>('idle');
  const loadError = ref('');
  const selectedStep = ref(1);

  const currentProjectId = computed(() => {
    const value = route.params.id;
    return (Array.isArray(value) ? value[0] : value)?.trim() ?? '';
  });
  const status = computed(() => initializationStore.statusFor(currentProjectId.value));
  const ciReturnTo = computed(() => {
    if (route.query.purpose !== 'ci') {
      return '';
    }
    const target = resolveInitializationCompletionRedirect(
      currentProjectId.value,
      route.query.returnTo
    );
    return target === defaultReadyRedirect(currentProjectId.value) ? '' : target;
  });
  const loading = computed(() => initializationStore.loading);
  const hasDefaultDnsApiToken = computed(() =>
    Boolean(status.value?.defaults?.has_default_dns_api_token)
  );
  const localWorkspaceRoot = computed(() => status.value?.defaults?.local_workspace_root || '');
  const localDisplay = computed(() => {
    const defaults = status.value?.defaults;
    return defaults
      ? {
          node_id: defaults.local_node_id || '',
          platform: defaults.local_platform || '',
          host: defaults.local_host || '',
          username: defaults.local_username || '',
        }
      : status.value?.environment?.local_display;
  });

  function isCurrentProject(projectId: string): boolean {
    return active && currentProjectId.value === projectId;
  }

  function isCurrentOp(projectId: string, seq: number): boolean {
    return isCurrentProject(projectId) && seq === opRequestSeq;
  }

  function nextOpSeq(): number {
    return ++opRequestSeq;
  }

  const gateway = useProjectInitializationGateway({
    currentProjectId,
    returnTo: () => route.query.returnTo,
    hasDefaultDnsApiToken,
    operating,
    activeOperation,
    executeOperation,
    nextOpSeq,
    isCurrentOp,
    hydrate,
    initializationStore,
    router,
    t,
    toast,
  });

  const env = useProjectInitializationEnvironment({
    currentProjectId,
    status,
    operating,
    activeOperation,
    executeOperation,
    nextOpSeq,
    isCurrentProject,
    isCurrentOp,
    selectedStep,
    hydrate,
    initializationStore,
    t,
    toast,
  });

  function hydrate(view: NonNullable<typeof status.value>) {
    if (!view) {
      return;
    }
    env.hydrateEnvironment(view);
    gateway.hydrateGateway(view.defaults);
    selectedStep.value = stepFromStatus(view.status);
  }

  const isRemoteSSH = computed(() => env.environmentForm.targetType === 'ssh');
  const ssh = useProjectInitializationSsh({
    currentProjectId,
    isRemoteSSH,
    operating,
    environmentForm: env.environmentForm,
    selectedStep,
    isCurrentProject,
    validateEnvironment: env.validateEnvironment,
    hydrate,
    projectStore,
    initializationStore,
    t,
    toast,
  });

  const stepItems = computed(() => [
    {
      step: 1,
      key: 'environment',
      title: t('project.initialization.steps.environment'),
      hint: t('project.initialization.steps.environmentHint'),
    },
    {
      step: 2,
      key: 'probe',
      title: t('project.initialization.steps.probe'),
      hint: t('project.initialization.steps.probeHint'),
    },
    {
      step: 3,
      key: 'gateway',
      title: t('project.initialization.steps.gateway'),
      hint: t('project.initialization.steps.gatewayHint'),
    },
  ]);
  const progressStep = computed(() => stepFromStatus(status.value?.status));
  const currentStep = computed(() => stepItems.value[selectedStep.value - 1]?.key || 'environment');
  const environmentHasUnsavedChanges = computed(() =>
    Boolean(
      status.value?.environment &&
      environmentFormDirty(env.environmentForm, status.value.environment)
    )
  );
  const activeAccess = computed(() => findActiveEnvironmentAccess(status.value?.environment));
  const probeStatus = computed(() => {
    const access = activeAccess.value;
    return access && access.last_probe_revision === access.revision
      ? access.last_probe_status || ''
      : '';
  });
  const probeDiagnostic = computed(() => activeAccess.value?.last_probe_diagnostic || '');
  const probeLastRun = computed(() => activeAccess.value?.last_probe_at);
  const canContinueToGateway = computed(
    () => status.value?.status === 'needs_gateway' && !environmentHasUnsavedChanges.value
  );

  function isStepDisabled(step: number): boolean {
    return (
      operating.value ||
      step > progressStep.value ||
      (step === 3 && environmentHasUnsavedChanges.value)
    );
  }

  const stepperItems = computed(() =>
    stepItems.value.map((item) => ({
      key: item.key,
      step: item.step,
      title: item.title,
      description: item.hint,
      completed:
        item.key === 'probe' ? probeStatus.value === 'succeeded' : item.step < progressStep.value,
      disabled: isStepDisabled(item.step),
    }))
  );

  function resetWorkspace() {
    loadRequestSeq += 1;
    opRequestSeq += 1;
    activeOperation.value = 'idle';
    loadError.value = '';
    selectedStep.value = 1;
    env.resetEnvironment();
    gateway.resetGateway();
    ssh.resetSshState();
  }

  async function loadStatus(id: string, force = false) {
    const seq = ++loadRequestSeq;
    loadError.value = '';
    try {
      const view = force
        ? await initializationStore.fetchStatus(id)
        : await initializationStore.ensureStatus(id);
      if (!isCurrentProject(id) || seq !== loadRequestSeq) {
        return;
      }
      hydrate(view);
      if (view.status === READY_INITIALIZATION_STATUS) {
        await router.replace(resolveInitializationCompletionRedirect(id, route.query.returnTo));
      }
    } catch (error: unknown) {
      if (!isCurrentProject(id) || seq !== loadRequestSeq) {
        return;
      }
      if (error instanceof ApiError && error.code === 'not_found') {
        await router.replace({ name: 'Projects' });
        return;
      }
      loadError.value =
        error instanceof Error ? error.message : t('project.initialization.loadFailed');
    }
  }

  function openProject(id: string) {
    const projectId = id.trim();
    if (!projectId) {
      void router.replace({ name: 'Projects' });
      return;
    }
    resetWorkspace();
    projectStore.setActiveProject(projectId);
    if (!ssh.knownProjectName(projectId)) {
      void ssh.resolveProjectName(projectId);
    }
    void loadStatus(projectId);
  }

  function selectStep(step: number) {
    if (!operating.value && step >= 1 && !isStepDisabled(step)) {
      selectedStep.value = step;
    }
  }

  function handleStepChange(step: number | undefined) {
    if (step !== undefined) {
      selectStep(step);
    }
  }

  function navigateToCiReturn() {
    if (ciReturnTo.value) {
      void router.push(ciReturnTo.value);
    }
  }

  function reloadStatus() {
    if (currentProjectId.value) {
      void loadStatus(currentProjectId.value, true);
    }
  }

  function dispose() {
    active = false;
    loadRequestSeq += 1;
    opRequestSeq += 1;
    ssh.disposeSsh();
  }

  return {
    currentProjectId,
    operating,
    activeOperation,
    loading,
    loadError,
    status,
    ciReturnTo,
    hasDefaultDnsApiToken,
    localWorkspaceRoot,
    isRemoteSSH,
    localDisplay,
    progressStep,
    selectedStep,
    currentStep,
    stepperItems,
    probeStatus,
    probeDiagnostic,
    probeLastRun,
    canContinueToGateway,
    environmentForm: env.environmentForm,
    environmentErrors: env.environmentErrors,
    environmentSubmitError: env.environmentSubmitError,
    gatewayForm: gateway.gatewayForm,
    gatewayErrors: gateway.gatewayErrors,
    gatewaySubmitError: gateway.gatewaySubmitError,
    loadingSshCommand: ssh.loadingSshCommand,
    showSshCommandDialog: ssh.showSshCommandDialog,
    sshCommand: ssh.sshCommand,
    sshCommandError: ssh.sshCommandError,
    openProject,
    selectStep,
    handleStepChange,
    navigateToCiReturn,
    reloadStatus,
    openSshCommand: ssh.openSshCommand,
    saveEnvironment: env.saveEnvironment,
    probeEnvironment: env.probeEnvironment,
    updateGatewayField: gateway.updateGatewayField,
    handleAcmeProfileChange: gateway.handleAcmeProfileChange,
    createGateway: gateway.createGateway,
    dispose,
  };
}
