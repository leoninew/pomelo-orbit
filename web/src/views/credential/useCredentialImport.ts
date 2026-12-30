import { ref, type ComputedRef, type Ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { credentialApi } from '@/api/credential/credential';
import { useToast } from '@/composables/useToast';
import type { CredentialImportReq } from '@/gen/proto/orbit/v1/credential/credential';
import { isAbortError } from '@/utils/api-error';
import { parseCredentialImportJson } from './credentialForm';

interface UseCredentialImportOptions {
  projectId: ComputedRef<string | null>;
  operating: Ref<boolean>;
  fileInput: Ref<HTMLInputElement | undefined>;
  isActive: () => boolean;
  beginOperation: () => { seq: number; controller: AbortController };
  isCurrentOperation: (seq: number) => boolean;
  finishOperation: (seq: number, controller: AbortController) => void;
  fetchCredentials: () => Promise<void>;
}

export function useCredentialImport(options: UseCredentialImportOptions) {
  const { t } = useI18n();
  const toast = useToast();

  const showImportDialog = ref(false);
  const pendingImportData = ref<CredentialImportReq>();
  const importSubmitError = ref('');

  function clearPendingImportData() {
    pendingImportData.value = undefined;
  }

  function resetImportState() {
    showImportDialog.value = false;
    pendingImportData.value = undefined;
    importSubmitError.value = '';
  }

  function triggerImport() {
    if (!options.projectId.value || options.operating.value) {
      return;
    }
    options.fileInput.value?.click();
  }

  async function handleFileImport(event: Event) {
    const target = event.target as HTMLInputElement;
    const file = target.files?.[0];
    if (!file || options.operating.value) {
      return;
    }
    const currentProject = options.projectId.value;
    try {
      const text = await file.text();
      if (!options.isActive() || options.projectId.value !== currentProject) {
        return;
      }
      const parsed = parseCredentialImportJson(text);
      if (!parsed.ok) {
        if (parsed.reason === 'missing_version') {
          toast.error(t('credential.importMissingVersion'));
        } else if (parsed.reason === 'invalid_fields') {
          toast.error(t('credential.importInvalidFile'));
        } else {
          toast.error(t('credential.importParseFailed'));
        }
        return;
      }
      pendingImportData.value = parsed.value;
      importSubmitError.value = '';
      showImportDialog.value = true;
    } catch {
      if (options.isActive()) {
        toast.error(t('credential.importParseFailed'));
      }
    } finally {
      target.value = '';
    }
  }

  function handleImportDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && options.operating.value) {
      return;
    }
    showImportDialog.value = nextOpen;
    if (!nextOpen) {
      pendingImportData.value = undefined;
      importSubmitError.value = '';
    }
  }

  async function handleImportSubmit(payload: CredentialImportReq) {
    if (options.operating.value) {
      return;
    }
    const currentProject = options.projectId.value;
    if (!currentProject) {
      importSubmitError.value = t('credential.selectProjectFirst');
      return;
    }
    const { seq, controller } = options.beginOperation();
    importSubmitError.value = '';
    try {
      await credentialApi.importCredential(currentProject, payload, controller.signal);
      if (
        !options.isActive() ||
        !options.isCurrentOperation(seq) ||
        options.projectId.value !== currentProject
      ) {
        return;
      }
      showImportDialog.value = false;
      pendingImportData.value = undefined;
      importSubmitError.value = '';
      toast.success(t('credential.importSuccess'));
      void options.fetchCredentials();
    } catch (error) {
      if (
        options.isActive() &&
        options.isCurrentOperation(seq) &&
        options.projectId.value === currentProject &&
        !isAbortError(error)
      ) {
        importSubmitError.value =
          error instanceof Error ? error.message : t('credential.importFailed');
      }
    } finally {
      options.finishOperation(seq, controller);
    }
  }

  return {
    showImportDialog,
    pendingImportData,
    importSubmitError,
    clearPendingImportData,
    resetImportState,
    triggerImport,
    handleFileImport,
    handleImportDialogOpenChange,
    handleImportSubmit,
  };
}
