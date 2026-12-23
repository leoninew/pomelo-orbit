<template>
  <div class="space-y-6">
    <AppToolbar class="app-toolbar-simple" :aria-label="t('dns.domainsToolbar')">
      <SearchControl
        v-model="searchText"
        :placeholder="t('dns.searchDomainsPlaceholder')"
        :loading="loading"
        :disabled="!projectStore.activeProjectId || togglingZoneIds.size > 0"
        class="shrink-0"
        @search="handleSearch"
      />
      <div class="ml-auto flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="app-button"
          :disabled="!projectStore.activeProjectId || loading || togglingZoneIds.size > 0"
          @click="tokenDialogOpen = true"
        >
          <KeyRound class="size-4" aria-hidden="true" />
          {{ t('dns.apiTokenButton') }}
        </button>
        <a :href="dashboardUrl" target="_blank" rel="noopener noreferrer" class="app-button">
          <ExternalLink class="size-4" aria-hidden="true" />
          {{ t('dns.manageInCloudflare') }}
        </a>
        <button type="button" class="app-button" @click="goBack">
          <ArrowLeft class="size-4" aria-hidden="true" />
          {{ t('common.back') }}
        </button>
      </div>
    </AppToolbar>

    <div class="app-list-surface">
      <AppEmptyState v-if="!projectStore.activeProjectId">
        {{ t('dns.selectProject') }}
      </AppEmptyState>
      <AppLoadingState v-else-if="loading" />
      <div v-else-if="loadError" class="space-y-3 py-16 text-center">
        <p class="text-sm text-destructive" role="alert">{{ loadError }}</p>
        <button
          v-if="loadErrorCode === 'dns_not_configured' && projectStore.activeProjectId"
          type="button"
          class="app-link mx-auto block"
          @click="tokenDialogOpen = true"
        >
          {{ t('dns.configureTokenNow') }}
        </button>
        <button
          v-else
          type="button"
          class="app-link mx-auto block"
          :disabled="loading"
          @click="loadDomains"
        >
          {{ t('common.retry') }}
        </button>
      </div>
      <AppEmptyState v-else-if="domains.length === 0">
        <div class="space-y-3">
          <p>{{ t('dns.noCloudflareDomains') }}</p>
          <a
            :href="dashboardUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="app-link inline-flex items-center gap-1"
          >
            {{ t('dns.manageInCloudflare') }}
            <ExternalLink class="size-4" aria-hidden="true" />
          </a>
        </div>
      </AppEmptyState>
      <AppEmptyState v-else-if="filteredDomains.length === 0">
        {{ t('dns.noMatchingDomains') }}
      </AppEmptyState>
      <div v-else class="overflow-x-auto">
        <table class="app-data-table min-w-[760px]">
          <thead>
            <tr>
              <th>{{ t('dns.domainNameColumn') }}</th>
              <th>{{ t('dns.domainStatusColumn') }}</th>
              <th>{{ t('dns.domainEnabledColumn') }}</th>
              <th>{{ t('common.updatedAt') }}</th>
              <th>{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="domain in filteredDomains" :key="domain.id">
              <td class="text-foreground">{{ domain.name || '-' }}</td>
              <td class="whitespace-nowrap">
                <AppBadge variant="status" :tone="statusBadge(domain).tone">
                  {{ statusLabel(domain) }}
                </AppBadge>
              </td>
              <td class="whitespace-nowrap">
                <AppBadge variant="status" :tone="domain.enabled ? 'success' : 'default'">
                  {{ domain.enabled ? t('dns.domainEnabled') : t('dns.domainDisabled') }}
                </AppBadge>
              </td>
              <td class="whitespace-nowrap text-muted-foreground">
                {{ formatTime(domain.updated_at) }}
              </td>
              <td class="app-table-actions whitespace-nowrap">
                <div class="flex items-center gap-3">
                  <button
                    v-if="!domain.enabled"
                    type="button"
                    class="app-link-success whitespace-nowrap"
                    :disabled="togglingZoneIds.has(domain.id)"
                    :aria-label="t('dns.enableDomainAria', { name: domain.name || domain.id })"
                    @click="toggleDomain(domain, true)"
                  >
                    {{ t('dns.enableDomain') }}
                  </button>
                  <button
                    v-else-if="domain.available"
                    type="button"
                    class="app-link-warning whitespace-nowrap"
                    :disabled="togglingZoneIds.has(domain.id)"
                    :aria-label="t('dns.disableDomainAria', { name: domain.name || domain.id })"
                    @click="toggleDomain(domain, false)"
                  >
                    {{ t('dns.disableDomain') }}
                  </button>
                  <button
                    v-else
                    type="button"
                    class="app-link-danger whitespace-nowrap"
                    :disabled="togglingZoneIds.has(domain.id)"
                    :aria-label="t('dns.removeStaleDomainAria', { name: domain.name || domain.id })"
                    @click="toggleDomain(domain, false)"
                  >
                    {{ t('dns.removeStaleDomain') }}
                  </button>
                  <a
                    v-if="domain.available"
                    :href="cloudflareZoneUrl(domain)"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="app-link inline-flex items-center gap-1 whitespace-nowrap"
                  >
                    {{ t('dns.openInCloudflare') }}
                    <ExternalLink class="size-4" aria-hidden="true" />
                  </a>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>

  <DNSTokenDialog
    v-model:open="tokenDialogOpen"
    :project-id="projectStore.activeProjectId"
    :config="dnsConfig"
    @updated="handleTokenUpdated"
  />
</template>

<script setup lang="ts">
  import { ArrowLeft, ExternalLink, KeyRound } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { dnsApi } from '@/api/dns/dns';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppToolbar from '@/components/ui/AppToolbar.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { DNSConfigResp, ManagedDomainResp } from '@/gen/proto/orbit/v1/dns/dns';
  import { projectPath } from '@/router/projectScope';
  import { useProjectStore } from '@/stores/project';
  import { ApiError, isAbortError } from '@/utils/api-error';
  import { formatTime } from '@/utils/time';
  import DNSTokenDialog from './components/DNSTokenDialog.vue';
  import {
    cloudflareDashboardUrl,
    cloudflareZoneUrl,
    filterManagedDomains,
    managedDomainStatus,
  } from './dnsDomain';

  const { t } = useI18n();
  const router = useRouter();
  const projectStore = useProjectStore();
  const toast = useToast();

  const domains = ref<ManagedDomainResp[]>([]);
  const dnsConfig = ref<DNSConfigResp | null>(null);
  const tokenDialogOpen = ref(false);
  const searchText = ref('');
  const appliedSearch = ref('');
  const loading = ref(false);
  const loadError = ref('');
  const loadErrorCode = ref('');
  const togglingZoneIds = ref<Set<string>>(new Set());

  function handleSearch() {
    if (loading.value || togglingZoneIds.value.size > 0 || !projectStore.activeProjectId) {
      return;
    }
    appliedSearch.value = searchText.value.trim();
    void loadDomains();
  }

  function goBack() {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, '/dns') : '/projects');
  }

  const dashboardUrl = computed(() => cloudflareDashboardUrl(domains.value));
  const filteredDomains = computed(() => filterManagedDomains(domains.value, appliedSearch.value));

  let active = true;
  let scopeVersion = 0;
  let loadAbort: AbortController | undefined;
  const toggleAborts = new Map<string, AbortController>();

  function errorMessage(error: unknown): string {
    if (error instanceof ApiError) {
      if (error.code === 'dns_not_configured') {
        return t('dns.tokenMissing');
      }
      if (error.code === 'dns_permission_denied') {
        return t('dns.permissionDenied');
      }
    }
    return error instanceof Error && error.message ? error.message : t('dns.domainsLoadFailed');
  }

  function statusBadge(domain: ManagedDomainResp) {
    return managedDomainStatus(domain);
  }

  function statusLabel(domain: ManagedDomainResp): string {
    const badge = statusBadge(domain);
    return badge.labelKey ? t(badge.labelKey) : (badge.fallbackLabel ?? '-');
  }

  function setToggling(zoneId: string, pending: boolean) {
    const next = new Set(togglingZoneIds.value);
    if (pending) {
      next.add(zoneId);
    } else {
      next.delete(zoneId);
    }
    togglingZoneIds.value = next;
  }

  function abortToggles() {
    for (const controller of toggleAborts.values()) {
      controller.abort();
    }
    toggleAborts.clear();
    togglingZoneIds.value = new Set();
  }

  async function loadDomains() {
    const projectId = projectStore.activeProjectId;
    const version = ++scopeVersion;
    loadAbort?.abort();
    loadAbort = undefined;
    abortToggles();

    domains.value = [];
    loadError.value = '';
    loadErrorCode.value = '';
    loading.value = Boolean(projectId);

    if (!projectId) {
      return;
    }

    const controller = new AbortController();
    loadAbort = controller;
    try {
      const [configResult, domainsResult] = await Promise.allSettled([
        dnsApi.getConfig(projectId, controller.signal),
        dnsApi.domains(projectId, controller.signal),
      ]);
      if (!active || scopeVersion !== version || projectStore.activeProjectId !== projectId) {
        return;
      }
      if (configResult.status === 'fulfilled') {
        dnsConfig.value = configResult.value;
      }
      if (domainsResult.status === 'fulfilled') {
        domains.value = domainsResult.value.items;
      } else if (!isAbortError(domainsResult.reason)) {
        loadError.value = errorMessage(domainsResult.reason);
        loadErrorCode.value =
          domainsResult.reason instanceof ApiError ? (domainsResult.reason.code ?? '') : '';
      }
    } finally {
      if (loadAbort === controller) {
        loadAbort = undefined;
      }
      if (active && scopeVersion === version) {
        loading.value = false;
      }
    }
  }

  function handleTokenUpdated(config: DNSConfigResp) {
    dnsConfig.value = config;
    void loadDomains();
  }

  async function toggleDomain(domain: ManagedDomainResp, enabled: boolean) {
    const projectId = projectStore.activeProjectId;
    if (!projectId || togglingZoneIds.value.has(domain.id) || domain.enabled === enabled) {
      return;
    }
    const version = scopeVersion;
    const controller = new AbortController();
    toggleAborts.set(domain.id, controller);
    setToggling(domain.id, true);
    try {
      const updated = await dnsApi.setDomainEnabled(
        projectId,
        domain.id,
        enabled,
        controller.signal
      );
      if (!active || scopeVersion !== version || projectStore.activeProjectId !== projectId) {
        return;
      }
      if (enabled) {
        domains.value = domains.value.map((item) => (item.id === domain.id ? updated : item));
        toast.success(t('dns.domainEnabledToast', { name: updated.name || updated.id }));
      } else if (!domain.available) {
        domains.value = domains.value.filter((item) => item.id !== domain.id);
        toast.success(t('dns.staleDomainRemovedToast', { name: domain.name || domain.id }));
      } else {
        domains.value = domains.value.map((item) =>
          item.id === domain.id ? { ...item, enabled: false } : item
        );
        toast.success(t('dns.domainDisabledToast', { name: domain.name || domain.id }));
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
      toast.error(errorMessage(error));
    } finally {
      if (toggleAborts.get(domain.id) === controller) {
        toggleAborts.delete(domain.id);
      }
      if (active && scopeVersion === version) {
        setToggling(domain.id, false);
      }
    }
  }

  onUnmounted(() => {
    active = false;
    scopeVersion += 1;
    loadAbort?.abort();
    loadAbort = undefined;
    abortToggles();
  });

  watch(
    () => projectStore.activeProjectId,
    () => {
      tokenDialogOpen.value = false;
      dnsConfig.value = null;
      searchText.value = '';
      appliedSearch.value = '';
      void loadDomains();
    },
    { immediate: true }
  );
</script>
