<template>
  <DetailInfoCard :title="t('service.componentDetail.runtimeTitle')">
    <div class="overflow-x-auto">
      <table class="app-data-table table-fixed min-w-[760px]">
        <colgroup>
          <col class="w-[24%]" />
          <col class="w-[28%]" />
          <col class="w-[33%]" />
          <col class="w-[15%]" />
        </colgroup>
        <thead>
          <tr>
            <th>{{ t('service.componentDetail.field') }}</th>
            <th>{{ t('service.componentDetail.defaultValue') }}</th>
            <th>{{ t('service.componentDetail.currentValue') }}</th>
            <th>{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="field in rows" :key="field.key">
            <td class="text-foreground">{{ field.label }}</td>
            <td class="max-w-0 text-muted-foreground">
              <AppTruncatedText
                :text="displayValue(field.state.base)"
                :class="{ 'app-code-content': field.kind === 'textarea' }"
              />
            </td>
            <td class="max-w-0">
              <SelectControl
                v-if="editingKey === field.key && field.kind === 'select'"
                :model-value="editingValue"
                :options="field.values"
                :disabled="operating"
                :aria-label="field.label"
                @update:model-value="emit('update:editing-value', String($event ?? ''))"
              />
              <AppInput
                v-else-if="editingKey === field.key && field.kind === 'input'"
                :model-value="editingValue"
                :disabled="operating"
                :class="fieldError(field) ? 'app-input-error' : ''"
                :aria-label="field.label"
                :aria-invalid="fieldError(field) ? 'true' : undefined"
                :aria-describedby="fieldError(field) ? `identity-${field.key}-error` : undefined"
                @update:model-value="emit('update:editing-value', String($event ?? ''))"
              />
              <AppTextarea
                v-else-if="editingKey === field.key && field.kind === 'textarea'"
                :model-value="editingValue"
                :disabled="operating"
                class="app-code-content"
                :aria-label="field.label"
                rows="3"
                @update:model-value="emit('update:editing-value', String($event ?? ''))"
              />
              <AppTruncatedText
                v-else
                :text="displayValue(field.state.value)"
                class="h-9 leading-9"
                :class="[
                  field.kind === 'textarea' ? 'app-code-content' : '',
                  runtimeFieldDiffers(field.state)
                    ? 'text-[var(--orbit-signal-warning-ink)]'
                    : 'text-foreground',
                ]"
              />
              <p
                v-if="fieldError(field)"
                :id="`identity-${field.key}-error`"
                class="app-field-error"
                role="alert"
              >
                {{ fieldError(field) }}
              </p>
            </td>
            <td class="app-table-actions whitespace-nowrap">
              <div v-if="editingKey === field.key" class="flex h-9 items-center gap-2">
                <button
                  type="button"
                  class="app-link-muted"
                  :disabled="operating"
                  @click="emit('cancel')"
                >
                  {{ t('common.cancel') }}
                </button>
              </div>
              <div v-else class="flex h-9 items-center gap-2">
                <button
                  type="button"
                  class="app-link"
                  :disabled="operating"
                  @click="emit('edit', field)"
                >
                  {{ t('common.edit') }}
                </button>
                <button
                  v-if="field.state.overridden"
                  type="button"
                  class="app-link-muted"
                  :disabled="operating"
                  @click="emit('reset', field)"
                >
                  {{ t('service.componentDetail.reset') }}
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import {
    runtimeFieldDiffers,
    type RuntimeFieldKey,
    type RuntimeFieldState,
  } from '../serviceComponentOverlay';

  export interface RuntimeRowItem {
    key: RuntimeFieldKey;
    label: string;
    kind: 'input' | 'textarea' | 'select';
    values: string[];
    state: RuntimeFieldState;
  }

  defineProps<{
    rows: RuntimeRowItem[];
    editingKey: RuntimeFieldKey | null;
    editingValue: string;
    operating: boolean;
    fieldError: (field: RuntimeRowItem) => string;
  }>();

  const emit = defineEmits<{
    'update:editing-value': [value: string];
    edit: [field: RuntimeRowItem];
    cancel: [];
    reset: [field: RuntimeRowItem];
  }>();

  const { t } = useI18n();

  function displayValue(value: string): string {
    return value || '-';
  }
</script>
