import { computed, onUnmounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { dnsApi } from '@/api/dns/dns';
import type { SelectOptionValue } from '@/components/ui/SelectControl.vue';
import { useToast } from '@/composables/useToast';
import type { RecordResp, ZoneResp } from '@/gen/proto/orbit/v1/dns/dns';
import { useProjectStore } from '@/stores/project';
import { useStorageStore } from '@/stores/storage';
import { ApiError, isAbortError } from '@/utils/api-error';
import {
  DEFAULT_RECORD_TYPES,
  dnsErrorMessage,
  normalizeRecordTypes,
  type DNSRecordType,
} from './dnsRecordTypes';
import { dnsZoneIdKey, resolveDNSZoneId } from './dnsZone';
import { useDNSRecordMutations } from './useDNSRecordMutations';

export function useDNSRecords() {
  const { t } = useI18n();
  const projectStore = useProjectStore();
  const storageStore = useStorageStore();
  const toast = useToast();

  const activeProjectId = computed(() => projectStore.activeProjectId);
  const zones = ref<ZoneResp[]>([]);
  const records = ref<RecordResp[]>([]);
  const zoneId = ref('');
  const recordTypes = ref<DNSRecordType[]>([...DEFAULT_RECORD_TYPES]);
  const zoneOptions = computed(() =>
    zones.value.map((zone) => ({ value: zone.id, label: zone.name }))
  );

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

  let active = true;
  let scopeVersion = 0;
  let recordVersion = 0;
  let zonesAbort: AbortController | undefined;
  let recordsAbort: AbortController | undefined;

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
      loadError.value = dnsErrorMessage(error, t);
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

  const mutations = useDNSRecordMutations({
    projectId: () => projectStore.activeProjectId,
    zoneId,
    records,
    recordTypes,
    page,
    zonesLoading,
    recordsLoading,
    isActive: () => active,
    getScopeVersion: () => scopeVersion,
    loadRecords,
    t,
    toast,
  });

  async function loadProject() {
    const projectId = projectStore.activeProjectId;
    const previousZone = zoneId.value;
    const version = ++scopeVersion;
    recordVersion += 1;
    mutations.cancel();
    zonesAbort?.abort();
    zonesAbort = undefined;
    recordsAbort?.abort();
    recordsAbort = undefined;

    zones.value = [];
    records.value = [];
    zoneId.value = '';
    page.value = 1;
    total.value = 0;
    pages.value = 0;
    searchText.value = '';
    search.value = '';
    mutations.reset();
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
      loadError.value = dnsErrorMessage(error, t);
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
    if (mutations.busy.value || zonesLoading.value || rawValue === null || rawValue === undefined) {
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
    mutations.cancel();
    mutations.reset();
    void loadRecords();
  }

  function selectTypes(rawValues: SelectOptionValue[]) {
    if (mutations.busy.value || zonesLoading.value) {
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
    if (mutations.busy.value || zonesLoading.value || !zoneId.value) {
      return;
    }
    search.value = searchText.value.trim();
    page.value = 1;
    void loadRecords();
  }

  function changePage(value: number) {
    if (
      mutations.busy.value ||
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
      mutations.busy.value ||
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

  onUnmounted(() => {
    active = false;
    scopeVersion += 1;
    recordVersion += 1;
    mutations.cancel();
    zonesAbort?.abort();
    zonesAbort = undefined;
    recordsAbort?.abort();
    recordsAbort = undefined;
  });

  watch(
    () => projectStore.activeProjectId,
    () => {
      zoneId.value = '';
      void loadProject();
    },
    { immediate: true }
  );

  return {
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
    retryLoad,
    selectZone,
    selectTypes,
    searchRecords,
    changePage,
    changePageSize,
    ...mutations,
  };
}
