<template>
  <DetailInfoCard :title="t('service.componentDetail.mountsTitle')">
    <AppEmptyState v-if="rows.length === 0" size="compact" />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table min-w-[760px]">
        <thead>
          <tr>
            <th>{{ t('application.componentDetail.fields.sourceType') }}</th>
            <th>{{ t('application.componentDetail.fields.source') }}</th>
            <th>{{ t('application.componentDetail.fields.target') }}</th>
            <th>{{ t('application.componentDetail.fields.readOnly') }}</th>
            <th>{{ t('application.componentDetail.fields.shared') }}</th>
            <th class="w-48">{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="mount in rows" :key="mount.target">
            <td class="min-w-28 text-foreground">
              {{ mountTypeLabel(mount.source_type) }}
            </td>
            <td
              class="min-w-56 break-all"
              :class="
                mount.deleted || mountHasChanges(mount)
                  ? 'text-[var(--orbit-signal-warning-ink)]'
                  : 'text-foreground'
              "
            >
              {{ mount.deleted ? '-' : displayValue(mount.values.source) }}
            </td>
            <td class="min-w-56 break-all text-foreground">
              {{ mount.target }}
            </td>
            <td class="min-w-20 text-foreground">
              {{
                mount.source_type === 'controlled_file'
                  ? '-'
                  : mount.values.read_only
                    ? t('common.yes')
                    : t('common.no')
              }}
            </td>
            <td>{{ mount.shared ? t('common.yes') : t('common.no') }}</td>
            <td class="app-table-actions w-36">
              <div class="flex items-center gap-3">
                <button
                  v-if="!mount.deleted"
                  type="button"
                  class="app-link"
                  :disabled="operating"
                  @click="emit('edit', mount)"
                >
                  {{ t('common.edit') }}
                </button>
                <button
                  v-if="mount.deleted"
                  type="button"
                  class="app-link"
                  :disabled="operating"
                  @click="emit('reset', mount)"
                >
                  {{ t('service.componentDetail.reset') }}
                </button>
                <button
                  v-else-if="mountHasChanges(mount)"
                  type="button"
                  class="app-link-muted"
                  :disabled="operating"
                  @click="emit('reset', mount)"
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
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import {
    componentMountHasOverrides as mountHasChanges,
    type ServiceComponentMountRow,
  } from '../serviceComponentMount';

  defineProps<{
    rows: ServiceComponentMountRow[];
    operating: boolean;
  }>();

  const emit = defineEmits<{
    edit: [row: ServiceComponentMountRow];
    reset: [row: ServiceComponentMountRow];
  }>();

  const { t } = useI18n();

  function displayValue(value: string): string {
    return value || '-';
  }

  function mountTypeLabel(value: string): string {
    const labels: Record<string, string> = {
      directory: t('application.componentDetail.mountTypes.directory'),
      file: t('application.componentDetail.mountTypes.file'),
      named_volume: t('application.componentDetail.mountTypes.namedVolume'),
      controlled_file: t('application.componentDetail.mountTypes.controlledFile'),
    };
    return labels[value] ?? value;
  }
</script>
