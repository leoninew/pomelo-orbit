<template>
  <DetailInfoCard :title="t('service.componentDetail.resourcesTitle')">
    <template #actions>
      <button
        v-if="deleted"
        type="button"
        class="app-link"
        :disabled="operating"
        @click="emit('reset-all')"
      >
        {{ t('service.componentDetail.reset') }}
      </button>
    </template>
    <AppEmptyState v-if="fields.length === 0" size="compact" />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table table-fixed min-w-[760px]">
        <colgroup>
          <col class="w-[25%]" />
          <col class="w-[30%]" />
          <col class="w-[30%]" />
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
          <tr v-for="field in fields" :key="field.key">
            <td class="text-foreground">{{ t(field.labelKey) }}</td>
            <td class="max-w-0 text-muted-foreground">
              <AppTruncatedText :text="displayValue(field.base)" />
            </td>
            <td class="max-w-0">
              <div v-if="editingKey === field.key">
                <AppInput
                  :model-value="editingValue"
                  :aria-label="t(field.labelKey)"
                  :disabled="operating"
                  @update:model-value="emit('update:editing-value', String($event ?? ''))"
                />
              </div>
              <AppTruncatedText
                v-else
                :text="deleted ? '-' : displayValue(field.value)"
                class="h-9 leading-9"
                :class="
                  deleted || field.value !== field.base
                    ? 'text-[var(--orbit-signal-warning-ink)]'
                    : 'text-foreground'
                "
              />
            </td>
            <td class="app-table-actions">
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
              <div v-else-if="!deleted" class="flex h-9 items-center gap-2">
                <button
                  type="button"
                  class="app-link"
                  :disabled="operating"
                  @click="emit('edit', field)"
                >
                  {{ t('common.edit') }}
                </button>
                <button
                  v-if="field.value !== field.base"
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
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import type { ResourceField, ResourceFieldKey } from '../serviceComponentOverlay';

  defineProps<{
    fields: ResourceField[];
    deleted: boolean;
    editingKey: ResourceFieldKey | null;
    editingValue: string;
    operating: boolean;
  }>();

  const emit = defineEmits<{
    'update:editing-value': [value: string];
    edit: [field: ResourceField];
    cancel: [];
    reset: [field: ResourceField];
    'reset-all': [];
  }>();

  const { t } = useI18n();

  function displayValue(value: string): string {
    return value || '-';
  }
</script>
