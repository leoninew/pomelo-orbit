<template>
  <div class="space-y-6">
    <DNSRecordsToolbar
      v-model:search-text="searchText"
      :project-id="activeProjectId"
      :zone-id="zoneId"
      :zone-options="zoneOptions"
      :zones-count="zones.length"
      :record-types="recordTypes"
      :zones-loading="zonesLoading"
      :records-loading="recordsLoading"
      :busy="busy"
      @select-zone="selectZone"
      @select-types="selectTypes"
      @search="searchRecords"
      @create="openCreator"
    />

    <div class="app-list-surface">
      <AppEmptyState v-if="!activeProjectId">
        {{ t('dns.selectProject') }}
      </AppEmptyState>
      <AppLoadingState v-else-if="zonesLoading || recordsLoading" />
      <div v-else-if="loadError" class="space-y-3 py-16 text-center">
        <p class="text-sm text-destructive" role="alert">{{ loadError }}</p>
        <router-link
          v-if="loadErrorCode === 'dns_not_configured' && activeProjectId"
          :to="projectPath(activeProjectId, '/dns/domains')"
          class="app-link"
        >
          {{ t('dns.configureToken') }}
        </router-link>
        <div
          v-else-if="loadErrorCode === 'dns_zone_not_enabled' && activeProjectId"
          class="flex flex-wrap items-center justify-center gap-4"
        >
          <router-link :to="projectPath(activeProjectId, '/dns/domains')" class="app-link">
            {{ t('dns.goToDomainManagement') }}
          </router-link>
          <button
            type="button"
            class="app-link"
            :disabled="zonesLoading || recordsLoading"
            @click="retryLoad"
          >
            {{ t('common.retry') }}
          </button>
        </div>
        <button
          v-else
          type="button"
          class="app-link mx-auto block"
          :disabled="zonesLoading || recordsLoading"
          @click="retryLoad"
        >
          {{ t('common.retry') }}
        </button>
      </div>
      <AppEmptyState v-else-if="zones.length === 0">
        <div class="space-y-3">
          <p>{{ t('dns.noEnabledZones') }}</p>
          <router-link
            v-if="activeProjectId"
            :to="projectPath(activeProjectId, '/dns/domains')"
            class="app-link inline-block"
          >
            {{ t('dns.goToDomainManagement') }}
          </router-link>
        </div>
      </AppEmptyState>
      <AppEmptyState v-else-if="!zoneId">{{ t('dns.selectZone') }}</AppEmptyState>
      <DNSRecordsTable
        v-else
        :records="records"
        :search="search"
        :record-types-length="recordTypes.length"
        :load-error="loadError"
        :busy="busy"
        :zones-loading="zonesLoading"
        :page="page"
        :per-page="perPage"
        :total="total"
        :pages="pages"
        @edit="openEditor"
        @delete="openDelete"
        @change-page="changePage"
        @change-page-size="changePageSize"
      />
    </div>
  </div>

  <DNSRecordFormDialog
    :open="formDialogOpen"
    :mode="formDialogMode"
    :initial-type="recordTypes.length === 1 && recordTypes[0] === 'CNAME' ? 'CNAME' : 'A'"
    :record="editingRecord"
    :busy="saving || creating"
    :submit-error="formSubmitError"
    @update:open="handleFormDialogOpenChange"
    @submit="handleFormSubmit"
  />

  <DNSRecordDeleteDialog
    :open="pendingDelete !== null"
    :record-name="pendingDelete?.name"
    :busy="deleting"
    :submit-error="deleteError"
    @update:open="handleDeleteDialogOpenChange"
    @confirm="deleteRecord"
  />
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import { projectPath } from '@/router/projectScope';
  import DNSRecordDeleteDialog from './components/DNSRecordDeleteDialog.vue';
  import DNSRecordFormDialog from './components/DNSRecordFormDialog.vue';
  import DNSRecordsTable from './components/DNSRecordsTable.vue';
  import DNSRecordsToolbar from './components/DNSRecordsToolbar.vue';
  import { useDNSRecords } from './useDNSRecords';

  const { t } = useI18n();
  const {
    activeProjectId,
    zones,
    records,
    zoneId,
    recordTypes,
    zoneOptions,
    searchText,
    search,
    page,
    perPage,
    total,
    pages,
    zonesLoading,
    recordsLoading,
    loadError,
    loadErrorCode,
    formDialogOpen,
    formDialogMode,
    editingRecord,
    formSubmitError,
    saving,
    creating,
    pendingDelete,
    deleteError,
    deleting,
    busy,
    retryLoad,
    selectZone,
    selectTypes,
    searchRecords,
    changePage,
    changePageSize,
    openCreator,
    openEditor,
    handleFormDialogOpenChange,
    handleFormSubmit,
    openDelete,
    handleDeleteDialogOpenChange,
    deleteRecord,
  } = useDNSRecords();
</script>
