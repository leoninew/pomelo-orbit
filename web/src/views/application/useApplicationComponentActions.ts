import { ref, type ComputedRef, type Ref } from 'vue';
import { applicationApi } from '@/api/application/application';
import type { useToast } from '@/composables/useToast';
import type { VersionComponentResp, VersionResp } from '@/gen/proto/orbit/v1/application/version';
import type { VersionTreeSelection } from './versionTree';

export interface UseApplicationComponentActionsOptions {
  projectId: () => string | null;
  applicationId: () => string;
  versionDetails: Record<string, VersionResp>;
  selection: Ref<VersionTreeSelection | undefined>;
  selectNode: (node: VersionTreeSelection) => void;
  operating: ComputedRef<boolean>;
  localOperating: Ref<boolean>;
  isActive: () => boolean;
  isCurrentAppContext: (projectId: string, currentAppId: string) => boolean;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

export function useApplicationComponentActions(options: UseApplicationComponentActionsOptions) {
  const {
    projectId: getProjectId,
    applicationId: getApplicationId,
    versionDetails,
    selection,
    selectNode,
    operating,
    localOperating,
    isActive,
    isCurrentAppContext,
    t,
    toast,
  } = options;

  const isComponentEditDialogOpen = ref(false);
  const isComponentIdentityDialogOpen = ref(false);
  const isComponentDeleteDialogOpen = ref(false);
  const pendingComponentVersionId = ref('');
  const pendingComponent = ref<VersionComponentResp>();
  const componentDeleteError = ref('');

  function openComponentCreateDialog(versionId: string) {
    pendingComponentVersionId.value = versionId;
    pendingComponent.value = undefined;
    isComponentEditDialogOpen.value = true;
  }

  function openComponentEditDialog(versionId: string, component: VersionComponentResp) {
    pendingComponentVersionId.value = versionId;
    pendingComponent.value = component;
    isComponentEditDialogOpen.value = true;
  }

  function handleComponentBasicSaved(updated: VersionComponentResp) {
    const versionId = pendingComponentVersionId.value;
    const components = versionDetails[versionId]?.components;
    if (components) {
      const index = components.findIndex((item) => item.id === updated.id);
      if (index !== -1) {
        components.splice(index, 1, updated);
      } else {
        components.push(updated);
      }
      components.sort((a, b) => a.name.localeCompare(b.name));
    }
    selectNode({ versionId, componentId: updated.id });
    pendingComponent.value = undefined;
    pendingComponentVersionId.value = '';
  }

  function openComponentIdentityDialog(versionId: string, component: VersionComponentResp) {
    pendingComponentVersionId.value = versionId;
    pendingComponent.value = component;
    isComponentIdentityDialogOpen.value = true;
  }

  function handleComponentIdentitySaved(updated: VersionComponentResp) {
    const versionId = pendingComponentVersionId.value;
    const components = versionDetails[versionId]?.components;
    if (components) {
      const index = components.findIndex((item) => item.id === updated.id);
      if (index !== -1) {
        components.splice(index, 1, updated);
      }
    }
    pendingComponent.value = undefined;
    pendingComponentVersionId.value = '';
  }

  function openComponentDeleteDialog(versionId: string, component: VersionComponentResp) {
    pendingComponentVersionId.value = versionId;
    pendingComponent.value = component;
    componentDeleteError.value = '';
    isComponentDeleteDialogOpen.value = true;
  }

  function cancelComponentDeletion() {
    isComponentDeleteDialogOpen.value = false;
    pendingComponent.value = undefined;
    pendingComponentVersionId.value = '';
    componentDeleteError.value = '';
  }

  function closeComponentOverlays() {
    isComponentEditDialogOpen.value = false;
    isComponentIdentityDialogOpen.value = false;
    cancelComponentDeletion();
  }

  async function deleteComponent() {
    const target = pendingComponent.value;
    const versionId = pendingComponentVersionId.value;
    if (!target || !versionId || operating.value) {
      return;
    }
    componentDeleteError.value = '';
    const projectId = getProjectId();
    const currentAppId = getApplicationId();
    if (!projectId) {
      componentDeleteError.value = t('application.toast.selectProjectRequired');
      return;
    }
    localOperating.value = true;
    try {
      await applicationApi.deleteVersionComponent(projectId, versionId, target.id);
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      const components = versionDetails[versionId]?.components;
      if (components) {
        const index = components.findIndex((item) => item.id === target.id);
        if (index !== -1) {
          components.splice(index, 1);
        }
      }
      if (selection.value?.versionId === versionId && selection.value.componentId === target.id) {
        selection.value = { versionId };
      }
      cancelComponentDeletion();
      toast.success(t('application.toast.updateSuccess'));
    } catch (error) {
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      componentDeleteError.value =
        error instanceof Error ? error.message : t('application.toast.updateFailed');
    } finally {
      if (isActive()) {
        localOperating.value = false;
      }
    }
  }

  return {
    isComponentEditDialogOpen,
    isComponentIdentityDialogOpen,
    isComponentDeleteDialogOpen,
    pendingComponentVersionId,
    pendingComponent,
    componentDeleteError,
    openComponentCreateDialog,
    openComponentEditDialog,
    handleComponentBasicSaved,
    openComponentIdentityDialog,
    handleComponentIdentitySaved,
    openComponentDeleteDialog,
    cancelComponentDeletion,
    closeComponentOverlays,
    deleteComponent,
  };
}
