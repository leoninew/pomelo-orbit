<template>
  <div class="space-y-6">
    <div class="app-toolbar-simple" role="toolbar" :aria-label="t('settings.toolbar')">
      <SearchControl
        v-model="searchText"
        :placeholder="t('settings.searchPlaceholder')"
        :disabled="loading || operating"
        :loading="loading"
        @search="handleSearch"
      />
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="app-button"
          :disabled="loading || operating"
          @click="fetchConfig"
        >
          <RefreshCw class="size-4" aria-hidden="true" />
          {{ t('common.refresh') }}
        </button>
        <template v-if="canWriteSettings && hasOpenDraftsOrResets">
          <button type="button" class="app-button" :disabled="operating" @click="discardAllChanges">
            {{ t('settings.discardAll') }}
          </button>
          <button
            type="button"
            class="app-button-primary"
            :disabled="operating || dirtyChangeCount === 0"
            @click="handleSave"
          >
            {{ dirtyChangeCount > 1 ? t('settings.saveAll') : t('common.save') }}
          </button>
        </template>
      </div>
    </div>

    <div
      v-if="config?.pending_restart"
      class="app-tip border-[var(--orbit-signal-warning-border)] bg-[var(--orbit-signal-warning-soft)] text-[var(--orbit-signal-warning-ink)]"
    >
      <p class="text-sm">{{ t('settings.restartWarning') }}</p>
    </div>
    <p v-if="config?.next_config_error" class="app-field-error" role="alert">
      {{ config.next_config_error }}
    </p>
    <div v-if="submitError" class="flex flex-wrap items-center gap-3">
      <p class="app-field-error" role="alert">{{ submitError }}</p>
      <button
        v-if="revisionConflict"
        type="button"
        class="app-link text-sm"
        :disabled="loading || operating"
        @click="fetchConfig"
      >
        {{ t('common.refresh') }}
      </button>
    </div>

    <div v-if="loading" class="app-list-surface">
      <AppLoadingState />
    </div>
    <div v-else-if="loadError" class="app-list-surface">
      <div class="flex flex-col items-center gap-3 py-16 text-center">
        <p class="text-sm text-destructive" role="alert">{{ loadError }}</p>
        <button type="button" class="app-button" :disabled="loading" @click="fetchConfig">
          {{ t('common.retry') }}
        </button>
      </div>
    </div>
    <div v-else-if="filteredConfig.length === 0" class="app-list-surface">
      <AppEmptyState
        :message="appliedSearch.trim() ? t('settings.noMatch') : t('settings.noConfig')"
      />
    </div>
    <form v-else class="app-list-surface" novalidate @submit.prevent="handleSave">
      <div class="overflow-x-auto">
        <table class="app-data-table table-fixed min-w-[960px]">
          <colgroup>
            <col class="w-[25%]" />
            <col class="w-[30%]" />
            <col :class="canWriteSettings ? 'w-[30%]' : 'w-[45%]'" />
            <col v-if="canWriteSettings" class="w-[15%]" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('settings.configKey') }}</th>
              <th>{{ t('settings.defaultValue') }}</th>
              <th>{{ t('settings.currentValue') }}</th>
              <th v-if="canWriteSettings">{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in filteredConfig" :key="item.key" :data-config-key="item.key">
              <td
                class="max-w-0 text-foreground"
                :title="item.description ? `${item.key}: ${item.description}` : item.key"
              >
                <span
                  class="app-code-content block truncate"
                  :class="
                    item.description
                      ? 'cursor-help underline decoration-dotted underline-offset-4'
                      : ''
                  "
                >
                  {{ item.key }}
                </span>
              </td>
              <td class="max-w-0 text-muted-foreground">
                <SensitiveValue
                  v-if="item.secret && hasDisplayableSecret(item.default)"
                  class="app-code-content"
                  :value="displayConfigValue(item.default, t('settings.unknown'))"
                  :label="item.key"
                  :show-label="t('settings.showValue')"
                  :hide-label="t('settings.hideValue')"
                />
                <AppTruncatedText
                  v-else
                  class="app-code-content"
                  :text="displayConfigValue(item.default, t('settings.unknown'))"
                />
              </td>
              <td class="max-w-0">
                <div v-if="drafts[item.key]" class="space-y-2">
                  <AppInput
                    v-if="item.secret"
                    :model-value="drafts[item.key]!.text"
                    type="password"
                    autocomplete="new-password"
                    spellcheck="false"
                    :clearable="false"
                    :placeholder="t('common.emptyKeepUnchanged')"
                    class="app-code-content max-w-full"
                    :class="{ 'app-input-error': fieldErrors[item.key] }"
                    :aria-label="item.key"
                    :aria-invalid="fieldErrors[item.key] ? 'true' : undefined"
                    :aria-describedby="fieldErrors[item.key] ? errorId(item.key) : undefined"
                    :disabled="operating"
                    @update:model-value="updateDraftText(item.key, $event)"
                  />
                  <SelectControl
                    v-else-if="item.type === 'boolean'"
                    :model-value="drafts[item.key]!.text"
                    :options="booleanValues"
                    :disabled="operating"
                    :invalid="Boolean(fieldErrors[item.key])"
                    :aria-invalid="fieldErrors[item.key] ? 'true' : undefined"
                    :aria-describedby="fieldErrors[item.key] ? errorId(item.key) : undefined"
                    :aria-label="item.key"
                    width-class="w-28"
                    @update:model-value="updateBoolean(item.key, $event)"
                  />
                  <AppTextarea
                    v-else-if="item.type === 'string_list'"
                    :model-value="drafts[item.key]!.text"
                    class="app-code-content"
                    :class="{ 'app-input-error': fieldErrors[item.key] }"
                    :aria-label="item.key"
                    :aria-invalid="fieldErrors[item.key] ? 'true' : undefined"
                    :aria-describedby="fieldErrors[item.key] ? errorId(item.key) : undefined"
                    :disabled="operating"
                    @update:model-value="updateDraftText(item.key, $event)"
                  />
                  <AppInput
                    v-else
                    :model-value="drafts[item.key]!.text"
                    type="text"
                    :inputmode="item.type === 'integer' ? 'numeric' : undefined"
                    class="app-code-content max-w-full"
                    :class="{ 'app-input-error': fieldErrors[item.key] }"
                    :aria-label="item.key"
                    :aria-invalid="fieldErrors[item.key] ? 'true' : undefined"
                    :aria-describedby="fieldErrors[item.key] ? errorId(item.key) : undefined"
                    :disabled="operating"
                    @update:model-value="updateDraftText(item.key, $event)"
                  />
                  <p
                    v-if="fieldErrors[item.key]"
                    :id="errorId(item.key)"
                    class="app-field-error"
                    role="alert"
                  >
                    {{ t(`settings.${fieldErrors[item.key]}`) }}
                  </p>
                </div>
                <div
                  v-else
                  class="min-w-0"
                  :class="
                    item.is_overridden
                      ? 'text-[var(--orbit-signal-warning-ink)]'
                      : 'text-foreground'
                  "
                >
                  <SensitiveValue
                    v-if="item.secret && hasDisplayableSecret(item.value)"
                    class="app-code-content"
                    :value="displayConfigValue(item.value, t('settings.unknown'))"
                    :label="item.key"
                    :show-label="t('settings.showValue')"
                    :hide-label="t('settings.hideValue')"
                  />
                  <AppTruncatedText
                    v-else
                    class="app-code-content"
                    :text="displayConfigValue(item.value, t('settings.unknown'))"
                  />
                  <div
                    v-if="item.pending_restart"
                    class="mt-1 flex flex-wrap items-center gap-1.5 text-sm text-muted-foreground"
                  >
                    <template
                      v-if="
                        item.secret &&
                        item.next_value_known &&
                        hasDisplayableSecret(item.next_value)
                      "
                    >
                      <span>{{ t('settings.nextValuePrefix', { value: '' }) }}</span>
                      <SensitiveValue
                        class="app-code-content"
                        :value="displayConfigValue(item.next_value, t('settings.unknown'))"
                        :label="item.key"
                        :show-label="t('settings.showValue')"
                        :hide-label="t('settings.hideValue')"
                      />
                    </template>
                    <span v-else class="break-all">
                      {{
                        t('settings.nextValuePrefix', {
                          value: item.next_value_known
                            ? displayConfigValue(item.next_value, t('settings.unknown'))
                            : t('settings.unknown'),
                        })
                      }}
                    </span>
                  </div>
                  <p
                    v-if="resetKeys.has(item.key)"
                    class="mt-1 text-sm text-[var(--orbit-signal-warning-ink)]"
                  >
                    {{ t('settings.resetPending') }}
                  </p>
                </div>
              </td>
              <td v-if="canWriteSettings" class="app-table-actions whitespace-nowrap">
                <div v-if="drafts[item.key] || resetKeys.has(item.key)" class="flex gap-2">
                  <button
                    type="button"
                    :disabled="operating || dirtyChangeCount === 0"
                    :aria-label="t('settings.saveSetting', { key: item.key })"
                    class="app-link"
                    @click="handleSave"
                  >
                    {{ dirtyChangeCount > 1 ? t('settings.saveAll') : t('common.save') }}
                  </button>
                  <button
                    type="button"
                    :disabled="operating"
                    :aria-label="t('settings.cancelSetting', { key: item.key })"
                    class="app-link-muted"
                    @click="cancelEdit(item.key)"
                  >
                    {{ t('common.cancel') }}
                  </button>
                </div>
                <div v-else class="flex gap-2">
                  <button
                    type="button"
                    :disabled="operating"
                    :aria-label="t('settings.editSetting', { key: item.key })"
                    class="app-link"
                    @click="startEdit(item)"
                  >
                    {{ t('common.edit') }}
                  </button>
                  <button
                    type="button"
                    :disabled="operating || !item.is_overridden"
                    :aria-label="t('settings.resetSetting', { key: item.key })"
                    class="app-link-muted"
                    @click="confirmReset(item.key)"
                  >
                    {{ t('common.reset') }}
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>

    <SettingResetDialog
      :open="isResetDialogOpen"
      :setting-key="pendingResetKey"
      :busy="operating"
      @update:open="handleResetDialogOpenChange"
      @confirm="stageReset"
    />
  </div>
</template>

<script setup lang="ts">
  import { RefreshCw } from '@lucide/vue';
  import { computed, onMounted, onUnmounted, ref, useId } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { settingApi } from '@/api/settings/settings';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import SensitiveValue from '@/components/ui/SensitiveValue.vue';
  import { useToast } from '@/composables/useToast';
  import { PERMISSIONS } from '@/constants/permissions';
  import type { ConfigItemResp, SystemConfigResp } from '@/gen/proto/orbit/v1/settings/settings';
  import { useAuthStore } from '@/stores/auth';
  import { isAbortError } from '@/utils/api-error';
  import SettingResetDialog from './components/SettingResetDialog.vue';
  import {
    buildSettingsUpdatePayload,
    createSettingDraft,
    displayConfigValue,
    hasDisplayableSecret,
    isDraftDirty,
    isRevisionConflictError,
    type SettingDraft,
    type SettingFieldErrorKey,
  } from './settingsForm';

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
</script>
