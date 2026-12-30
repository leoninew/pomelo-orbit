import { computed, ref, type Ref } from 'vue';
import type { Router } from 'vue-router';
import { applicationApi } from '@/api/application/application';
import type { useToast } from '@/composables/useToast';
import type { VersionResp } from '@/gen/proto/orbit/v1/application/version';
import { projectPath } from '@/router/projectScope';
import { dispatchApplicationNodeAction } from './applicationNodeAction';
import { useApplicationComponentActions } from './useApplicationComponentActions';
import type { VersionTreeLoadState, VersionTreeSelection } from './versionTree';

export interface UseApplicationDetailActionsOptions {
  applicationId: () => string;
  projectId: () => string | null;
  versions: Ref<VersionResp[]>;
  versionDetails: Record<string, VersionResp>;
  versionDetailLoadState: Record<string, VersionTreeLoadState>;
  selection: Ref<VersionTreeSelection | undefined>;
  selectNode: (node: VersionTreeSelection) => void;
  updateVersion: (version: VersionResp) => void;
  loadVersions: (preferredSelection?: VersionTreeSelection) => Promise<void>;
  isActive: () => boolean;
  isCurrentAppContext: (projectId: string, currentAppId: string) => boolean;
  router: Router;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

export function useApplicationDetailActions(options: UseApplicationDetailActionsOptions) {
  const {
    applicationId: getApplicationId,
    projectId: getProjectId,
    versions,
    versionDetails,
    versionDetailLoadState,
    selection,
    selectNode,
    updateVersion,
    loadVersions,
    isActive,
    isCurrentAppContext,
    router,
    t,
    toast,
  } = options;

  const localOperating = ref(false);
  const editBusy = ref(false);
  const versionFormBusy = ref(false);
  const forkBusy = ref(false);
  const componentBasicBusy = ref(false);
  const componentIdentityBusy = ref(false);
  const operating = computed(
    () =>
      localOperating.value ||
      editBusy.value ||
      versionFormBusy.value ||
      forkBusy.value ||
      componentBasicBusy.value ||
      componentIdentityBusy.value
  );

  const previewOpen = ref(false);
  const previewVersionId = ref('');

  const isEditDialogOpen = ref(false);
  const isDeleteDialogOpen = ref(false);
  const isDeleteVersionDialogOpen = ref(false);
  const pendingDeleteVersion = ref<VersionResp | null>(null);
  const deleteVersionError = ref('');
  const deleteApplicationError = ref('');
  const isVersionDialogOpen = ref(false);
  const editingVersion = ref<VersionResp>();
  const isForkDialogOpen = ref(false);
  const forkingVersion = ref<VersionResp>();

  const componentActions = useApplicationComponentActions({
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
  });

  function setDeleteVersionDialogOpen(open: boolean) {
    isDeleteVersionDialogOpen.value = open;
    if (!open) {
      pendingDeleteVersion.value = null;
      deleteVersionError.value = '';
    }
  }

  function setDeleteAppDialogOpen(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    isDeleteDialogOpen.value = open;
    if (!open) {
      deleteApplicationError.value = '';
    }
  }

  function closeOverlays() {
    isEditDialogOpen.value = false;
    isDeleteDialogOpen.value = false;
    deleteApplicationError.value = '';
    setDeleteVersionDialogOpen(false);
    isVersionDialogOpen.value = false;
    editingVersion.value = undefined;
    isForkDialogOpen.value = false;
    forkingVersion.value = undefined;
    componentActions.closeComponentOverlays();
    previewOpen.value = false;
    previewVersionId.value = '';
  }

  function openPreviewDrawer(versionId: string) {
    previewVersionId.value = versionId;
    previewOpen.value = true;
  }

  function openEditModal() {
    isEditDialogOpen.value = true;
  }

  function openDeleteModal() {
    deleteApplicationError.value = '';
    isDeleteDialogOpen.value = true;
  }

  async function handleDeleteOk() {
    if (operating.value) {
      return;
    }
    deleteApplicationError.value = '';
    const projectId = getProjectId();
    const currentAppId = getApplicationId();
    if (!projectId) {
      deleteApplicationError.value = t('application.toast.selectProjectRequired');
      return;
    }
    localOperating.value = true;
    try {
      await applicationApi.delete(projectId, currentAppId);
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      toast.success(t('application.toast.deleteSuccess'));
      isDeleteDialogOpen.value = false;
      await router.push(projectPath(projectId, '/applications'));
    } catch (error) {
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      deleteApplicationError.value =
        error instanceof Error ? error.message : t('application.toast.deleteFailed');
    } finally {
      if (isActive()) {
        localOperating.value = false;
      }
    }
  }

  function openCreateVersionModal() {
    editingVersion.value = undefined;
    isVersionDialogOpen.value = true;
  }

  function openEditVersionModal(version: VersionResp) {
    editingVersion.value = version;
    isVersionDialogOpen.value = true;
  }

  function openForkModal(version: VersionResp) {
    forkingVersion.value = version;
    isForkDialogOpen.value = true;
  }

  function openDeleteVersionModal(version: VersionResp) {
    pendingDeleteVersion.value = version;
    deleteVersionError.value = '';
    isDeleteVersionDialogOpen.value = true;
  }

  async function handlePublish(versionId: string) {
    if (operating.value) {
      return;
    }
    const projectId = getProjectId();
    const currentAppId = getApplicationId();
    if (!projectId) {
      toast.error(t('application.toast.selectProjectRequired'));
      return;
    }
    localOperating.value = true;
    try {
      const updated = await applicationApi.publishVersion(projectId, versionId);
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      updateVersion(updated);
      toast.success(t('application.toast.publishSuccess'));
    } catch (error) {
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('application.toast.publishFailed'));
    } finally {
      if (isActive()) {
        localOperating.value = false;
      }
    }
  }

