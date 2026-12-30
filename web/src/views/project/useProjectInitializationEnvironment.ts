import { reactive, ref, type Ref } from 'vue';
import { findActiveEnvironmentAccess } from '@/components/environment/environmentAccessGuards';
import {
  emptyEnvironmentForm,
  emptyEnvironmentFormErrors,
  environmentFormDirty,
  hasFormErrors,
  hydrateEnvironmentForm,
  initializationEnvironmentRequestFromForm,
  validateEnvironmentForm,
} from '@/components/environment/environmentForm';
import type { useToast } from '@/composables/useToast';
import type { ProjectInitializationStatusResp } from '@/gen/proto/orbit/v1/project_initialization/project_initialization';
import type { useProjectInitializationStore } from '@/stores/projectInitialization';

export interface UseProjectInitializationEnvironmentOptions {
  currentProjectId: Ref<string>;
  status: Ref<ProjectInitializationStatusResp | undefined>;
  operating: Ref<boolean>;
  activeOperation: Ref<'idle' | 'saving' | 'probing' | 'creating'>;
  executeOperation: <T>(task: () => Promise<T>) => Promise<T>;
  nextOpSeq: () => number;
  isCurrentProject: (projectId: string) => boolean;
  isCurrentOp: (projectId: string, seq: number) => boolean;
  selectedStep: Ref<number>;
  hydrate: (view: ProjectInitializationStatusResp) => void;
  initializationStore: ReturnType<typeof useProjectInitializationStore>;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

export function useProjectInitializationEnvironment(
  options: UseProjectInitializationEnvironmentOptions
) {
  const {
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
  } = options;

  const environmentSubmitError = ref('');
  const environmentForm = reactive(emptyEnvironmentForm());
  const environmentErrors = reactive(emptyEnvironmentFormErrors());

  function resetEnvironment() {
    environmentSubmitError.value = '';
    Object.assign(environmentForm, emptyEnvironmentForm());
    Object.assign(environmentErrors, emptyEnvironmentFormErrors());
  }

  function hydrateEnvironment(view: ProjectInitializationStatusResp) {
    Object.assign(
      environmentForm,
      hydrateEnvironmentForm(
        view.environment,
        view.defaults?.local_workspace_root || '',
        view.defaults
          ? {
              node_id: view.defaults.local_node_id || '',
              platform: view.defaults.local_platform || '',
              host: view.defaults.local_host || '',
              username: view.defaults.local_username || '',
            }
          : view.environment?.local_display
      )
    );
  }

  function validateEnvironment(): boolean {
    Object.assign(
      environmentErrors,
      validateEnvironmentForm(environmentForm, {
        host: t('project.environment.validation.host'),
        port: t('project.environment.validation.port'),
        username: t('project.environment.validation.username'),
        workspaceRoot: t('project.environment.validation.workspaceRoot'),
      })
    );
    return !hasFormErrors(environmentErrors);
  }

  async function saveEnvironment(): Promise<boolean> {
    if (operating.value) {
      return false;
    }
    environmentSubmitError.value = '';
    if (!validateEnvironment()) {
      return false;
    }
    const id = currentProjectId.value;
    if (!id) {
      return false;
    }
    const seq = nextOpSeq();
    activeOperation.value = 'saving';
    let saved = false;
    try {
      await executeOperation(async () => {
        const view = await initializationStore.saveEnvironment(
          id,
          initializationEnvironmentRequestFromForm(environmentForm)
        );
        if (!isCurrentOp(id, seq)) {
          return;
        }
        hydrate(view);
        selectedStep.value = 2;
        if (findActiveEnvironmentAccess(view.environment)?.target_may_be_shared) {
          toast.warning(t('project.environment.targetMayBeSharedWarning'), 8000);
        } else {
          toast.success(t('project.initialization.saved'));
        }
        saved = true;
      });
    } catch (error: unknown) {
      if (isCurrentOp(id, seq)) {
        environmentSubmitError.value =
          error instanceof Error ? error.message : t('project.initialization.saveFailed');
      }
    } finally {
      if (isCurrentOp(id, seq)) {
        activeOperation.value = 'idle';
      }
    }
    return saved;
  }

  async function probeEnvironment() {
    if (operating.value) {
      return;
    }
    environmentSubmitError.value = '';
    const id = currentProjectId.value;
    if (!id) {
      return;
    }
    if (environmentFormDirty(environmentForm, status.value?.environment)) {
      const saved = await saveEnvironment();
      if (!saved || !isCurrentProject(id)) {
        return;
      }
    }
    const seq = nextOpSeq();
    activeOperation.value = 'probing';
    try {
      await executeOperation(async () => {
        const view = await initializationStore.probeEnvironment(id);
        if (!isCurrentOp(id, seq)) {
          return;
        }
        hydrate(view);
        selectedStep.value = 2;
        const probed = findActiveEnvironmentAccess(view.environment);
        if (probed?.last_probe_status === 'succeeded') {
          toast.success(t('project.initialization.probeSucceeded'));
        } else {
          toast.error(probed?.last_probe_diagnostic || t('project.initialization.probeFailed'));
        }
      });
    } catch (error: unknown) {
      if (isCurrentOp(id, seq)) {
        environmentSubmitError.value =
          error instanceof Error ? error.message : t('project.initialization.probeFailed');
      }
    } finally {
      if (isCurrentOp(id, seq)) {
        activeOperation.value = 'idle';
      }
    }
  }

  return {
    environmentForm,
    environmentErrors,
    environmentSubmitError,
    resetEnvironment,
    hydrateEnvironment,
    validateEnvironment,
    saveEnvironment,
    probeEnvironment,
  };
}
