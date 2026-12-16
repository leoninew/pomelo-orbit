<template>
  <div class="space-y-6">
    <ToolbarRoot class="flex items-center justify-between gap-6" aria-label="系统设置工具栏">
      <SearchControl
        v-model="searchText"
        :placeholder="t('settings.searchPlaceholder')"
        :loading="configLoading"
        @search="handleSearch"
      />
    </ToolbarRoot>

    <div
      v-if="config?.pending_restart"
      class="app-tip border-[var(--orbit-signal-warning-border)] bg-[var(--orbit-signal-warning-soft)] text-[var(--orbit-signal-warning-ink)]"
    >
      <p class="text-sm">{{ t('settings.restartWarning') }}</p>
    </div>
    <p v-if="config?.next_config_error" class="app-field-error" role="alert">
      {{ config.next_config_error }}
    </p>
    <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>

    <div v-if="configLoading" class="app-list-surface">
      <AppLoadingState />
    </div>
    <div v-else-if="configStatus === 'error'" class="app-list-surface">
      <div class="py-16 text-center text-destructive">
        <p class="text-sm">{{ configError || t('settings.loadFailed') }}</p>
      </div>
    </div>
    <div v-else-if="filteredConfig.length === 0" class="app-list-surface">
      <AppEmptyState />
    </div>
    <div v-else class="app-list-surface">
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
                  class="block truncate"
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
                  v-if="item.secret"
                  :value="displayConfigValue(item.default)"
                  :label="item.key"
                  :show-label="t('settings.showValue')"
                  :hide-label="t('settings.hideValue')"
                />
                <AppTruncatedText v-else :text="displayConfigValue(item.default)" />
              </td>
              <td class="max-w-0">
                <div v-if="drafts[item.key]" class="space-y-2">
                  <SelectControl
                    v-if="item.type === 'boolean'"
                    v-model="drafts[item.key]!.text"
                    :options="booleanValues"
                    :disabled="operating"
                    :aria-label="item.key"
                    width-class="w-28"
                  />
                  <AppTextarea
                    v-else-if="item.type === 'string_list'"
                    v-model="drafts[item.key]!.text"
                    class="min-h-24"
                    :aria-label="item.key"
                    :disabled="operating"
                  />
                  <AppInput
                    v-else
                    :model-value="drafts[item.key]!.text"
                    :type="item.type === 'integer' ? 'number' : item.secret ? 'password' : 'text'"
                    step="1"
                    class="h-9 max-w-full"
                    :class="{ 'app-input-error': fieldErrors[item.key] }"
                    :aria-label="item.key"
                    :aria-invalid="!!fieldErrors[item.key]"
                    :disabled="operating"
                    @input="updateText(item.key, $event)"
                  />
                  <p v-if="fieldErrors[item.key]" class="app-field-error" role="alert">
                    {{ fieldErrors[item.key] }}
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
                    v-if="item.secret"
                    :value="displayConfigValue(item.value)"
                    :label="item.key"
                    :show-label="t('settings.showValue')"
                    :hide-label="t('settings.hideValue')"
                  />
                  <AppTruncatedText v-else :text="displayConfigValue(item.value)" />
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
                  <button :disabled="operating" class="app-link" @click="handleSave">
                    {{ changeCount > 1 ? t('settings.saveAll') : t('common.save') }}
                  </button>
                  <button
                    :disabled="operating"
                    class="text-muted-foreground hover:text-foreground"
                    @click="cancelEdit(item.key)"
                  >
                    {{ t('common.cancel') }}
                  </button>
                </div>
                <div v-else class="flex gap-2">
                  <button :disabled="operating" class="app-link" @click="startEdit(item)">
                    {{ t('common.edit') }}
                  </button>
                  <button
                    :disabled="operating || !item.is_overridden"
                    class="text-muted-foreground hover:text-foreground"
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
    </div>

    <AppDialog
      v-model:open="isResetDialogOpen"
      :title="t('settings.resetDialog.title')"
      width-class="w-[min(400px,calc(100vw-32px))]"
    >
      <p class="text-sm text-muted-foreground">{{ t('settings.resetDialog.description') }}</p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          @cancel="isResetDialogOpen = false"
          @confirm="stageReset"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import { computed, onMounted, ref } from 'vue';
  import { ToolbarRoot } from 'reka-ui';
  import { useI18n } from 'vue-i18n';
  import { settingApi } from '@/api/settings/settings';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import SensitiveValue from '@/components/ui/SensitiveValue.vue';
  import { useStatusAsync } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import { PERMISSIONS } from '@/constants/permissions';
  import { useAuthStore } from '@/stores/auth';
  import type {
    ConfigItemResp,
    ConfigUpdateItem,
    SystemConfigResp,
  } from '@/gen/proto/orbit/v1/settings/settings';

  interface Draft {
    text: string;
  }
  const { t } = useI18n();
  const authStore = useAuthStore();
  const toast = useToast();
  const config = ref<SystemConfigResp>();
  const searchText = ref('');
  const appliedSearch = ref('');
  const drafts = ref<Record<string, Draft>>({});
  const resetKeys = ref(new Set<string>());
  const fieldErrors = ref<Record<string, string>>({});
  const submitError = ref('');
  const isResetDialogOpen = ref(false);
  const pendingResetKey = ref('');
  const booleanValues = ['true', 'false'];
  const {
    status: configStatus,
    error: configError,
    loading: configLoading,
    execute,
  } = useStatusAsync();
  const { loading: operating, execute: executeOp } = useStatusAsync();
  const canWriteSettings = computed(() => authStore.hasPermission(PERMISSIONS.SETTING_WRITE));
  const changeCount = computed(() => Object.keys(drafts.value).length + resetKeys.value.size);
  const filteredConfig = computed(() => {
    const search = appliedSearch.value.trim().toLowerCase();
    return (config.value?.items || []).filter(
      (item) =>
        !search ||
        item.key.toLowerCase().includes(search) ||
        item.description.toLowerCase().includes(search)
    );
  });

  function displayConfigValue(value: unknown) {
    if (value === null || value === undefined) {
      return t('settings.unknown');
    }
    if (Array.isArray(value)) {
      return JSON.stringify(value);
    }
    return value === '' ? '""' : String(value);
  }

  async function fetchConfig() {
    try {
      await execute(async () => {
        config.value = await settingApi.getConfig();
      });
    } catch {
      toast.error(t('settings.loadFailed'));
    }
  }

  function handleSearch() {
    appliedSearch.value = searchText.value;
  }

  function startEdit(item: ConfigItemResp) {
    if (!canWriteSettings.value || operating.value) {
      return;
    }
    const value = item.is_overridden ? item.override_value : (item.default ?? item.value);
    drafts.value[item.key] = {
      text: Array.isArray(value) ? value.join('\n') : String(value ?? ''),
    };
    submitError.value = '';
  }

  function cancelEdit(key: string) {
    delete drafts.value[key];
    resetKeys.value.delete(key);
    delete fieldErrors.value[key];
    submitError.value = '';
  }

  function updateText(key: string, event: Event) {
    const draft = drafts.value[key];
    if (draft) {
      draft.text = (event.target as HTMLInputElement).value;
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

  function stageReset() {
    resetKeys.value.add(pendingResetKey.value);
    delete drafts.value[pendingResetKey.value];
    delete fieldErrors.value[pendingResetKey.value];
    isResetDialogOpen.value = false;
  }

  async function handleSave() {
    if (!canWriteSettings.value || !config.value || !changeCount.value || operating.value) {
      return;
    }
    fieldErrors.value = {};
    submitError.value = '';
    const updates: ConfigUpdateItem[] = [];
    for (const item of config.value.items) {
      const draft = drafts.value[item.key];
      if (!draft) {
        continue;
      }
      let value: unknown = draft.text;
      if (item.type === 'boolean') {
        value = draft.text === 'true';
      } else if (item.type === 'integer') {
        const number = Number(draft.text);
        if (!draft.text.trim() || !Number.isSafeInteger(number)) {
          fieldErrors.value[item.key] = t('settings.integerRequired');
          continue;
        }
        value = number;
      } else if (item.type === 'string_list') {
        value = draft.text === '' ? [] : draft.text.split('\n');
      }
      updates.push({ key: item.key, value });
    }
    if (Object.keys(fieldErrors.value).length) {
      return;
    }
    const request = { revision: config.value.revision, updates, reset_keys: [...resetKeys.value] };
    try {
      await executeOp(async () => {
        config.value = await settingApi.updateConfig(request);
        drafts.value = {};
        resetKeys.value = new Set();
        if (config.value.pending_restart) {
          toast.warning(t('settings.saveSuccess'));
        } else {
          toast.success(t('settings.saved'));
        }
      });
    } catch (error) {
      submitError.value = error instanceof Error ? error.message : t('settings.saveFailed');
    }
  }

  onMounted(fetchConfig);
</script>
