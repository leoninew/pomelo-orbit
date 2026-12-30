<template>
  <form class="app-list-surface" novalidate @submit.prevent="emit('save')">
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
          <tr v-for="item in items" :key="item.key" :data-config-key="item.key">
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
                  @update:model-value="emit('update-draft-text', item.key, $event)"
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
                  @update:model-value="emit('update-boolean', item.key, $event)"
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
                  @update:model-value="emit('update-draft-text', item.key, $event)"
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
                  @update:model-value="emit('update-draft-text', item.key, $event)"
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
                  item.is_overridden ? 'text-[var(--orbit-signal-warning-ink)]' : 'text-foreground'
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
                      item.secret && item.next_value_known && hasDisplayableSecret(item.next_value)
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
                  @click="emit('save')"
                >
                  {{ dirtyChangeCount > 1 ? t('settings.saveAll') : t('common.save') }}
                </button>
                <button
                  type="button"
                  :disabled="operating"
                  :aria-label="t('settings.cancelSetting', { key: item.key })"
                  class="app-link-muted"
                  @click="emit('cancel-edit', item.key)"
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
                  @click="emit('start-edit', item)"
                >
                  {{ t('common.edit') }}
                </button>
                <button
                  type="button"
                  :disabled="operating || !item.is_overridden"
                  :aria-label="t('settings.resetSetting', { key: item.key })"
                  class="app-link-muted"
                  @click="emit('confirm-reset', item.key)"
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
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import SensitiveValue from '@/components/ui/SensitiveValue.vue';
  import type { ConfigItemResp } from '@/gen/proto/orbit/v1/settings/settings';
  import {
    displayConfigValue,
    hasDisplayableSecret,
    type SettingDraft,
    type SettingFieldErrorKey,
  } from '../settingsForm';

  defineProps<{
    items: ConfigItemResp[];
    canWriteSettings: boolean;
    operating: boolean;
    dirtyChangeCount: number;
    drafts: Record<string, SettingDraft>;
    resetKeys: Set<string>;
    fieldErrors: Record<string, SettingFieldErrorKey>;
    booleanValues: string[];
    errorId: (key: string) => string;
  }>();

  const emit = defineEmits<{
    save: [];
    'update-draft-text': [key: string, value: string | number];
    'update-boolean': [key: string, value: string | number | null | undefined];
    'start-edit': [item: ConfigItemResp];
    'cancel-edit': [key: string];
    'confirm-reset': [key: string];
  }>();

  const { t } = useI18n();
</script>
