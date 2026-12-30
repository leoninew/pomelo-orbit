import { ref, type ComputedRef, type Ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';
import { credentialApi } from '@/api/credential/credential';
import { useToast } from '@/composables/useToast';
import type { CredentialResp } from '@/gen/proto/orbit/v1/credential/credential';
import { projectPath } from '@/router/projectScope';
import { isAbortError } from '@/utils/api-error';
import type { CredentialFormSubmitPayload } from './components/CredentialFormDialog.vue';
import { useCredentialImport } from './useCredentialImport';

interface UseCredentialPageActionsOptions {
  projectId: ComputedRef<string | null>;
  credentials: Ref<CredentialResp[]>;
  appliedSearch: Ref<string>;
  pagination: { current: number; pageSize: number; total: number };
  fileInput: Ref<HTMLInputElement | undefined>;
  isActive: () => boolean;
  fetchCredentials: () => Promise<void>;
}

export function useCredentialPageActions(options: UseCredentialPageActionsOptions) {
  const { t } = useI18n();
  const toast = useToast();
  const router = useRouter();

  const operating = ref(false);
  const showCredentialDialog = ref(false);
  const dialogMode = ref<'create' | 'edit'>('create');
  const editingCredential = ref<CredentialResp>();
  const credentialSubmitError = ref('');

  const pendingDelete = ref<CredentialResp>();
  const deleteSubmitError = ref('');

  let opSeq = 0;
  let opAbort: AbortController | undefined;

  function beginOperation() {
    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    return { seq, controller };
  }

  function isCurrentOperation(seq: number) {
    return seq === opSeq;
  }

  function finishOperation(seq: number, controller: AbortController) {
    if (opAbort === controller) {
      opAbort = undefined;
    }
    if (options.isActive() && seq === opSeq) {
      operating.value = false;
    }
  }

  const importFlow = useCredentialImport({
    projectId: options.projectId,
    operating,
    fileInput: options.fileInput,
    isActive: options.isActive,
    beginOperation,
    isCurrentOperation,
    finishOperation,
    fetchCredentials: options.fetchCredentials,
  });

  function cancelPendingActions() {
    opSeq += 1;
    opAbort?.abort();
    opAbort = undefined;
    importFlow.clearPendingImportData();
  }

  function resetActions() {
    opSeq += 1;
    opAbort?.abort();
    opAbort = undefined;
    operating.value = false;
    showCredentialDialog.value = false;
    editingCredential.value = undefined;
    credentialSubmitError.value = '';
    importFlow.resetImportState();
    pendingDelete.value = undefined;
    deleteSubmitError.value = '';
  }

  function openCreateModal() {
    if (!options.projectId.value || operating.value) {
      return;
    }
    dialogMode.value = 'create';
    editingCredential.value = undefined;
    credentialSubmitError.value = '';
    showCredentialDialog.value = true;
  }

  function openEditModal(record: CredentialResp) {
    if (!options.projectId.value || operating.value) {
      return;
    }
    dialogMode.value = 'edit';
    editingCredential.value = record;
    credentialSubmitError.value = '';
    showCredentialDialog.value = true;
  }

  function handleFormDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    showCredentialDialog.value = nextOpen;
    if (!nextOpen) {
      editingCredential.value = undefined;
      credentialSubmitError.value = '';
    }
  }

  async function handleFormSubmit(payload: CredentialFormSubmitPayload) {
    if (operating.value) {
      return;
    }
    const currentProject = options.projectId.value;
    if (!currentProject) {
      credentialSubmitError.value = t('credential.selectProjectFirst');
      return;
    }
    const { seq, controller } = beginOperation();
    credentialSubmitError.value = '';
    try {
      if (payload.mode === 'edit') {
        const updated = await credentialApi.update(
          currentProject,
          payload.id,
          payload.data,
          controller.signal
        );
        if (!options.isActive() || seq !== opSeq || options.projectId.value !== currentProject) {
          return;
        }
        showCredentialDialog.value = false;
        editingCredential.value = undefined;
        credentialSubmitError.value = '';
        toast.success(t('credential.updateSuccess'));
        if (
          !options.appliedSearch.value &&
          options.credentials.value.some((item) => item.id === updated.id)
        ) {
          options.credentials.value = options.credentials.value.map((item) =>
            item.id === updated.id ? updated : item
          );
        } else {
          void options.fetchCredentials();
        }
        return;
      }

      const created = await credentialApi.create(currentProject, payload.data, controller.signal);
      if (!options.isActive() || seq !== opSeq || options.projectId.value !== currentProject) {
        return;
      }
      showCredentialDialog.value = false;
      credentialSubmitError.value = '';
      toast.success(t('credential.createSuccess'));
      await router.push(projectPath(currentProject, `/repository-credential/${created.id}`));
    } catch (error) {
      if (
        options.isActive() &&
        seq === opSeq &&
        options.projectId.value === currentProject &&
        !isAbortError(error)
      ) {
        credentialSubmitError.value =
          error instanceof Error ? error.message : t('credential.saveFailed');
      }
    } finally {
      finishOperation(seq, controller);
    }
  }

  function openDeleteDialog(record: CredentialResp) {
    if (operating.value) {
      return;
    }
    pendingDelete.value = record;
    deleteSubmitError.value = '';
  }

  function handleDeleteDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && !operating.value) {
      pendingDelete.value = undefined;
      deleteSubmitError.value = '';
    }
  }

  async function handleDelete() {
    const currentProject = options.projectId.value;
    const target = pendingDelete.value;
    if (!currentProject || !target || operating.value) {
      return;
    }
    const { seq, controller } = beginOperation();
    deleteSubmitError.value = '';
    try {
      await credentialApi.delete(currentProject, target.id, controller.signal);
      if (
        !options.isActive() ||
        seq !== opSeq ||
        options.projectId.value !== currentProject ||
        pendingDelete.value?.id !== target.id
      ) {
        return;
      }
      pendingDelete.value = undefined;
      deleteSubmitError.value = '';
      toast.success(t('credential.deleteSuccess'));
      if (options.credentials.value.length === 1 && options.pagination.current > 1) {
        options.pagination.current -= 1;
      }
      void options.fetchCredentials();
    } catch (error) {
      if (
        options.isActive() &&
        seq === opSeq &&
        options.projectId.value === currentProject &&
        pendingDelete.value?.id === target.id &&
        !isAbortError(error)
      ) {
        deleteSubmitError.value =
          error instanceof Error ? error.message : t('credential.deleteFailed');
      }
    } finally {
      finishOperation(seq, controller);
    }
  }

  return {
    operating,
    showCredentialDialog,
    dialogMode,
    editingCredential,
    credentialSubmitError,
    showImportDialog: importFlow.showImportDialog,
    pendingImportData: importFlow.pendingImportData,
    importSubmitError: importFlow.importSubmitError,
    pendingDelete,
    deleteSubmitError,
    cancelPendingActions,
    resetActions,
    openCreateModal,
    openEditModal,
    handleFormDialogOpenChange,
    handleFormSubmit,
    openDeleteDialog,
    handleDeleteDialogOpenChange,
    handleDelete,
    triggerImport: importFlow.triggerImport,
    handleFileImport: importFlow.handleFileImport,
    handleImportDialogOpenChange: importFlow.handleImportDialogOpenChange,
    handleImportSubmit: importFlow.handleImportSubmit,
  };
}
