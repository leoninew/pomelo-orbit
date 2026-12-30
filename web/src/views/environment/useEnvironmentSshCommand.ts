import { ref, type Ref } from 'vue';
import { projectEnvironmentApi } from '@/api/project/environment';
import { buildSshInitializationCommand } from '@/components/environment/sshInitCommand';
import type { useToast } from '@/composables/useToast';
import type {
  EnvironmentAccessResp,
  EnvironmentResp,
} from '@/gen/proto/orbit/v1/environment/environment';
import type { useProjectStore } from '@/stores/project';

export interface UseEnvironmentSshCommandOptions {
  environment: Ref<EnvironmentResp | undefined>;
  projectStore: ReturnType<typeof useProjectStore>;
  isActive: () => boolean;
  isCurrentProject: (projectId: string) => boolean;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

export function useEnvironmentSshCommand(options: UseEnvironmentSshCommandOptions) {
  const { environment, projectStore, isActive, isCurrentProject, t, toast } = options;

  const showSshCommandDialog = ref(false);
  const loadingSshCommand = ref(false);
  const sshCommand = ref('');
  const sshCommandError = ref('');

  let sshCommandSeq = 0;

  function clearSshDialog() {
    showSshCommandDialog.value = false;
    sshCommand.value = '';
    sshCommandError.value = '';
  }

  function resetSsh() {
    clearSshDialog();
    loadingSshCommand.value = false;
    sshCommandSeq += 1;
  }

  async function openSshCommand(access: EnvironmentAccessResp) {
    const projectId = projectStore.activeProjectId;
    const projectName = projectStore.activeProjectName;
    if (!projectId || access.target_type !== 'ssh') {
      return;
    }
    const seq = ++sshCommandSeq;
    showSshCommandDialog.value = true;
    loadingSshCommand.value = true;
    sshCommand.value = '';
    sshCommandError.value = '';
    try {
      const result = await projectEnvironmentApi.prepareSSHCommand(projectId, access.id);
      if (!isCurrentProject(projectId) || seq !== sshCommandSeq) {
        return;
      }
      if (!result.environment || !result.public_key) {
        throw new Error(t('project.initialization.sshCommandFailed'));
      }
      environment.value = result.environment;
      const resolvedAccess =
        result.access ??
        result.environment.accesses.find((item) => item.id === access.id) ??
        access;
      if (resolvedAccess.target_may_be_shared) {
        toast.warning(t('project.environment.targetMayBeSharedWarning'), 8000);
      }
      if (!resolvedAccess.ssh) {
        throw new Error(t('project.initialization.sshCommandFailed'));
      }
      const built = buildSshInitializationCommand({
        platform: result.environment.platform,
        host: resolvedAccess.ssh.host,
        port: resolvedAccess.ssh.port,
        username: resolvedAccess.ssh.username,
        workspaceRoot: result.environment.workspace_root,
        publicKey: result.public_key,
        keyCreatedAt: result.key_created_at,
        site: window.location.origin,
        sourceHost: result.source_host,
        projectName,
        projectId,
        environmentId: result.environment.id,
      });
      if (!built.ok) {
        throw new Error(t('project.initialization.sshCommandMetadataMissing'));
      }
      sshCommand.value = built.command;
    } catch (error: unknown) {
      if (!isCurrentProject(projectId) || seq !== sshCommandSeq) {
        return;
      }
      sshCommandError.value =
        error instanceof Error ? error.message : t('project.initialization.sshCommandFailed');
    } finally {
      if (isActive() && seq === sshCommandSeq) {
        loadingSshCommand.value = false;
      }
    }
  }

  function disposeSsh() {
    sshCommandSeq += 1;
  }

  return {
    showSshCommandDialog,
    loadingSshCommand,
    sshCommand,
    sshCommandError,
    clearSshDialog,
    resetSsh,
    openSshCommand,
    disposeSsh,
  };
}
