import { computed, ref, type Ref } from 'vue';
import { dnsApi } from '@/api/dns/dns';
import type { useToast } from '@/composables/useToast';
import type { RecordResp } from '@/gen/proto/orbit/v1/dns/dns';
import { isAbortError } from '@/utils/api-error';
import type { DNSRecordFormSubmitPayload } from './components/DNSRecordFormDialog.vue';
import { dnsErrorMessage, normalizeRecordTypes, type DNSRecordType } from './dnsRecordTypes';

export interface UseDNSRecordMutationsOptions {
  projectId: () => string | null;
  zoneId: Ref<string>;
  records: Ref<RecordResp[]>;
  recordTypes: Ref<DNSRecordType[]>;
  page: Ref<number>;
  zonesLoading: Ref<boolean>;
  recordsLoading: Ref<boolean>;
  isActive: () => boolean;
  getScopeVersion: () => number;
  loadRecords: () => Promise<void>;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

export function useDNSRecordMutations(options: UseDNSRecordMutationsOptions) {
  const {
    projectId: getProjectId,
    zoneId,
    records,
    recordTypes,
    page,
    zonesLoading,
    recordsLoading,
    isActive,
    getScopeVersion,
    loadRecords,
    t,
    toast,
  } = options;

  const formDialogOpen = ref(false);
  const formDialogMode = ref<'create' | 'edit'>('create');
  const editingRecord = ref<RecordResp | null>(null);
  const formSubmitError = ref('');
  const saving = ref(false);
  const creating = ref(false);

  const pendingDelete = ref<RecordResp | null>(null);
  const deleteError = ref('');
  const deleting = ref(false);

  const busy = computed(() => saving.value || creating.value || deleting.value);

  let saveVersion = 0;
  let mutationAbort: AbortController | undefined;

  function reset() {
    formDialogOpen.value = false;
    editingRecord.value = null;
    formSubmitError.value = '';
    pendingDelete.value = null;
    deleteError.value = '';
    saving.value = false;
    creating.value = false;
    deleting.value = false;
  }

  function cancel() {
    saveVersion += 1;
    mutationAbort?.abort();
    mutationAbort = undefined;
  }

  function openCreator() {
    if (busy.value || zonesLoading.value || recordsLoading.value || !zoneId.value) {
      return;
    }
    formDialogMode.value = 'create';
    editingRecord.value = null;
    formSubmitError.value = '';
    formDialogOpen.value = true;
  }

  function openEditor(record: RecordResp) {
    if (busy.value || zonesLoading.value) {
      return;
    }
    formDialogMode.value = 'edit';
    editingRecord.value = record;
    formSubmitError.value = '';
    formDialogOpen.value = true;
  }

  function handleFormDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && (saving.value || creating.value)) {
      return;
    }
    formDialogOpen.value = nextOpen;
    if (!nextOpen) {
      editingRecord.value = null;
      formSubmitError.value = '';
    }
  }

  async function handleFormSubmit(payload: DNSRecordFormSubmitPayload) {
    const projectId = getProjectId();
    const zone = zoneId.value;
    if (busy.value || !projectId || !zone) {
      return;
    }
    const scope = getScopeVersion();
    const version = ++saveVersion;
    mutationAbort?.abort();
    const controller = new AbortController();
    mutationAbort = controller;
    formSubmitError.value = '';

    if (payload.mode === 'edit') {
      saving.value = true;
      try {
        const updated = await dnsApi.update(
          projectId,
          zone,
          payload.recordId,
          payload.data,
          controller.signal
        );
        if (
          !isActive() ||
          getScopeVersion() !== scope ||
          saveVersion !== version ||
          getProjectId() !== projectId ||
          zoneId.value !== zone
        ) {
          return;
        }
        records.value = records.value.map((item) => (item.id === updated.id ? updated : item));
        formDialogOpen.value = false;
        editingRecord.value = null;
        formSubmitError.value = '';
        toast.success(t('dns.saved'));
      } catch (error) {
        if (
          isActive() &&
          getScopeVersion() === scope &&
          saveVersion === version &&
          getProjectId() === projectId &&
          zoneId.value === zone &&
          !isAbortError(error)
        ) {
          formSubmitError.value = `${dnsErrorMessage(error, t)} ${t('dns.verifyAfterFailure')}`;
        }
      } finally {
        if (mutationAbort === controller) {
          mutationAbort = undefined;
        }
        if (isActive() && saveVersion === version) {
          saving.value = false;
        }
      }
      return;
    }

    creating.value = true;
    try {
      await dnsApi.create(projectId, zone, payload.data, controller.signal);
      if (
        !isActive() ||
        getScopeVersion() !== scope ||
        saveVersion !== version ||
        getProjectId() !== projectId ||
        zoneId.value !== zone
      ) {
        return;
      }
      formDialogOpen.value = false;
      formSubmitError.value = '';
      toast.success(t('dns.created'));
      if (
        recordTypes.value.length > 0 &&
        (payload.data.type === 'A' || payload.data.type === 'CNAME') &&
        !recordTypes.value.includes(payload.data.type)
      ) {
        recordTypes.value = normalizeRecordTypes([...recordTypes.value, payload.data.type]);
      }
      page.value = 1;
      void loadRecords();
    } catch (error) {
      if (
        isActive() &&
        getScopeVersion() === scope &&
        saveVersion === version &&
        getProjectId() === projectId &&
        zoneId.value === zone &&
        !isAbortError(error)
      ) {
        formSubmitError.value = `${dnsErrorMessage(error, t)} ${t('dns.verifyAfterFailure')}`;
      }
    } finally {
      if (mutationAbort === controller) {
        mutationAbort = undefined;
      }
      if (isActive() && saveVersion === version) {
        creating.value = false;
      }
    }
  }

  function openDelete(record: RecordResp) {
    if (busy.value || zonesLoading.value) {
      return;
    }
    pendingDelete.value = record;
    deleteError.value = '';
  }

  function handleDeleteDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && !deleting.value) {
      pendingDelete.value = null;
      deleteError.value = '';
    }
  }

  async function deleteRecord() {
    const record = pendingDelete.value;
    const projectId = getProjectId();
    const zone = zoneId.value;
    if (busy.value || !record || !projectId || !zone) {
      return;
    }
    const scope = getScopeVersion();
    const version = ++saveVersion;
    mutationAbort?.abort();
    const controller = new AbortController();
    mutationAbort = controller;
    deleting.value = true;
    deleteError.value = '';
    try {
      await dnsApi.delete(projectId, zone, record.id, controller.signal);
      if (
        !isActive() ||
        getScopeVersion() !== scope ||
        saveVersion !== version ||
        getProjectId() !== projectId ||
        zoneId.value !== zone
      ) {
        return;
      }
      pendingDelete.value = null;
      deleteError.value = '';
      toast.success(t('dns.deleted'));
      if (records.value.length === 1 && page.value > 1) {
        page.value -= 1;
      }
      void loadRecords();
    } catch (error) {
      if (
        isActive() &&
        getScopeVersion() === scope &&
        saveVersion === version &&
        getProjectId() === projectId &&
        zoneId.value === zone &&
        !isAbortError(error)
      ) {
        deleteError.value = `${dnsErrorMessage(error, t)} ${t('dns.verifyAfterFailure')}`;
      }
    } finally {
      if (mutationAbort === controller) {
        mutationAbort = undefined;
      }
      if (isActive() && saveVersion === version) {
        deleting.value = false;
      }
    }
  }

  return {
    formDialogOpen,
    formDialogMode,
    editingRecord,
    formSubmitError,
    saving,
    creating,
    pendingDelete,
    deleteError,
    deleting,
    busy,
    reset,
    cancel,
    openCreator,
    openEditor,
    handleFormDialogOpenChange,
    handleFormSubmit,
    openDelete,
    handleDeleteDialogOpenChange,
    deleteRecord,
  };
}
