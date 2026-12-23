<template>
  <div class="space-y-6">
    <div class="app-toolbar-scroll" role="toolbar" :aria-label="t('dns.toolbar')">
      <div class="app-toolbar-row">
        <ComboboxSelect
          :model-value="zoneId"
          :options="zoneOptions"
          :aria-label="t('dns.zone')"
          :placeholder="t('dns.selectZone')"
          :disabled="zonesLoading || busy || zones.length === 0"
          width-class="app-toolbar-select"
          @update:model-value="selectZone"
        />
        <MultiSelectControl
          :model-value="recordTypes"
          :options="recordTypeOptions"
          :placeholder="t('dns.allTypes')"
          :aria-label="t('dns.type')"
          :disabled="zonesLoading || busy"
          width-class="w-48"
          @update:model-value="selectTypes"
        />
        <SearchControl
          v-model="searchText"
          :placeholder="t('dns.searchPlaceholder')"
          :loading="recordsLoading"
          :disabled="!zoneId || zonesLoading || busy"
          class="shrink-0"
          @search="searchRecords"
        />
        <div class="ml-auto flex shrink-0 items-center gap-2">
          <button
            type="button"
            class="app-button-primary"
            :disabled="!zoneId || zonesLoading || recordsLoading || busy"
            @click="openCreator"
          >
            <Plus class="size-4" aria-hidden="true" />
            {{ t('dns.createTitle') }}
          </button>
          <router-link
            v-if="projectStore.activeProjectId && !busy"
            :to="projectPath(projectStore.activeProjectId, '/dns/domains')"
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

    <div class="app-list-surface">
      <AppEmptyState v-if="!projectStore.activeProjectId">
        {{ t('dns.selectProject') }}
      </AppEmptyState>
      <AppLoadingState v-else-if="zonesLoading || recordsLoading" />
      <div v-else-if="loadError" class="space-y-3 py-16 text-center">
        <p class="text-sm text-destructive" role="alert">{{ loadError }}</p>
        <router-link
          v-if="loadErrorCode === 'dns_not_configured' && projectStore.activeProjectId"
          :to="projectPath(projectStore.activeProjectId, '/dns/domains')"
          class="app-link"
        >
          {{ t('dns.configureToken') }}
        </router-link>
        <div
          v-else-if="loadErrorCode === 'dns_zone_not_enabled' && projectStore.activeProjectId"
          class="flex flex-wrap items-center justify-center gap-4"
        >
          <router-link
            :to="projectPath(projectStore.activeProjectId, '/dns/domains')"
            class="app-link"
          >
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
            v-if="projectStore.activeProjectId"
            :to="projectPath(projectStore.activeProjectId, '/dns/domains')"
            class="app-link inline-block"
          >
            {{ t('dns.goToDomainManagement') }}
          </router-link>
        </div>
      </AppEmptyState>
      <AppEmptyState v-else-if="!zoneId">{{ t('dns.selectZone') }}</AppEmptyState>
      <template v-else>
        <AppEmptyState v-if="records.length === 0">
          {{
            t(
              search
                ? 'dns.noSearchResults'
                : recordTypes.length === 0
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
                  {{
                    record.ttl === 1 ? t('dns.automatic') : t('dns.seconds', { value: record.ttl })
                  }}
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
                      @click="openEditor(record)"
                    >
                      {{ t('common.edit') }}
                    </button>
                    <button
                      type="button"
                      class="app-link-danger whitespace-nowrap"
                      :disabled="busy || zonesLoading"
                      :aria-label="t('dns.deleteRecord', { name: record.name })"
                      @click="openDelete(record)"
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
          @change-page="changePage"
          @change-page-size="changePageSize"
        />
      </template>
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
  import { Globe, Plus } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { dnsApi } from '@/api/dns/dns';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ComboboxSelect from '@/components/ui/ComboboxSelect.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import MultiSelectControl from '@/components/ui/MultiSelectControl.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import type { SelectOption, SelectOptionValue } from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { RecordResp, ZoneResp } from '@/gen/proto/orbit/v1/dns/dns';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { useStorageStore } from '@/stores/storage';
  import { ApiError, isAbortError } from '@/utils/api-error';
  import DNSRecordDeleteDialog from './components/DNSRecordDeleteDialog.vue';
  import DNSRecordFormDialog, {
    type DNSRecordFormSubmitPayload,
  } from './components/DNSRecordFormDialog.vue';
  import { dnsZoneIdKey, resolveDNSZoneId } from './dnsZone';

  const { t } = useI18n();
  const projectStore = useProjectStore();
  const storageStore = useStorageStore();
  const toast = useToast();

  const DNS_RECORD_TYPES = [
    'A',
    'CNAME',
    'AAAA',
    'TXT',
    'MX',
    'NS',
    'SRV',
    'CAA',
    'HTTPS',
    'SVCB',
    'PTR',
    'CERT',
    'DNSKEY',
    'DS',
    'LOC',
    'NAPTR',
    'OPENPGPKEY',
    'SMIMEA',
    'SSHFP',
    'TLSA',
    'URI',
  ] as const;
  type DNSRecordType = (typeof DNS_RECORD_TYPES)[number];
  const DEFAULT_RECORD_TYPES: readonly DNSRecordType[] = ['A', 'CNAME'];

  const zones = ref<ZoneResp[]>([]);
  const records = ref<RecordResp[]>([]);
  const zoneId = ref('');
  const recordTypes = ref<DNSRecordType[]>([...DEFAULT_RECORD_TYPES]);
  const zoneOptions = computed(() =>
    zones.value.map((zone) => ({ value: zone.id, label: zone.name }))
  );
  const recordTypeOptions: SelectOption[] = DNS_RECORD_TYPES.map((value) => ({
    value,
    label: value,
  }));

  function normalizeRecordTypes(values: readonly SelectOptionValue[]): DNSRecordType[] {
    const selected = new Set(values);
    return DNS_RECORD_TYPES.filter((type) => selected.has(type));
  }

  const searchText = ref('');
  const search = ref('');
  const page = ref(1);
  const perPage = ref(20);
  const total = ref(0);
  const pages = ref(0);

  const zonesLoading = ref(false);
  const recordsLoading = ref(false);
  const loadError = ref('');
  const loadErrorCode = ref('');
  const errorStage = ref<'zones' | 'records' | ''>('');

  const formDialogOpen = ref(false);
  const formDialogMode = ref<'create' | 'edit'>('create');
  const editingRecord = ref<RecordResp | null>(null);
  const formSubmitError = ref('');
  const saving = ref(false);
  const creating = ref(false);

  const pendingDelete = ref<RecordResp | null>(null);
  const deleteError = ref('');
  const deleting = ref(false);

  const busy = computed(() => saving.value || creating.value || deleting.value);

  let active = true;
  let scopeVersion = 0;
  let recordVersion = 0;
  let saveVersion = 0;
  let zonesAbort: AbortController | undefined;
  let recordsAbort: AbortController | undefined;
  let mutationAbort: AbortController | undefined;

  function errorMessage(error: unknown): string {
    if (error instanceof ApiError) {
      if (error.code === 'dns_not_configured') {
        return t('dns.tokenMissing');
      }
      if (error.code === 'dns_permission_denied') {
        return t('dns.permissionDenied');
      }
      if (error.code === 'dns_zone_not_enabled') {
        return t('dns.zoneNotEnabled');
      }
    }
    return error instanceof Error && error.message ? error.message : t('dns.loadFailed');
  }

  function resetDialogsAndErrors() {
    formDialogOpen.value = false;
    editingRecord.value = null;
    formSubmitError.value = '';
    pendingDelete.value = null;
    deleteError.value = '';
    saving.value = false;
    creating.value = false;
    deleting.value = false;
  }

  async function loadProject() {
    const projectId = projectStore.activeProjectId;
    const previousZone = zoneId.value;
    const version = ++scopeVersion;
    recordVersion += 1;
    saveVersion += 1;
    zonesAbort?.abort();
    zonesAbort = undefined;
    recordsAbort?.abort();
    recordsAbort = undefined;
    mutationAbort?.abort();
    mutationAbort = undefined;

    zones.value = [];
    records.value = [];
    zoneId.value = '';
    page.value = 1;
    total.value = 0;
    pages.value = 0;
    searchText.value = '';
    search.value = '';
    resetDialogsAndErrors();
    recordsLoading.value = false;
    loadError.value = '';
    loadErrorCode.value = '';
    errorStage.value = '';
    zonesLoading.value = Boolean(projectId);

    if (!projectId) {
      return;
    }

    const controller = new AbortController();
    zonesAbort = controller;
    try {
      const result = await dnsApi.zones(projectId, controller.signal);
      if (!active || scopeVersion !== version || projectStore.activeProjectId !== projectId) {
        return;
      }
      zones.value = result.items;
      const cachedZone = storageStore.getItem<string>(dnsZoneIdKey(projectId));
      zoneId.value = resolveDNSZoneId(result.items, previousZone, cachedZone);
      if (zoneId.value) {
        storageStore.setItem(dnsZoneIdKey(projectId), zoneId.value);
        void loadRecords();
      }
    } catch (error) {
      if (
        !active ||
        scopeVersion !== version ||
        projectStore.activeProjectId !== projectId ||
        isAbortError(error)
      ) {
        return;
      }
      loadError.value = errorMessage(error);
      loadErrorCode.value = error instanceof ApiError ? (error.code ?? '') : '';
      errorStage.value = 'zones';
    } finally {
      if (zonesAbort === controller) {
        zonesAbort = undefined;
      }
      if (active && scopeVersion === version) {
        zonesLoading.value = false;
      }
    }
  }

  async function loadRecords() {
    const projectId = projectStore.activeProjectId;
    const zone = zoneId.value;
    const version = ++recordVersion;
    recordsAbort?.abort();
    recordsAbort = undefined;
    records.value = [];
    loadError.value = '';
    loadErrorCode.value = '';
    errorStage.value = '';
    total.value = 0;
    pages.value = 0;

    if (!projectId || !zone) {
      recordsLoading.value = false;
      return;
    }

    const controller = new AbortController();
    recordsAbort = controller;
    recordsLoading.value = true;
    try {
      const result = await dnsApi.records(
        projectId,
        zone,
        recordTypes.value,
        page.value,
        perPage.value,
        search.value,
        controller.signal
      );
      if (
        !active ||
        recordVersion !== version ||
        projectStore.activeProjectId !== projectId ||
        zoneId.value !== zone
      ) {
        return;
      }
      records.value = result.items;
      total.value = result.total;
      pages.value = result.pages;
    } catch (error) {
      if (
        !active ||
        recordVersion !== version ||
        projectStore.activeProjectId !== projectId ||
        zoneId.value !== zone ||
        isAbortError(error)
      ) {
        return;
      }
      loadError.value = errorMessage(error);
      loadErrorCode.value = error instanceof ApiError ? (error.code ?? '') : '';
      errorStage.value = 'records';
    } finally {
      if (recordsAbort === controller) {
        recordsAbort = undefined;
      }
      if (active && recordVersion === version) {
        recordsLoading.value = false;
      }
    }
  }

  function retryLoad() {
    if (zonesLoading.value || recordsLoading.value) {
      return;
    }
    if (
      errorStage.value === 'records' &&
      zoneId.value &&
      loadErrorCode.value !== 'dns_zone_not_enabled'
    ) {
      void loadRecords();
      return;
    }
    void loadProject();
  }

  function selectZone(rawValue: string | number | null | undefined) {
    if (busy.value || zonesLoading.value || rawValue === null || rawValue === undefined) {
      return;
    }
    const value = String(rawValue).trim();
    if (!value || value === zoneId.value) {
      return;
    }
    zoneId.value = value;
    const projectId = projectStore.activeProjectId;
    if (projectId) {
      storageStore.setItem(dnsZoneIdKey(projectId), value);
    }
    page.value = 1;
    searchText.value = '';
    search.value = '';
    resetDialogsAndErrors();
    void loadRecords();
  }

  function selectTypes(rawValues: SelectOptionValue[]) {
    if (busy.value || zonesLoading.value) {
      return;
    }
    const next = normalizeRecordTypes(rawValues);
    if (
      next.length === recordTypes.value.length &&
      next.every((type, index) => type === recordTypes.value[index])
    ) {
      return;
    }
    recordTypes.value = next;
    page.value = 1;
    void loadRecords();
  }

  function searchRecords() {
    if (busy.value || zonesLoading.value || !zoneId.value) {
      return;
    }
    search.value = searchText.value.trim();
    page.value = 1;
    void loadRecords();
  }

  function changePage(value: number) {
    if (
      busy.value ||
      zonesLoading.value ||
      !zoneId.value ||
      value < 1 ||
      (pages.value > 0 && value > pages.value) ||
      value === page.value
    ) {
      return;
    }
    page.value = value;
    void loadRecords();
  }

  function changePageSize(value: number) {
    if (
      busy.value ||
      zonesLoading.value ||
      !zoneId.value ||
      value <= 0 ||
      value === perPage.value
    ) {
      return;
    }
    perPage.value = value;
    page.value = 1;
    void loadRecords();
  }

  function isManageableRecord(record: RecordResp): boolean {
    return record.type === 'A' || record.type === 'CNAME';
  }

  function openCreator() {
    if (busy.value || zonesLoading.value || recordsLoading.value || !zoneId.value) {
      return;
    }
    formDialogMode.value = 'create';
    editingRecord.value = null;
    formSubmitError.value = '';
    formDialogOpen.value = true;
  }

  function openEditor(record: RecordResp) {
    if (busy.value || zonesLoading.value) {
      return;
    }
    formDialogMode.value = 'edit';
    editingRecord.value = record;
    formSubmitError.value = '';
    formDialogOpen.value = true;
  }

  function handleFormDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && (saving.value || creating.value)) {
      return;
    }
    formDialogOpen.value = nextOpen;
    if (!nextOpen) {
      editingRecord.value = null;
      formSubmitError.value = '';
    }
  }

  async function handleFormSubmit(payload: DNSRecordFormSubmitPayload) {
    const projectId = projectStore.activeProjectId;
    const zone = zoneId.value;
    if (busy.value || !projectId || !zone) {
      return;
    }
    const scope = scopeVersion;
    const version = ++saveVersion;
    mutationAbort?.abort();
    const controller = new AbortController();
    mutationAbort = controller;
    formSubmitError.value = '';

    if (payload.mode === 'edit') {
      saving.value = true;
      try {
        const updated = await dnsApi.update(
          projectId,
          zone,
          payload.recordId,
          payload.data,
          controller.signal
        );
        if (
          !active ||
          scopeVersion !== scope ||
          saveVersion !== version ||
          projectStore.activeProjectId !== projectId ||
          zoneId.value !== zone
        ) {
          return;
        }
        records.value = records.value.map((item) => (item.id === updated.id ? updated : item));
        formDialogOpen.value = false;
        editingRecord.value = null;
        formSubmitError.value = '';
        toast.success(t('dns.saved'));
      } catch (error) {
        if (
          active &&
          scopeVersion === scope &&
          saveVersion === version &&
          projectStore.activeProjectId === projectId &&
          zoneId.value === zone &&
          !isAbortError(error)
        ) {
          formSubmitError.value = `${errorMessage(error)} ${t('dns.verifyAfterFailure')}`;
        }
      } finally {
        if (mutationAbort === controller) {
          mutationAbort = undefined;
        }
        if (active && saveVersion === version) {
          saving.value = false;
        }
      }
      return;
    }

    creating.value = true;
    try {
      await dnsApi.create(projectId, zone, payload.data, controller.signal);
      if (
        !active ||
        scopeVersion !== scope ||
        saveVersion !== version ||
        projectStore.activeProjectId !== projectId ||
        zoneId.value !== zone
      ) {
        return;
      }
      formDialogOpen.value = false;
      formSubmitError.value = '';
      toast.success(t('dns.created'));
      if (
        recordTypes.value.length > 0 &&
        (payload.data.type === 'A' || payload.data.type === 'CNAME') &&
        !recordTypes.value.includes(payload.data.type)
      ) {
        recordTypes.value = normalizeRecordTypes([...recordTypes.value, payload.data.type]);
      }
      page.value = 1;
      void loadRecords();
    } catch (error) {
      if (
        active &&
        scopeVersion === scope &&
        saveVersion === version &&
        projectStore.activeProjectId === projectId &&
        zoneId.value === zone &&
        !isAbortError(error)
      ) {
        formSubmitError.value = `${errorMessage(error)} ${t('dns.verifyAfterFailure')}`;
      }
    } finally {
      if (mutationAbort === controller) {
        mutationAbort = undefined;
      }
      if (active && saveVersion === version) {
        creating.value = false;
      }
    }
  }

  function openDelete(record: RecordResp) {
    if (busy.value || zonesLoading.value) {
      return;
    }
    pendingDelete.value = record;
    deleteError.value = '';
  }

  function handleDeleteDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && !deleting.value) {
      pendingDelete.value = null;
      deleteError.value = '';
    }
  }

  async function deleteRecord() {
    const record = pendingDelete.value;
    const projectId = projectStore.activeProjectId;
    const zone = zoneId.value;
    if (busy.value || !record || !projectId || !zone) {
      return;
    }
    const scope = scopeVersion;
    const version = ++saveVersion;
    mutationAbort?.abort();
    const controller = new AbortController();
    mutationAbort = controller;
    deleting.value = true;
    deleteError.value = '';
    try {
      await dnsApi.delete(projectId, zone, record.id, controller.signal);
      if (
        !active ||
        scopeVersion !== scope ||
        saveVersion !== version ||
        projectStore.activeProjectId !== projectId ||
        zoneId.value !== zone
      ) {
        return;
      }
      pendingDelete.value = null;
      deleteError.value = '';
      toast.success(t('dns.deleted'));
      if (records.value.length === 1 && page.value > 1) {
        page.value -= 1;
      }
      void loadRecords();
    } catch (error) {
      if (
        active &&
        scopeVersion === scope &&
        saveVersion === version &&
        projectStore.activeProjectId === projectId &&
        zoneId.value === zone &&
        !isAbortError(error)
      ) {
        deleteError.value = `${errorMessage(error)} ${t('dns.verifyAfterFailure')}`;
      }
    } finally {
      if (mutationAbort === controller) {
        mutationAbort = undefined;
      }
      if (active && saveVersion === version) {
        deleting.value = false;
      }
    }
  }

  onUnmounted(() => {
    active = false;
    scopeVersion += 1;
    recordVersion += 1;
    saveVersion += 1;
    zonesAbort?.abort();
    zonesAbort = undefined;
    recordsAbort?.abort();
    recordsAbort = undefined;
    mutationAbort?.abort();
    mutationAbort = undefined;
  });

  watch(
    () => projectStore.activeProjectId,
    () => {
      zoneId.value = '';
      void loadProject();
    },
    { immediate: true }
  );
</script>
