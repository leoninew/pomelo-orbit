<template>
  <DetailInfoCard :title="t('service.componentDetail.endpointsTitle')">
    <AppEmptyState v-if="rows.length === 0" size="compact" />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table table-fixed min-w-[1080px]">
        <colgroup>
          <col class="w-[12%]" />
          <col class="w-[13%]" />
          <col class="w-[25%]" />
          <col class="w-[35%]" />
          <col class="w-[15%]" />
        </colgroup>
        <thead>
          <tr>
            <th>{{ t('service.componentDetail.endpointIdentity') }}</th>
            <th>{{ t('service.componentDetail.endpointContract') }}</th>
            <th>{{ t('service.componentDetail.defaultValue') }}</th>
            <th>{{ t('service.componentDetail.currentValue') }}</th>
            <th>{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="endpoint in rows" :key="endpoint.identity">
            <td class="max-w-0 text-foreground">
              <AppTruncatedText :text="endpoint.identity" />
            </td>
            <td>
              <AppBadge variant="pill">{{ endpoint.protocol }}</AppBadge>
              / {{ endpoint.container_port }}
            </td>
            <td class="max-w-0 text-muted-foreground">
              <dl class="space-y-1">
                <div
                  v-for="field in endpointFields(endpoint.protocol, endpoint.base.mode)"
                  :key="field.key"
                  class="flex min-w-0 gap-2"
                >
                  <dt class="shrink-0">{{ t(field.labelKey) }}</dt>
                  <dd class="min-w-0">
                    <AppTruncatedText :text="displayValue(endpoint.base[field.key])" />
                  </dd>
                </div>
              </dl>
            </td>
            <td class="max-w-0">
              <span v-if="endpoint.deleted" class="text-[var(--orbit-signal-warning-ink)]">-</span>
              <dl v-else class="space-y-1">
                <div
                  v-for="field in endpointFields(endpoint.protocol, endpoint.value.mode)"
                  :key="field.key"
                  class="flex min-w-0 gap-2"
                >
                  <dt class="shrink-0 text-muted-foreground">{{ t(field.labelKey) }}</dt>
                  <dd
                    class="min-w-0"
                    :class="
                      endpoint.value[field.key] !== endpoint.base[field.key]
                        ? 'text-[var(--orbit-signal-warning-ink)]'
                        : 'text-foreground'
                    "
                  >
                    <AppTruncatedText :text="displayValue(endpoint.value[field.key])" />
                  </dd>
                </div>
              </dl>
            </td>
            <td class="app-table-actions">
              <div class="flex h-9 items-center gap-2">
                <button
                  v-if="!endpoint.deleted"
                  type="button"
                  class="app-link"
                  :disabled="operating"
                  @click="emit('edit', endpoint)"
                >
                  {{ t('common.edit') }}
                </button>
                <button
                  v-if="endpoint.deleted"
                  type="button"
                  class="app-link"
                  :disabled="operating"
                  @click="emit('reset', endpoint)"
                >
                  {{ t('service.componentDetail.reset') }}
                </button>
                <button
                  v-else-if="endpointHasChanges(endpoint)"
                  type="button"
                  class="app-link-muted"
                  :disabled="operating"
                  @click="emit('reset', endpoint)"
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
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import { endpointFields, endpointHasChanges, type EndpointRow } from '../serviceComponentOverlay';

  defineProps<{
    rows: EndpointRow[];
    operating: boolean;
  }>();

  const emit = defineEmits<{
    edit: [row: EndpointRow];
    reset: [row: EndpointRow];
  }>();

  const { t } = useI18n();

  function displayValue(value: string): string {
    return value || '-';
  }
</script>
