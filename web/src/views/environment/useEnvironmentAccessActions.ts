import { ref, type Ref } from 'vue';
import { projectEnvironmentApi } from '@/api/project/environment';
import type { useToast } from '@/composables/useToast';
import type {
  EnvironmentAccessCreateReq,
  EnvironmentAccessResp,
  EnvironmentAccessUpdateReq,
  EnvironmentResp,
} from '@/gen/proto/orbit/v1/environment/environment';
import type { useProjectStore } from '@/stores/project';

export interface UseEnvironmentAccessActionsOptions {
  environment: Ref<EnvironmentResp | undefined>;
  projectStore: ReturnType<typeof useProjectStore>;
  operating: Ref<boolean>;
  executeOperation: <T>(task: () => Promise<T>) => Promise<T>;
  isActive: () => boolean;
  isCurrentProject: (projectId: string) => boolean;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

export function useEnvironmentAccessActions(options: UseEnvironmentAccessActionsOptions) {
  const {
    environment,
    projectStore,
    operating,
    executeOperation,
    isActive,
    isCurrentProject,
    t,
    toast,
  } = options;

  const isAccessDialogOpen = ref(false);
  const editingAccess = ref<EnvironmentAccessResp>();
  const accessSubmitError = ref('');

  const isDeleteDialogOpen = ref(false);
  const deletingAccess = ref<EnvironmentAccessResp>();
  const deleteSubmitError = ref('');

  const probingAccessId = ref('');

  function resetAccessActions() {
    isAccessDialogOpen.value = false;
    editingAccess.value = undefined;
    accessSubmitError.value = '';
    isDeleteDialogOpen.value = false;
    deletingAccess.value = undefined;
    deleteSubmitError.value = '';
    probingAccessId.value = '';
  }

  function openCreateAccessDialog() {
    editingAccess.value = undefined;
    accessSubmitError.value = '';
    isAccessDialogOpen.value = true;
  }

  function openEditAccessDialog(access: EnvironmentAccessResp) {
    editingAccess.value = access;
    accessSubmitError.value = '';
    isAccessDialogOpen.value = true;
  }

  function handleAccessDialogOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isAccessDialogOpen.value = open;
    if (!open) {
      editingAccess.value = undefined;
      accessSubmitError.value = '';
    }
  }

  async function createAccess(payload: EnvironmentAccessCreateReq) {
    accessSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    try {
      await executeOperation(async () => {
        const updated = await projectEnvironmentApi.createAccess(projectId, payload);
        if (!isCurrentProject(projectId)) {
          return;
        }
        environment.value = updated;
        const created = updated.accesses.find((item) => item.name === payload.name);
        if (created?.target_may_be_shared) {
          toast.warning(t('project.environment.targetMayBeSharedWarning'), 8000);
        } else {
          toast.success(t('project.environment.access.created'));
        }
        isAccessDialogOpen.value = false;
        editingAccess.value = undefined;
        accessSubmitError.value = '';
      });
    } catch (error: unknown) {
      if (!isCurrentProject(projectId)) {
        return;
      }
      accessSubmitError.value =
        error instanceof Error ? error.message : t('project.environment.access.saveFailed');
    }
  }

  async function updateAccess(accessId: string, payload: EnvironmentAccessUpdateReq) {
    accessSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    try {
      await executeOperation(async () => {
        const updated = await projectEnvironmentApi.updateAccess(projectId, accessId, payload);
        if (!isCurrentProject(projectId)) {
          return;
        }
        environment.value = updated;
        const target = updated.accesses.find((item) => item.id === accessId);
        if (target?.target_may_be_shared) {
          toast.warning(t('project.environment.targetMayBeSharedWarning'), 8000);
        } else {
          toast.success(t('project.environment.access.updated'));
        }
        isAccessDialogOpen.value = false;
        editingAccess.value = undefined;
        accessSubmitError.value = '';
      });
    } catch (error: unknown) {
      if (!isCurrentProject(projectId)) {
        return;
      }
      accessSubmitError.value =
        error instanceof Error ? error.message : t('project.environment.access.saveFailed');
    }
  }

  function confirmDeleteAccess(access: EnvironmentAccessResp) {
    deletingAccess.value = access;
    deleteSubmitError.value = '';
    isDeleteDialogOpen.value = true;
  }

  function handleDeleteDialogOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isDeleteDialogOpen.value = open;
    if (!open) {
      deletingAccess.value = undefined;
      deleteSubmitError.value = '';
    }
  }

  async function deleteAccess() {
    deleteSubmitError.value = '';
    const projectId = projectStore.activeProjectId;
    const target = deletingAccess.value;
    if (!projectId || !target) {
      return;
    }
    try {
      await executeOperation(async () => {
        const updated = await projectEnvironmentApi.deleteAccess(projectId, target.id);
        if (!isCurrentProject(projectId)) {
          return;
        }
        environment.value = updated;
        toast.success(t('project.environment.access.deleted'));
        isDeleteDialogOpen.value = false;
        deletingAccess.value = undefined;
        deleteSubmitError.value = '';
      });
    } catch (error: unknown) {
      if (!isCurrentProject(projectId)) {
        return;
      }
      deleteSubmitError.value =
        error instanceof Error ? error.message : t('project.environment.access.deleteFailed');
    }
  }

  async function activateAccess(access: EnvironmentAccessResp) {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    try {
      await executeOperation(async () => {
        const updated = await projectEnvironmentApi.activateAccess(projectId, access.id);
        if (!isCurrentProject(projectId)) {
          return;
        }
        environment.value = updated;
        toast.success(t('project.environment.access.activated'));
      });
    } catch (error: unknown) {
      if (!isCurrentProject(projectId)) {
        return;
      }
      toast.error(
        error instanceof Error ? error.message : t('project.environment.access.activateFailed')
      );
    }
  }

  async function probeAccess(access: EnvironmentAccessResp) {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    probingAccessId.value = access.id;
    try {
      await executeOperation(async () => {
        const result = await projectEnvironmentApi.probeAccess(projectId, access.id);
        if (!isCurrentProject(projectId)) {
          return;
        }
        environment.value = result;
        const probed = result.accesses.find((item) => item.id === access.id);
        if (probed?.last_probe_status === 'succeeded') {
          toast.success(t('project.environment.probeSucceeded'));
          return;
        }
        toast.error(probed?.last_probe_diagnostic || t('project.environment.probeFailed'));
      });
    } catch (error: unknown) {
      if (!isCurrentProject(projectId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('project.environment.probeFailed'));
    } finally {
      if (isActive() && probingAccessId.value === access.id) {
        probingAccessId.value = '';
      }
    }
  }

  return {
    isAccessDialogOpen,
    editingAccess,
    accessSubmitError,
    isDeleteDialogOpen,
    deletingAccess,
    deleteSubmitError,
    probingAccessId,
    resetAccessActions,
    openCreateAccessDialog,
    openEditAccessDialog,
    handleAccessDialogOpenChange,
    createAccess,
    updateAccess,
    confirmDeleteAccess,
    handleDeleteDialogOpenChange,
    deleteAccess,
    activateAccess,
    probeAccess,
  };
}
