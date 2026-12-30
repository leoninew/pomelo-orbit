import { ref, type ComputedRef, type Ref } from 'vue';
import { projectApi } from '@/api/project/project';
import { findActiveEnvironmentAccess } from '@/components/environment/environmentAccessGuards';
import {
  initializationEnvironmentRequestFromForm,
  type EnvironmentForm,
} from '@/components/environment/environmentForm';
import { buildSshInitializationCommand } from '@/components/environment/sshInitCommand';
import type { useToast } from '@/composables/useToast';
import type { ProjectInitializationStatusResp } from '@/gen/proto/orbit/v1/project_initialization/project_initialization';
import type { useProjectStore } from '@/stores/project';
import type { useProjectInitializationStore } from '@/stores/projectInitialization';

export interface UseProjectInitializationSshOptions {
  currentProjectId: ComputedRef<string>;
  isRemoteSSH: ComputedRef<boolean>;
  operating: Ref<boolean>;
  environmentForm: EnvironmentForm;
  selectedStep: Ref<number>;
  isCurrentProject: (projectId: string) => boolean;
  validateEnvironment: () => boolean;
  hydrate: (view: ProjectInitializationStatusResp) => void;
  projectStore: ReturnType<typeof useProjectStore>;
  initializationStore: ReturnType<typeof useProjectInitializationStore>;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

export function useProjectInitializationSsh(options: UseProjectInitializationSshOptions) {
  const {
    currentProjectId,
    isRemoteSSH,
    operating,
    environmentForm,
    selectedStep,
    isCurrentProject,
    validateEnvironment,
    hydrate,
    projectStore,
    initializationStore,
    t,
    toast,
  } = options;

  const resolvedProjectName = ref<string | null>(null);
  const loadingSshCommand = ref(false);
  const showSshCommandDialog = ref(false);
  const sshCommand = ref('');
  const sshCommandError = ref('');

  let sshRequestSeq = 0;
  let projectNameRequestSeq = 0;

  function resetSshState() {
    sshRequestSeq += 1;
    projectNameRequestSeq += 1;
    resolvedProjectName.value = null;
    showSshCommandDialog.value = false;
    sshCommand.value = '';
    sshCommandError.value = '';
    loadingSshCommand.value = false;
  }

  function knownProjectName(projectId: string): string | null {
    const matched = projectStore.projects.find((item) => item.id === projectId);
    if (matched?.name) {
      return matched.name;
    }
    if (projectStore.activeProjectId === projectId && projectStore.activeProjectName) {
      return projectStore.activeProjectName;
    }
    return resolvedProjectName.value;
  }

  async function resolveProjectName(projectId: string): Promise<string | null> {
    const existing = knownProjectName(projectId);
    if (existing) {
      return existing;
    }
    const seq = ++projectNameRequestSeq;
    try {
      const project = await projectApi.get(projectId);
      if (!isCurrentProject(projectId) || seq !== projectNameRequestSeq) {
        return null;
      }
      resolvedProjectName.value = project.name;
      return project.name;
    } catch {
      return null;
    }
  }

  async function openSshCommand() {
    if (operating.value || loadingSshCommand.value) {
      return;
    }
    sshCommandError.value = '';
    const projectId = currentProjectId.value;
    if (!projectId || !isRemoteSSH.value) {
      return;
    }
    if (!validateEnvironment()) {
      return;
    }
    const seq = ++sshRequestSeq;
    showSshCommandDialog.value = true;
    loadingSshCommand.value = true;
    sshCommand.value = '';
    try {
      const [result, projectName] = await Promise.all([
        initializationStore.prepareSSHEnvironment(
          projectId,
          initializationEnvironmentRequestFromForm(environmentForm)
        ),
        resolveProjectName(projectId),
      ]);
      if (!isCurrentProject(projectId) || seq !== sshRequestSeq) {
        return;
      }
      if (!result.status?.environment || !result.public_key) {
        throw new Error(t('project.initialization.sshCommandFailed'));
      }
      hydrate(result.status);
      if (findActiveEnvironmentAccess(result.status.environment)?.target_may_be_shared) {
        toast.warning(t('project.environment.targetMayBeSharedWarning'), 8000);
      }
      selectedStep.value = 1;
      const built = buildSshInitializationCommand({
        platform: environmentForm.platform,
        host: environmentForm.host,
        port: environmentForm.port,
        username: environmentForm.username,
        workspaceRoot: environmentForm.workspaceRoot,
        publicKey: result.public_key,
        keyCreatedAt: result.key_created_at,
        site: window.location.origin,
        sourceHost: result.source_host,
        projectName,
        projectId,
        environmentId: result.status.environment.id,
      });
      if (!built.ok) {
        throw new Error(t('project.initialization.sshCommandMetadataMissing'));
      }
      sshCommand.value = built.command;
    } catch (error: unknown) {
      if (!isCurrentProject(projectId) || seq !== sshRequestSeq) {
        return;
      }
      sshCommandError.value =
        error instanceof Error ? error.message : t('project.initialization.sshCommandFailed');
    } finally {
      if (isCurrentProject(projectId) && seq === sshRequestSeq) {
        loadingSshCommand.value = false;
      }
    }
  }

  function disposeSsh() {
    sshRequestSeq += 1;
    projectNameRequestSeq += 1;
  }

  return {
    loadingSshCommand,
    showSshCommandDialog,
    sshCommand,
    sshCommandError,
    knownProjectName,
    resolveProjectName,
    openSshCommand,
    resetSshState,
    disposeSsh,
  };
}
