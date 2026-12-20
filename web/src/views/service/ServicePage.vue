<template>
  <div class="space-y-6">
    <ToolbarRoot
      class="app-toolbar-scroll flex items-center gap-6"
      :aria-label="t('service.toolbar')"
    >
      <div class="app-toolbar-row shrink-0">
        <label for="service-status-filter" class="sr-only">{{ t('service.filterStatus') }}</label>
        <SelectControl
          id="service-status-filter"
          :model-value="query.status"
          :options="statusSelectOptions"
          :disabled="loadStatus === 'loading'"
          :placeholder="t('service.filterStatus')"
          width-class="w-40 shrink-0"
          @update:model-value="handleStatusChange"
        />
        <SearchControl
          v-model="query.search"
          :placeholder="t('service.searchPlaceholder')"
          :loading="loadStatus === 'loading'"
          class="w-96 shrink-0"
          @search="handleSearch"
        />
      </div>
      <div class="ml-auto flex shrink-0 items-center gap-3">
        <ToggleGroupRoot
          v-model="viewMode"
          type="single"
          class="app-segmented-control"
          :aria-label="t('service.viewMode')"
        >
          <ToggleGroupItem
            value="card"
            class="app-segmented-item"
            :aria-label="t('service.cardView')"
            :title="t('service.cardView')"
          >
            <LayoutGrid class="size-4" />
          </ToggleGroupItem>
          <ToggleGroupItem
            value="table"
            class="app-segmented-item"
            :aria-label="t('service.tableView')"
            :title="t('service.tableView')"
          >
            <List class="size-4" />
          </ToggleGroupItem>
        </ToggleGroupRoot>
        <button
          type="button"
          class="app-button"
          :disabled="!projectStore.activeProjectId"
          @click="isStatusCheckDialogOpen = true"
        >
          <RefreshCw class="size-4" />
          {{ t('service.statusCheck.title') }}
        </button>
        <button class="app-button-primary" :disabled="operating" @click="openCreateDialog">
          <Plus class="size-4" />
          {{ t('service.actions.create') }}
        </button>
      </div>
    </ToolbarRoot>

    <div v-if="loadStatus === 'loading'" class="app-list-surface">
      <AppLoadingState />
    </div>

    <div v-else-if="loadStatus === 'error'" class="app-list-surface">
      <div class="py-16 text-center text-destructive">
        <p class="text-sm">{{ loadError || t('service.toast.loadFailed') }}</p>
      </div>
    </div>

    <div v-else-if="services.length === 0" class="app-list-surface">
      <AppEmptyState />
    </div>

    <div v-else-if="viewMode === 'card'" class="space-y-6">
      <div class="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
        <article v-for="svc in services" :key="svc.id" class="app-card flex min-h-56 flex-col p-5">
          <div class="flex items-start justify-between gap-4">
            <div class="min-w-0 space-y-1">
              <h2 class="text-sm font-normal text-foreground">
                <AppTruncatedText :text="svc.application_name" as-child>
                  <router-link
                    :to="
                      projectStore.activeProjectId
                        ? projectPath(projectStore.activeProjectId, `/service/${svc.id}`)
                        : '/projects'
                    "
                    class="app-link text-foreground"
                  >
                    {{ svc.application_name }}
                  </router-link>
                </AppTruncatedText>
              </h2>
              <AppTruncatedText :text="svc.code" class="text-sm text-foreground" />
            </div>
            <ServiceStatusBadge :status="svc.status" />
          </div>

          <dl class="mt-5 grid gap-3 text-sm">
            <div class="flex items-center justify-between gap-3">
              <dt class="shrink-0 whitespace-nowrap text-muted-foreground">
                {{ t('service.fields.version') }}
              </dt>
              <dd class="min-w-0 text-right">
                <AppTruncatedText :text="svc.version_label" as-child>
                  <router-link
                    :to="
                      projectStore.activeProjectId
                        ? projectPath(projectStore.activeProjectId, `/version/${svc.version_id}`)
                        : '/projects'
                    "
                    class="app-link text-foreground"
                  >
                    {{ svc.version_label }}
                  </router-link>
                </AppTruncatedText>
              </dd>
            </div>
            <div class="flex items-center justify-between gap-3">
              <dt class="shrink-0 whitespace-nowrap text-muted-foreground">
                {{ t('common.updatedAt') }}
              </dt>
              <dd><AppTableTime :time="svc.updated_at" /></dd>
            </div>
          </dl>

          <div
            class="mt-auto flex flex-wrap items-center gap-3 border-t border-border pt-4 text-sm"
          >
            <AppTooltip
              :content="
                svc.application_kind === 'gateway' ? t('service.deploy.gatewayEntry') : undefined
              "
            >
              <span :tabindex="svc.application_kind === 'gateway' ? 0 : undefined">
                <button
                  class="app-link"
                  :disabled="operating || svc.application_kind === 'gateway'"
                  @click="openDeployDialog(svc)"
                >
                  {{ t('service.actions.deploy') }}
                </button>
              </span>
            </AppTooltip>
            <button class="app-link-danger" :disabled="operating" @click="openStopDialog(svc)">
              {{ t('service.actions.stop') }}
            </button>
          </div>
        </article>
      </div>

      <ListPagination
        standalone
        :current="pagination.current"
        :page-size="pagination.pageSize"
        :total="pagination.total"
        :total-pages="totalPages"
        @change-page="goPage"
        @change-page-size="handlePageSizeChange"
      />
    </div>

    <div v-else class="app-list-surface">
      <div class="overflow-x-auto">
        <table class="app-data-table table-fixed min-w-[960px]">
          <colgroup>
            <col class="w-[18%]" />
            <col class="w-[24%]" />
            <col />
            <col class="w-32" />
            <col class="w-28" />
            <col class="w-32" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('service.fields.application') }}</th>
              <th>{{ t('service.fields.code') }}</th>
              <th>{{ t('service.fields.version') }}</th>
              <th>{{ t('common.status') }}</th>
              <th>{{ t('common.updatedAt') }}</th>
              <th>{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="svc in services" :key="svc.id">
              <td>
                <AppTruncatedText :text="svc.application_name" as-child>
                  <router-link
                    :to="
                      projectStore.activeProjectId
                        ? projectPath(projectStore.activeProjectId, `/service/${svc.id}`)
                        : '/projects'
                    "
                    class="app-link"
                  >
                    {{ svc.application_name }}
                  </router-link>
                </AppTruncatedText>
              </td>
              <td class="text-foreground"><AppTruncatedText :text="svc.code" /></td>
              <td>
                <AppTruncatedText :text="svc.version_label" as-child>
                  <router-link
                    :to="
                      projectStore.activeProjectId
                        ? projectPath(projectStore.activeProjectId, `/version/${svc.version_id}`)
                        : '/projects'
                    "
                    class="app-link"
                  >
                    {{ svc.version_label }}
                  </router-link>
                </AppTruncatedText>
              </td>
              <td>
                <ServiceStatusBadge :status="svc.status" />
              </td>
              <td class="whitespace-nowrap text-foreground">
                <AppTableTime :time="svc.updated_at" />
              </td>
              <td class="app-table-actions">
                <div class="flex items-center gap-3 whitespace-nowrap">
                  <AppTooltip
                    :content="
                      svc.application_kind === 'gateway'
                        ? t('service.deploy.gatewayEntry')
                        : undefined
                    "
                  >
                    <span :tabindex="svc.application_kind === 'gateway' ? 0 : undefined">
                      <button
                        class="app-link"
                        :disabled="operating || svc.application_kind === 'gateway'"
                        @click="openDeployDialog(svc)"
                      >
                        {{ t('service.actions.deploy') }}
                      </button>
                    </span>
                  </AppTooltip>
                  <button
                    class="app-link-danger"
                    :disabled="operating"
                    @click="openStopDialog(svc)"
                  >
                    {{ t('service.actions.stop') }}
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

    <ServiceStatusCheckDialog
      v-model:open="isStatusCheckDialogOpen"
      :project-id="projectStore.activeProjectId || ''"
      @finished="handleStatusCheckFinished"
    />

    <ServiceCreateDialog
      ref="createDialog"
      :project-id="projectStore.activeProjectId"
      :busy="operating"
      @update:busy="createBusy = $event"
    />

    <ServiceDeployDialog
      ref="deployDialog"
      :project-id="projectStore.activeProjectId"
      :busy="operating"
      @update:busy="deployBusy = $event"
      @deployed="fetchServices"
    />

    <ServiceStopDialog
      ref="stopDialog"
      :project-id="projectStore.activeProjectId"
      :busy="operating"
      @update:busy="stopBusy = $event"
      @stopped="fetchServices"
    />
  </div>
</template>

<script setup lang="ts">
  import { LayoutGrid, List, Plus, RefreshCw } from '@lucide/vue';
  import { ToggleGroupItem, ToggleGroupRoot, ToolbarRoot } from 'reka-ui';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { serviceApi } from '@/api/service/service';
  import ServiceDeployDialog from '@/components/service/ServiceDeployDialog.vue';
  import ServiceStatusBadge from '@/components/service/ServiceStatusBadge.vue';
  import ServiceStopDialog from '@/components/service/ServiceStopDialog.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTooltip from '@/components/ui/AppTooltip.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import SelectControl, { type SelectOptionValue } from '@/components/ui/SelectControl.vue';
  import type { AsyncStatus } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import type { ServiceResp } from '@/gen/proto/orbit/v1/service/service';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { useStorageStore } from '@/stores/storage';
  import ServiceCreateDialog from './components/ServiceCreateDialog.vue';
  import ServiceStatusCheckDialog from './components/ServiceStatusCheckDialog.vue';

  const serviceStatusFilterKey = (projectId: string) =>
    `pomelo_orbit_service_status_filter:${projectId}`;

  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();
  const storageStore = useStorageStore();

  const loadStatus = ref<AsyncStatus>('idle');
  const loadError = ref('');
  let loadRequestSeq = 0;

  const services = ref<ServiceResp[]>([]);
  const viewMode = ref<'card' | 'table'>('table');
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const totalPages = computed(() => Math.ceil(pagination.total / pagination.pageSize) || 1);

  const query = reactive({
    status: '',
    search: '',
  });

  const statusSelectOptions = ['running', 'stopped', 'faulted'].map((value) => ({
    value,
    label: value,
  }));

  const isStatusCheckDialogOpen = ref(false);
  const createDialog = ref<InstanceType<typeof ServiceCreateDialog>>();
  const deployDialog = ref<InstanceType<typeof ServiceDeployDialog>>();
  const stopDialog = ref<InstanceType<typeof ServiceStopDialog>>();

  const createBusy = ref(false);
  const deployBusy = ref(false);
  const stopBusy = ref(false);
  const operating = computed(() => createBusy.value || deployBusy.value || stopBusy.value);

  function handleStatusCheckFinished(projectId: string) {
    if (projectStore.activeProjectId === projectId) {
      void fetchServices();
    }
  }

  async function fetchServices() {
    const requestSeq = ++loadRequestSeq;
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      services.value = [];
      pagination.total = 0;
      loadStatus.value = 'idle';
      loadError.value = '';
      return;
    }
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const resp = await serviceApi.list(projectId, {
        page: pagination.current,
        per_page: pagination.pageSize,
        status: query.status || undefined,
        search: query.search.trim() || undefined,
      });
      if (requestSeq !== loadRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      services.value = resp.items;
      pagination.total = resp.total;
      loadStatus.value = 'loaded';
    } catch (error) {
      if (requestSeq !== loadRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      services.value = [];
      pagination.total = 0;
      loadError.value = error instanceof Error ? error.message : t('service.toast.loadFailed');
      loadStatus.value = 'error';
      toast.error(t('service.toast.loadFailed'));
    }
  }

  function openCreateDialog() {
    void createDialog.value?.open();
  }

  function openDeployDialog(service: ServiceResp) {
    void deployDialog.value?.open(service);
  }

  function openStopDialog(service: ServiceResp) {
    stopDialog.value?.open(service);
  }

  function handleSearch() {
    pagination.current = 1;
    void fetchServices();
  }

  function handleStatusChange(value: SelectOptionValue) {
    query.status = String(value);
    const projectId = projectStore.activeProjectId;
    if (projectId) {
      storageStore.setItem(serviceStatusFilterKey(projectId), query.status);
    }
    handleSearch();
  }

  function goPage(page: number) {
    pagination.current = page;
    void fetchServices();
  }

  function handlePageSizeChange(size: number) {
    pagination.pageSize = size;
    pagination.current = 1;
    void fetchServices();
  }

  watch(
    () => projectStore.activeProjectId,
    (projectId) => {
      isStatusCheckDialogOpen.value = false;
      createDialog.value?.close();
      deployDialog.value?.close();
      stopDialog.value?.close();
      query.status = projectId
        ? (storageStore.getItem<string>(serviceStatusFilterKey(projectId)) ?? '')
        : '';
      query.search = '';
      pagination.current = 1;
      void fetchServices();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    loadRequestSeq += 1;
  });
</script>
