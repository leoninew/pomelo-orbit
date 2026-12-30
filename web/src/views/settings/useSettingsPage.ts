import { computed, onMounted, onUnmounted, ref, useId } from 'vue';
import { useI18n } from 'vue-i18n';
import { settingApi } from '@/api/settings/settings';
import { useToast } from '@/composables/useToast';
import { PERMISSIONS } from '@/constants/permissions';
import type { ConfigItemResp, SystemConfigResp } from '@/gen/proto/orbit/v1/settings/settings';
import { useAuthStore } from '@/stores/auth';
import { isAbortError } from '@/utils/api-error';
import {
  buildSettingsUpdatePayload,
  createSettingDraft,
  isDraftDirty,
  isRevisionConflictError,
  type SettingDraft,
  type SettingFieldErrorKey,
} from './settingsForm';

export function useSettingsPage() {
  const { t } = useI18n();
  const baseId = useId();
  const authStore = useAuthStore();
  const toast = useToast();

  const config = ref<SystemConfigResp>();
  const loading = ref(false);
  const loadError = ref('');
  const operating = ref(false);
  const searchText = ref('');
  const appliedSearch = ref('');
  const drafts = ref<Record<string, SettingDraft>>({});
  const resetKeys = ref(new Set<string>());
  const fieldErrors = ref<Record<string, SettingFieldErrorKey>>({});
  const submitError = ref('');
  const revisionConflict = ref(false);
  const isResetDialogOpen = ref(false);
  const pendingResetKey = ref('');
  const booleanValues = ['true', 'false'];

  let active = true;
  let loadSeq = 0;
  let opSeq = 0;
  let loadAbort: AbortController | undefined;
  let opAbort: AbortController | undefined;

  const canWriteSettings = computed(() => authStore.hasPermission(PERMISSIONS.SETTING_WRITE));

  const hasOpenDraftsOrResets = computed(
    () => Object.keys(drafts.value).length > 0 || resetKeys.value.size > 0
  );

  const dirtyChangeCount = computed(() => {
    const items = config.value?.items ?? [];
    let count = resetKeys.value.size;
    for (const item of items) {
      if (resetKeys.value.has(item.key)) {
        continue;
      }
      const draft = drafts.value[item.key];
      if (draft && isDraftDirty(item, draft)) {
        count += 1;
      }
    }
    return count;
  });

  const filteredConfig = computed(() => {
    const search = appliedSearch.value.trim().toLowerCase();
    return (config.value?.items || []).filter(
      (item) =>
        !search ||
        item.key.toLowerCase().includes(search) ||
        item.description.toLowerCase().includes(search)
    );
  });

  function errorId(key: string): string {
    return `${baseId}-err-${key.replace(/[^a-zA-Z0-9_-]/g, '_')}`;
  }

  function clearPendingEdits() {
    drafts.value = {};
    resetKeys.value = new Set();
    fieldErrors.value = {};
    submitError.value = '';
    revisionConflict.value = false;
    isResetDialogOpen.value = false;
    pendingResetKey.value = '';
  }

  async function fetchConfig() {
    if (operating.value) {
      return;
    }
    const seq = ++loadSeq;
    loadAbort?.abort();
    const controller = new AbortController();
    loadAbort = controller;
    loading.value = true;
    loadError.value = '';
    clearPendingEdits();
    try {
      const result = await settingApi.getConfig(controller.signal);
      if (!active || seq !== loadSeq) {
        return;
      }
      config.value = result;
    } catch (error) {
      if (!active || seq !== loadSeq || isAbortError(error)) {
        return;
      }
      loadError.value =
        error instanceof Error && error.message ? error.message : t('settings.loadFailed');
    } finally {
      if (loadAbort === controller) {
        loadAbort = undefined;
      }
      if (active && seq === loadSeq) {
        loading.value = false;
      }
    }
  }

  function handleSearch() {
    appliedSearch.value = searchText.value;
  }

  function startEdit(item: ConfigItemResp) {
    if (!canWriteSettings.value || operating.value) {
      return;
    }
    resetKeys.value.delete(item.key);
    drafts.value[item.key] = createSettingDraft(item);
    delete fieldErrors.value[item.key];
    submitError.value = '';
    revisionConflict.value = false;
  }

  function cancelEdit(key: string) {
    if (operating.value) {
      return;
    }
    delete drafts.value[key];
    resetKeys.value.delete(key);
    delete fieldErrors.value[key];
    submitError.value = '';
    revisionConflict.value = false;
  }

  function discardAllChanges() {
    if (operating.value) {
      return;
    }
    clearPendingEdits();
  }

  function updateDraftText(key: string, value: string | number) {
    const draft = drafts.value[key];
    if (draft) {
      draft.text = String(value);
    }
    delete fieldErrors.value[key];
  }

  function updateBoolean(key: string, value: string | number | null | undefined) {
    const draft = drafts.value[key];
    if (draft) {
      draft.text = value === null || value === undefined ? '' : String(value);
    }
    delete fieldErrors.value[key];
  }

  function confirmReset(key: string) {
    if (!canWriteSettings.value || operating.value) {
      return;
    }
    pendingResetKey.value = key;
    isResetDialogOpen.value = true;
  }

  function handleResetDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isResetDialogOpen.value = nextOpen;
    if (!nextOpen) {
      pendingResetKey.value = '';
    }
  }

  function stageReset() {
    if (!pendingResetKey.value || operating.value) {
      return;
    }
    resetKeys.value.add(pendingResetKey.value);
    delete drafts.value[pendingResetKey.value];
    delete fieldErrors.value[pendingResetKey.value];
    submitError.value = '';
    revisionConflict.value = false;
    isResetDialogOpen.value = false;
    pendingResetKey.value = '';
  }

  async function handleSave() {
    if (!canWriteSettings.value || !config.value || operating.value) {
      return;
    }
    fieldErrors.value = {};
    submitError.value = '';
    revisionConflict.value = false;

    const payload = buildSettingsUpdatePayload(config.value.items, drafts.value, resetKeys.value);
    const errorKeys = Object.keys(payload.fieldErrors);
    if (errorKeys.length > 0) {
      fieldErrors.value = payload.fieldErrors;
      const visibleKeys = new Set(filteredConfig.value.map((item) => item.key));
      const hasHiddenError = errorKeys.some((key) => !visibleKeys.has(key));
      if (hasHiddenError) {
        searchText.value = '';
        appliedSearch.value = '';
        submitError.value = t('settings.validationErrorSummary', { count: errorKeys.length });
      }
      return;
    }

    if (payload.updates.length === 0 && payload.resetKeys.length === 0) {
      return;
    }

    const seq = ++opSeq;
    opAbort?.abort();
    const controller = new AbortController();
    opAbort = controller;
    operating.value = true;
    try {
      const updated = await settingApi.updateConfig(
        {
          revision: config.value.revision,
          updates: payload.updates,
          reset_keys: payload.resetKeys,
        },
        controller.signal
      );
      if (!active || seq !== opSeq) {
        return;
      }
      config.value = updated;
      clearPendingEdits();
      if (updated.pending_restart) {
        toast.warning(t('settings.saveSuccess'));
      } else {
        toast.success(t('settings.saved'));
      }
    } catch (error) {
      if (!active || seq !== opSeq || isAbortError(error)) {
        return;
      }
      if (isRevisionConflictError(error)) {
        revisionConflict.value = true;
        submitError.value = t('settings.conflictHint');
      } else {
        submitError.value =
          error instanceof Error && error.message ? error.message : t('settings.saveFailed');
      }
    } finally {
      if (opAbort === controller) {
        opAbort = undefined;
      }
      if (active && seq === opSeq) {
        operating.value = false;
      }
    }
  }

  onUnmounted(() => {
    active = false;
    loadSeq += 1;
    opSeq += 1;
    loadAbort?.abort();
    loadAbort = undefined;
    opAbort?.abort();
    opAbort = undefined;
    clearPendingEdits();
  });

  onMounted(() => {
    void fetchConfig();
  });

  return {
    config,
    loading,
    loadError,
    operating,
    searchText,
    appliedSearch,
    drafts,
    resetKeys,
    fieldErrors,
    submitError,
    revisionConflict,
    isResetDialogOpen,
    pendingResetKey,
    booleanValues,
    canWriteSettings,
    hasOpenDraftsOrResets,
    dirtyChangeCount,
    filteredConfig,
    errorId,
    fetchConfig,
    handleSearch,
    startEdit,
    cancelEdit,
    discardAllChanges,
    updateDraftText,
    updateBoolean,
    confirmReset,
    handleResetDialogOpenChange,
    stageReset,
    handleSave,
  };
}
