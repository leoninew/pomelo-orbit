<template>
  <AppEmptyState v-if="records.length === 0">
    {{
      t(
        search
          ? 'dns.noSearchResults'
          : recordTypesLength === 0
            ? 'dns.noZoneRecords'
            : 'dns.noRecords'
      )
    }}
  </AppEmptyState>
  <div v-else class="overflow-x-auto">
    <table class="app-data-table min-w-[800px]">
      <thead>
        <tr>
          <th>{{ t('dns.name') }}</th>
          <th>{{ t('dns.type') }}</th>
          <th>{{ t('dns.address') }}</th>
          <th>{{ t('dns.ttl') }}</th>
          <th>{{ t('dns.proxy') }}</th>
          <th>{{ t('common.operation') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="record in records" :key="record.id">
          <td class="max-w-80 text-foreground"><AppTruncatedText :text="record.name" /></td>
          <td>
            <AppBadge variant="category">{{ record.type }}</AppBadge>
          </td>
          <td class="max-w-96 text-foreground">
            <AppTruncatedText :text="record.content" />
          </td>
          <td class="whitespace-nowrap">
            {{ record.ttl === 1 ? t('dns.automatic') : t('dns.seconds', { value: record.ttl }) }}
          </td>
          <td>
            <AppBadge variant="status" :tone="record.proxied ? 'warning' : 'default'">
              {{ record.proxied ? t('dns.proxied') : t('dns.dnsOnly') }}
            </AppBadge>
          </td>
          <td class="app-table-actions whitespace-nowrap">
            <div v-if="isManageableRecord(record)" class="flex items-center gap-3">
              <button
                type="button"
                class="app-link whitespace-nowrap"
                :disabled="busy || zonesLoading"
                :aria-label="t('dns.editRecord', { name: record.name })"
                @click="emit('edit', record)"
              >
                {{ t('common.edit') }}
              </button>
              <button
                type="button"
                class="app-link-danger whitespace-nowrap"
                :disabled="busy || zonesLoading"
                :aria-label="t('dns.deleteRecord', { name: record.name })"
                @click="emit('delete', record)"
              >
                {{ t('common.delete') }}
              </button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <ListPagination
    v-if="!loadError && records.length > 0"
    :current="page"
    :page-size="perPage"
    :total="total"
    :total-pages="pages"
    @change-page="emit('change-page', $event)"
    @change-page-size="emit('change-page-size', $event)"
  />
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import type { RecordResp } from '@/gen/proto/orbit/v1/dns/dns';
  import { isManageableRecord } from '../dnsRecordTypes';

  defineProps<{
    records: RecordResp[];
    search: string;
    recordTypesLength: number;
    loadError: string;
    busy: boolean;
    zonesLoading: boolean;
    page: number;
    perPage: number;
    total: number;
    pages: number;
  }>();

  const emit = defineEmits<{
    edit: [record: RecordResp];
    delete: [record: RecordResp];
    'change-page': [value: number];
    'change-page-size': [value: number];
  }>();

  const { t } = useI18n();
</script>
