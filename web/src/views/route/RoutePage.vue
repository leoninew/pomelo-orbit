<template>
  <AppLoadingState v-if="!projectReadinessChecked" size="section" />
  <div v-else-if="!projectReady" class="app-list-surface">
    <p v-if="projectReadinessError" class="py-16 text-center text-sm text-destructive">
      {{ projectReadinessError }}
    </p>
    <AppEmptyState v-else>
      <div class="flex flex-wrap items-center justify-center">
        <span>{{ t('route.initializationRequired') }}</span>
        <router-link
          v-if="projectStore.activeProjectId"
          :to="{
            name: 'ProjectInitialization',
            params: { id: projectStore.activeProjectId },
            query: { returnTo: currentRoute.fullPath },
          }"
          class="app-link"
        >
          {{ t('project.initialization.title') }}
        </router-link>
      </div>
    </AppEmptyState>
  </div>
  <div v-else class="space-y-6">
    <ToolbarRoot class="app-toolbar-simple" :aria-label="t('route.toolbar')">
      <div class="app-toolbar-row shrink-0">
        <label for="route-status-filter" class="sr-only">{{ t('route.filterStatus') }}</label>
        <SelectControl
          id="route-status-filter"
          :model-value="statusFilter"
          :options="statusSelectOptions"
          :disabled="routeStatus === 'loading'"
          :placeholder="t('route.filterStatus')"
          width-class="w-40 shrink-0"
          @update:model-value="handleStatusChange"
        />
        <SearchControl
          v-model="routeSearchText"
          :placeholder="t('route.searchPlaceholder')"
          :loading="routeStatus === 'loading'"
          class="shrink-0"
          @search="handleRouteSearch"
        />
      </div>
      <div class="ml-auto flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="app-button h-10 px-3"
          :disabled="routeOperating || isSyncDialogOpen || !projectStore.activeProjectId"
          @click="isStatusCheckDialogOpen = true"
        >
          <Activity class="size-4" />
          {{ t('route.statusCheck.title') }}
        </button>
        <button
          type="button"
          class="app-button-primary h-10 px-3"
          :disabled="routeOperating"
          @click="openCreateModal"
        >
          <Plus class="size-4" />
          {{ t('route.addRoute') }}
        </button>
      </div>
    </ToolbarRoot>

    <div v-if="routeStatus === 'loading'" class="app-list-surface">
      <AppLoadingState />
    </div>
    <div v-else-if="routeStatus === 'error'" class="app-list-surface">
      <div class="py-16 text-center text-destructive">
        <p class="text-sm">{{ routeError || t('route.toast.loadFailed') }}</p>
      </div>
    </div>
    <div v-else class="app-list-surface">
      <AppEmptyState v-if="routes.length === 0" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table table-fixed min-w-[1440px]">
          <colgroup>
            <col class="w-[9%]" />
            <col class="w-[15%]" />
            <col class="w-[8%]" />
            <col class="w-[13%]" />
            <col class="w-[14%]" />
            <col class="w-[7%]" />
            <col class="w-[8%]" />
            <col class="w-[6%]" />
            <col class="w-[9%]" />
            <col class="w-[11%]" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('route.fields.name') }}</th>
              <th>{{ t('route.fields.domain') }}</th>
              <th>{{ t('route.fields.pathPrefix') }}</th>
              <th>{{ t('route.fields.targetService') }}</th>
              <th>{{ t('route.fields.targetAddress') }}</th>
              <th>{{ t('common.status') }}</th>
              <th>{{ t('route.fields.syncStatus') }}</th>
              <th>{{ t('route.fields.protocol') }}</th>
              <th>{{ t('common.createdAt') }}</th>
              <th>{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="route in routes" :key="route.id">
              <td class="max-w-0">
                <AppTruncatedText :text="route.name" as-child>
                  <router-link :to="`/route/${route.id}`" class="app-link">
                    {{ route.name }}
                  </router-link>
                </AppTruncatedText>
              </td>
              <td class="max-w-0">
                <a
                  v-if="route.enabled && route.protocol === 'http'"
                  :href="`${route.https_enabled ? 'https' : 'http'}://${route.domain}`"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="app-link inline-flex max-w-full items-center gap-1"
                >
                  <AppTruncatedText :text="route.domain" class="min-w-0" />
                  <ExternalLink class="size-3 shrink-0" />
                </a>
                <AppTruncatedText v-else :text="route.domain" class="text-foreground" />
              </td>
              <td class="max-w-0 text-foreground">
                <AppTruncatedText
                  :text="
                    route.protocol === 'tcp'
                      ? `${route.domain}:${route.listen_port}`
                      : route.path_prefix
                  "
                />
              </td>
              <td class="max-w-0 text-foreground">
                <RouteTargetServiceLink :route="route" />
              </td>
              <td class="max-w-0 text-foreground">
                <AppTruncatedText :text="routeTargetAddress(route)" />
              </td>
              <td>
                <AppBadge variant="status" :tone="route.enabled ? 'success' : 'default'">
                  <CircleMinus v-if="!route.enabled" class="size-4 shrink-0" aria-hidden="true" />
                  {{ route.enabled ? t('route.status.enabled') : t('route.status.disabled') }}
                </AppBadge>
              </td>
              <td>
                <AppBadge variant="status" :tone="routeSyncStatusTone(route.sync_status)">
                  {{ t(routeSyncStatusKey(route.sync_status)) }}
                </AppBadge>
              </td>
              <td>
                <AppBadge variant="category" :tone="route.https_enabled ? 'info' : 'default'">
                  {{ route.protocol === 'tcp' ? 'TCP' : route.https_enabled ? 'HTTPS' : 'HTTP' }}
                </AppBadge>
              </td>
              <td class="whitespace-nowrap text-foreground">
                <AppTableTime :time="route.created_at" />
              </td>
              <td class="app-table-actions whitespace-nowrap">
                <div class="flex items-center gap-3">
                  <button
                    type="button"
                    class="app-link"
                    :disabled="routeOperating || isSyncDialogOpen"
                    @click="openSingleSyncModal(route.id)"
                  >
                    {{ t('route.actions.sync') }}
                  </button>
                  <button
                    type="button"
                    class="app-link"
                    :disabled="routeOperating"
                    @click="openEditModal(route)"
                  >
                    {{ t('common.edit') }}
                  </button>
                  <button
                    v-if="!route.enabled"
                    type="button"
                    class="app-link-success"
                    :disabled="routeOperating || isSyncDialogOpen"
                    @click="setRouteEnabled(route, true)"
                  >
                    {{ t('route.status.enabled') }}
                  </button>
                  <button
                    v-else
                    type="button"
                    class="app-link-warning"
                    :disabled="routeOperating || isSyncDialogOpen"
                    @click="setRouteEnabled(route, false)"
                  >
                    {{ t('route.status.disabled') }}
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <ListPagination
        :current="pagination.current"
        :page-size="pagination.pageSize"
        :total="pagination.total"
        :total-pages="totalPages"
        @change-page="goPage"
        @change-page-size="handlePageSizeChange"
      />
    </div>
  </div>

  <RouteFormDialog v-model:open="isFormDialogOpen" :route="editingRoute" @saved="handleFormSaved" />

  <RouteSyncDialog
    v-model:open="isSyncDialogOpen"
    :route-id="syncTarget.routeId"
    :orphan-route-name="syncTarget.orphanRouteName"
    @finished="fetchRoutes"
  />

  <RouteStatusCheckDialog
    v-if="projectStore.activeProjectId"
    v-model:open="isStatusCheckDialogOpen"
    :project-id="projectStore.activeProjectId"
    @sync="handleStatusCheckSync"
  />
</template>

<script setup lang="ts">
  import { Activity, CircleMinus, ExternalLink, Plus } from '@lucide/vue';
  import { computed, onMounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute } from 'vue-router';
  import { ToolbarRoot } from 'reka-ui';
  import { projectInitializationApi } from '@/api/project/initialization';
  import { routeApi } from '@/api/route/route';
  import RouteFormDialog from '@/components/route/RouteFormDialog.vue';
  import RouteSyncDialog from '@/components/route/RouteSyncDialog.vue';
  import RouteTargetServiceLink from '@/components/route/RouteTargetServiceLink.vue';
  import { routeSyncStatusKey, routeSyncStatusTone } from '@/components/route/routeForm';
  import { routeTargetAddress } from '@/components/route/routeTarget';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import SelectControl, { type SelectOptionValue } from '@/components/ui/SelectControl.vue';
  import { useStatusAsync } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import type { RouteResp } from '@/gen/proto/orbit/v1/route/route';
  import { useProjectStore } from '@/stores/project';
  import { useStorageStore } from '@/stores/storage';
  import RouteStatusCheckDialog from '@/views/route/components/RouteStatusCheckDialog.vue';
  import type { RouteStatusSyncTarget } from '@/views/route/components/routeStatusCheck';
  import {
    parseRouteStatusFilter,
    routeStatusFilterKey,
    type RouteStatusFilter,
  } from './routeFilter';

  const toast = useToast();
  const { t } = useI18n();
  const currentRoute = useRoute();
  const projectStore = useProjectStore();
  const storageStore = useStorageStore();
  const projectReady = ref(false);
  const projectReadinessChecked = ref(false);
  const projectReadinessError = ref('');
  const { status: routeStatus, error: routeError, execute: executeRoutes } = useStatusAsync();
  const { loading: routeOperating, execute: executeRouteOperation } = useStatusAsync();

  const routes = ref<RouteResp[]>([]);
  const statusFilter = ref<RouteStatusFilter>('enabled');
  const statusSelectOptions = computed(() => [
    { value: 'enabled', label: t('route.status.enabled') },
    { value: 'disabled', label: t('route.status.disabled') },
  ]);
  const routeSearchText = ref('');
  const isFormDialogOpen = ref(false);
  const editingRoute = ref<RouteResp>();
  const isSyncDialogOpen = ref(false);
  const isStatusCheckDialogOpen = ref(false);
  const syncTarget = reactive<RouteStatusSyncTarget>({});

  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const totalPages = computed(() => Math.ceil(pagination.total / pagination.pageSize));

  async function fetchRoutes() {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      toast.error(t('route.toast.selectProjectRequired'));
      return;
    }
    try {
      await executeRoutes(async () => {
        const res = await routeApi.list(projectId, {
          page: pagination.current,
          per_page: pagination.pageSize,
          search: routeSearchText.value.trim() || undefined,
          status: statusFilter.value || undefined,
        });
        if (projectStore.activeProjectId !== projectId) {
          return;
        }
        if (res.items.length === 0 && pagination.current > 1 && res.total > 0) {
          pagination.current = Math.max(1, Math.ceil(res.total / pagination.pageSize));
          const clamped = await routeApi.list(projectId, {
            page: pagination.current,
            per_page: pagination.pageSize,
            search: routeSearchText.value.trim() || undefined,
            status: statusFilter.value || undefined,
          });
          if (projectStore.activeProjectId === projectId) {
            routes.value = clamped.items;
            pagination.total = clamped.total;
          }
          return;
        }
        routes.value = res.items;
        pagination.total = res.total;
      });
    } catch {
      toast.error(t('route.toast.loadFailed'));
    }
  }

  function handleRouteSearch() {
    pagination.current = 1;
    void fetchRoutes();
  }

  function handleStatusChange(value: SelectOptionValue) {
    statusFilter.value = parseRouteStatusFilter(String(value));
    const projectId = projectStore.activeProjectId;
    if (projectId) {
      storageStore.setItem(routeStatusFilterKey(projectId), statusFilter.value);
    }
    handleRouteSearch();
  }

  function goPage(page: number) {
    pagination.current = page;
    void fetchRoutes();
  }

  function handlePageSizeChange(pageSize: number) {
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchRoutes();
  }

  function openCreateModal() {
    editingRoute.value = undefined;
    isFormDialogOpen.value = true;
  }

  function openEditModal(route: RouteResp) {
    editingRoute.value = route;
    isFormDialogOpen.value = true;
  }

  function openSingleSyncModal(routeId: string) {
    syncTarget.routeId = routeId;
    syncTarget.orphanRouteName = undefined;
    isSyncDialogOpen.value = true;
  }

  async function setRouteEnabled(route: RouteResp, enabled: boolean) {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      toast.error(t('route.toast.selectProjectRequired'));
      return;
    }
    try {
      await executeRouteOperation(async () => {
        if (enabled) {
          await routeApi.enable(projectId, route.id);
          toast.success(t('route.toast.enableSuccess'));
        } else {
          await routeApi.disable(projectId, route.id);
          toast.success(t('route.toast.disableSuccess'));
        }
        await fetchRoutes();
      });
    } catch (error) {
      toast.error(
        error instanceof Error
          ? error.message
          : t(enabled ? 'route.toast.enableFailed' : 'route.toast.disableFailed')
      );
    }
  }

  async function handleFormSaved(savedRoute: RouteResp, action: 'save' | 'saveAndSync') {
    await fetchRoutes();
    if (action === 'saveAndSync') {
      openSingleSyncModal(savedRoute.id);
    }
  }

  function handleStatusCheckSync(target: RouteStatusSyncTarget) {
    syncTarget.routeId = target.routeId;
    syncTarget.orphanRouteName = target.orphanRouteName;
    isSyncDialogOpen.value = true;
  }

  async function loadProjectData(projectId: string | null) {
    statusFilter.value = projectId
      ? parseRouteStatusFilter(storageStore.getItem<string>(routeStatusFilterKey(projectId)))
      : 'enabled';
    projectReady.value = false;
    projectReadinessChecked.value = false;
    projectReadinessError.value = '';
    if (!projectId) {
      projectReadinessChecked.value = true;
      return;
    }
    try {
      const status = await projectInitializationApi.getStatus(projectId);
      if (projectStore.activeProjectId !== projectId) {
        return;
      }
      projectReadinessChecked.value = true;
      if (status.status !== 'ready') {
        return;
      }
    } catch {
      projectReadinessError.value = t('route.toast.loadFailed');
      projectReadinessChecked.value = true;
      return;
    }
    if (projectStore.activeProjectId !== projectId) {
      return;
    }
    projectReady.value = true;
    void fetchRoutes();
  }

  onMounted(() => {
    void loadProjectData(projectStore.activeProjectId);
  });

  watch(
    () => projectStore.activeProjectId,
    (projectId, previousProjectId) => {
      if (!projectId || projectId === previousProjectId) {
        return;
      }
      isFormDialogOpen.value = false;
      isSyncDialogOpen.value = false;
      isStatusCheckDialogOpen.value = false;
      pagination.current = 1;
      void loadProjectData(projectId);
    }
  );
</script>