  async function handleUnpublish(versionId: string) {
    if (operating.value) {
      return;
    }
    const projectId = getProjectId();
    const currentAppId = getApplicationId();
    if (!projectId) {
      toast.error(t('application.toast.selectProjectRequired'));
      return;
    }
    localOperating.value = true;
    try {
      const updated = await applicationApi.unpublishVersion(projectId, versionId);
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      updateVersion(updated);
      toast.success(t('application.toast.unpublishSuccess'));
    } catch (error) {
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('application.toast.unpublishFailed'));
    } finally {
      if (isActive()) {
        localOperating.value = false;
      }
    }
  }

  async function handleDeleteVersionOk() {
    const target = pendingDeleteVersion.value;
    if (!target || operating.value) {
      return;
    }
    const projectId = getProjectId();
    const currentAppId = getApplicationId();
    if (!projectId) {
      deleteVersionError.value = t('application.toast.selectProjectRequired');
      return;
    }
    localOperating.value = true;
    try {
      await applicationApi.deleteVersion(projectId, target.id);
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      toast.success(t('application.toast.deleteVersionSuccess'));
      setDeleteVersionDialogOpen(false);
      delete versionDetails[target.id];
      delete versionDetailLoadState[target.id];
      await loadVersions();
    } catch (error) {
      if (!isCurrentAppContext(projectId, currentAppId)) {
        return;
      }
      deleteVersionError.value =
        error instanceof Error ? error.message : t('application.toast.deleteVersionFailed');
    } finally {
      if (isActive()) {
        localOperating.value = false;
      }
    }
  }

  function handleNodeAction(action: string, node: VersionTreeSelection) {
    dispatchApplicationNodeAction(action, node, {
      operating: () => operating.value,
      versions: () => versions.value,
      versionDetails,
      selectNode,
      openComponentIdentityDialog: componentActions.openComponentIdentityDialog,
      openComponentEditDialog: componentActions.openComponentEditDialog,
      openComponentDeleteDialog: componentActions.openComponentDeleteDialog,
      openComponentCreateDialog: componentActions.openComponentCreateDialog,
      openEditVersionModal,
      openDeleteVersionModal,
      openForkModal,
      openPreviewDrawer,
      handlePublish,
      handleUnpublish,
    });
  }

  return {
    editBusy,
    versionFormBusy,
    forkBusy,
    componentBasicBusy,
    componentIdentityBusy,
    operating,
    previewOpen,
    previewVersionId,
    isEditDialogOpen,
    isDeleteDialogOpen,
    isDeleteVersionDialogOpen,
    pendingDeleteVersion,
    deleteVersionError,
    deleteApplicationError,
    isVersionDialogOpen,
    editingVersion,
    isForkDialogOpen,
    forkingVersion,
    setDeleteAppDialogOpen,
    setDeleteVersionDialogOpen,
    closeOverlays,
    openEditModal,
    openDeleteModal,
    handleDeleteOk,
    openCreateVersionModal,
    handleDeleteVersionOk,
    handleNodeAction,
    ...componentActions,
  };
}
