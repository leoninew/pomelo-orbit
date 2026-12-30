<template>
  <div class="app-toolbar-scroll" role="toolbar" :aria-label="t('dns.toolbar')">
    <div class="app-toolbar-row">
      <ComboboxSelect
        :model-value="zoneId"
        :options="zoneOptions"
        :aria-label="t('dns.zone')"
        :placeholder="t('dns.selectZone')"
        :disabled="zonesLoading || busy || zonesCount === 0"
        width-class="app-toolbar-select"
        @update:model-value="emit('select-zone', $event)"
      />
      <MultiSelectControl
        :model-value="recordTypes"
        :options="recordTypeOptions"
        :placeholder="t('dns.allTypes')"
        :aria-label="t('dns.type')"
        :disabled="zonesLoading || busy"
        width-class="w-48"
        @update:model-value="emit('select-types', $event)"
      />
      <SearchControl
        :model-value="searchText"
        :placeholder="t('dns.searchPlaceholder')"
        :loading="recordsLoading"
        :disabled="!zoneId || zonesLoading || busy"
        class="shrink-0"
        @update:model-value="emit('update:search-text', $event)"
        @search="emit('search')"
      />
      <div class="ml-auto flex shrink-0 items-center gap-2">
        <button
          type="button"
          class="app-button-primary"
          :disabled="!zoneId || zonesLoading || recordsLoading || busy"
          @click="emit('create')"
        >
          <Plus class="size-4" aria-hidden="true" />
          {{ t('dns.createTitle') }}
        </button>
        <router-link
          v-if="projectId && !busy"
          :to="projectPath(projectId, '/dns/domains')"
          class="app-button"
        >
          <Globe class="size-4" aria-hidden="true" />
          {{ t('dns.domainsTitle') }}
        </router-link>
        <button v-else type="button" class="app-button" disabled>
          <Globe class="size-4" aria-hidden="true" />
          {{ t('dns.domainsTitle') }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { Globe, Plus } from '@lucide/vue';
  import { useI18n } from 'vue-i18n';
  import ComboboxSelect from '@/components/ui/ComboboxSelect.vue';
  import MultiSelectControl from '@/components/ui/MultiSelectControl.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import type { SelectOption, SelectOptionValue } from '@/components/ui/SelectControl.vue';
  import { projectPath } from '@/router/projectScope';
  import { recordTypeOptions, type DNSRecordType } from '../dnsRecordTypes';

  defineProps<{
    projectId: string | null;
    zoneId: string;
    zoneOptions: SelectOption[];
    zonesCount: number;
    recordTypes: DNSRecordType[];
    searchText: string;
    zonesLoading: boolean;
    recordsLoading: boolean;
    busy: boolean;
  }>();

  const emit = defineEmits<{
    'select-zone': [value: string | number | null | undefined];
    'select-types': [values: SelectOptionValue[]];
    'update:search-text': [value: string];
    search: [];
    create: [];
  }>();

  const { t } = useI18n();
</script>
