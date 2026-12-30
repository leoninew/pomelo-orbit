import { computed, ref } from 'vue';
import type { RouteLocationNormalizedLoaded, Router } from 'vue-router';
import { projectEnvironmentApi } from '@/api/project/environment';
import {
  canProbeEnvironmentAccess,
  findActiveEnvironmentAccess,
} from '@/components/environment/environmentAccessGuards';
import { useAbortableRequest } from '@/composables/useAbortableRequest';
import type { useToast } from '@/composables/useToast';
import type {
  EnvironmentResp,
  ProjectEnvironmentUpdateReq,
} from '@/gen/proto/orbit/v1/environment/environment';
import type { useProjectStore } from '@/stores/project';
import { ApiError, isAbortError } from '@/utils/api-error';
import { useEnvironmentAccessActions } from './useEnvironmentAccessActions';
import { useEnvironmentSshCommand } from './useEnvironmentSshCommand';

export interface UseEnvironmentPageOptions {
  route: RouteLocationNormalizedLoaded;
  router: Router;
  projectStore: ReturnType<typeof useProjectStore>;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

export function useEnvironmentPage(options: UseEnvironmentPageOptions) {
  const { route, router, projectStore, t, toast } = options;
  const { loading, execute, abort } = useAbortableRequest();
  const { loading: operating, execute: executeOperation } = useAbortableRequest();

  const environment = ref<EnvironmentResp>();
  const loadError = ref('');
  const isBaseDialogOpen = ref(false);
  const baseSubmitError = ref('');
  const showTerminal = ref(false);

  let active = true;

  function isActive(): boolean {
    return active;
  }

  function isCurrentProject(projectId: string): boolean {
    return active && projectStore.activeProjectId === projectId;
  }

  const ssh = useEnvironmentSshCommand({
    environment,
    projectStore,
    isActive,
    isCurrentProject,
    t,
    toast,
  });

  const accessActions = useEnvironmentAccessActions({
    environment,
    projectStore,
    operating,
    executeOperation,
    isActive,
    isCurrentProject,
    t,
    toast,
  });

  function resetPageTransientState() {
    environment.value = undefined;
    loadError.value = '';
    showTerminal.value = false;
    isBaseDialogOpen.value = false;
    baseSubmitError.value = '';
    accessActions.resetAccessActions();
    ssh.resetSsh();
  }

  const activeAccess = computed(() => findActiveEnvironmentAccess(environment.value));

  const canProbeActiveAccess = computed(() =>
    Boolean(
      activeAccess.value &&
      canProbeEnvironmentAccess(activeAccess.value, environment.value?.current_node_id || '')
    )
  );

  const activeTerminalHost = computed(() => {
    if (!activeAccess.value) {
      return '';
    }
    return activeAccess.value.target_type === 'local'
      ? environment.value?.local_display?.host || ''
      : activeAccess.value.ssh?.host || '';
  });

  const activeTerminalUsername = computed(() => {
    if (!activeAccess.value) {
      return '';
    }
    return activeAccess.value.target_type === 'local'
      ? environment.value?.local_display?.username || ''
      : activeAccess.value.ssh?.username || '';
  });

  const terminalDrawerKey = computed(() => {
    if (!environment.value || !activeAccess.value || !projectStore.activeProjectId) {
      return '';
    }
    return `${projectStore.activeProjectId}:${environment.value.id}:${activeAccess.value.id}:${environment.value.target_revision}:${activeAccess.value.revision}`;
  });

  async function fetchEnvironment() {
    abort();
    resetPageTransientState();
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    try {
      await execute(async (signal) => {
        const result = await projectEnvironmentApi.get(projectId, signal);
        if (isCurrentProject(projectId)) {
          environment.value = result;
        }
      });
    } catch (error: unknown) {
      if (!isCurrentProject(projectId) || isAbortError(error)) {
        return;
      }
      if (error instanceof ApiError && error.code === 'not_found') {
        await router.replace({
          name: 'ProjectInitialization',
          params: { id: projectId },
          query: { returnTo: route.fullPath },
        });
        return;
      }
      loadError.value =
        error instanceof Error ? error.message : t('project.environment.loadFailed');
    }
  }

  function openEditBaseDialog() {
    baseSubmitError.value = '';
    isBaseDialogOpen.value = true;
  }

  function handleBaseDialogOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isBaseDialogOpen.value = open;
    if (!open) {
      baseSubmitError.value = '';
    }
  }

  async function saveEnvironmentBase(payload: ProjectEnvironmentUpdateReq) {
    baseSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    try {
      await executeOperation(async () => {
        const updated = await projectEnvironmentApi.update(projectId, payload);
        if (!isCurrentProject(projectId)) {
          return;
        }
        environment.value = updated;
        ssh.clearSshDialog();
        toast.success(t('project.environment.updated'));
        isBaseDialogOpen.value = false;
      });
    } catch (error: unknown) {
      if (!isCurrentProject(projectId)) {
        return;
      }
      baseSubmitError.value =
        error instanceof Error ? error.message : t('project.environment.saveFailed');
    }
  }

  function dispose() {
    active = false;
    ssh.disposeSsh();
    abort();
  }

  return {
    loading,
    operating,
    environment,
    loadError,
    isBaseDialogOpen,
    baseSubmitError,
    showTerminal,
    showSshCommandDialog: ssh.showSshCommandDialog,
    loadingSshCommand: ssh.loadingSshCommand,
    sshCommand: ssh.sshCommand,
    sshCommandError: ssh.sshCommandError,
    activeAccess,
    canProbeActiveAccess,
    activeTerminalHost,
    activeTerminalUsername,
    terminalDrawerKey,
    fetchEnvironment,
    openEditBaseDialog,
    handleBaseDialogOpenChange,
    saveEnvironmentBase,
    openSshCommand: ssh.openSshCommand,
    dispose,
    ...accessActions,
  };
}
