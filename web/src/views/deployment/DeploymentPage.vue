<template>
  <div class="space-y-6">
    <AppToolbar class="app-toolbar-scroll" :aria-label="t('deployment.toolbar')">
      <div class="app-toolbar-row">
        <ComboboxSelect
          :model-value="query.application_id"
          :options="appSelectOptions"
          :placeholder="t('deployment.filterApplication')"
          width-class="app-toolbar-select"
          @update:model-value="handleApplicationChange"
        />
        <SearchControl
          v-model="searchText"
          :placeholder="t('deployment.searchPlaceholder')"
          :loading="loadStatus === 'loading'"
          class="shrink-0"
          @search="handleSearch"
        />
        <button
          v-if="canReadAssistant && projectStore.activeProjectId"
          class="app-button"
          type="button"
          @click="openAssistant"
        >
          <MessageSquareText :size="16" aria-hidden="true" />
          <span>{{ t('nav.assistant') }}</span>
        </button>
      </div>
    </AppToolbar>

    <!-- Table Card -->
    <div class="app-list-surface">
      <AppLoadingState v-if="loadStatus === 'loading'" />
      <div v-else-if="loadStatus === 'error'" class="py-16 text-center text-destructive">
        <p class="text-sm">{{ loadError || t('deployment.toast.loadFailed') }}</p>
      </div>
      <AppEmptyState v-else-if="deployments.length === 0" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table min-w-[1120px]">
          <thead>
            <tr>
              <th>ID</th>
              <th>{{ t('deployment.fields.service') }}</th>
              <th>{{ t('deployment.fields.operationType') }}</th>
              <th>{{ t('deployment.fields.triggerType') }}</th>
              <th>{{ t('common.status') }}</th>
              <th>{{ t('deployment.fields.startTime') }}</th>
              <th>{{ t('deployment.fields.duration') }}</th>
              <th>{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="deployment in deployments" :key="deployment.id">
              <td class="break-all">
                <router-link
                  :to="
                    projectStore.activeProjectId
                      ? projectPath(projectStore.activeProjectId, `/deployment/${deployment.id}`)
                      : '/projects'
                  "
                  class="app-link"
                >
                  {{ deployment.id }}
                </router-link>
              </td>
              <td>
                <router-link
                  v-if="deployment.service_id && projectStore.activeProjectId"
                  :to="
                    projectPath(projectStore.activeProjectId, `/service/${deployment.service_id}`)
                  "
                  class="app-link"
                >
                  {{
                    deployment.application_name ||
                    deployment.application_id ||
                    deployment.service_id
                  }}
                </router-link>
                <span v-else class="text-muted-foreground">-</span>
              </td>
              <td>
                <AppBadge variant="pill">{{ deployment.operation_type }}</AppBadge>
              </td>
              <td>
                <AppBadge variant="pill">{{ deployment.trigger_type }}</AppBadge>
              </td>
              <td>
                <AppBadge
                  variant="status"
                  :tone="statusTone(deployment.status)"
                  :title="
                    deployment.status === 'faulted'
                      ? deployment.error_message || undefined
                      : undefined
                  "
                >
                  {{ deployment.status }}
                </AppBadge>
              </td>
              <td class="text-foreground"><AppTableTime :time="deployment.started_at" /></td>
              <td class="text-foreground">
                {{ formatDuration(deployment.started_at, deployment.finished_at) }}
              </td>
              <td class="app-table-actions whitespace-nowrap">
                <button
                  v-if="isComplete(deployment.status)"
                  type="button"
                  class="app-link-danger"
                  :disabled="operating"
                  @click="openDeleteDialog(deployment)"
                >
                  {{ t('common.delete') }}
                </button>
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

    <AppDialog
      :open="isDeleteDialogOpen"
      :title="t('deployment.dialog.confirmDelete')"
      width-class="w-[min(420px,calc(100vw-32px))]"
      @update:open="handleDeleteDialogOpenChange"
    >
      <p class="text-sm text-foreground">
        {{ t('deployment.dialog.deleteConfirm', { id: pendingDelete?.id ?? '' }) }}
      </p>
      <p v-if="deleteSubmitError" class="app-field-error mt-3" role="alert">
        {{ deleteSubmitError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          :confirm-label="t('common.delete')"
          variant="destructive"
          @cancel="handleDeleteDialogOpenChange(false)"
          @confirm="handleDelete"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import { MessageSquareText } from '@lucide/vue';
  import AppToolbar from '@/components/ui/AppToolbar.vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { applicationApi } from '@/api/application/application';
  import { deploymentApi } from '@/api/deployment/deployment';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import ComboboxSelect from '@/components/ui/ComboboxSelect.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useToast } from '@/composables/useToast';
  import { PERMISSIONS } from '@/constants/permissions';
  import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
  import type { DeploymentResp } from '@/gen/proto/orbit/v1/deployment/deployment';
  import { useAuthStore } from '@/stores/auth';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { isComplete, statusTone } from '@/utils/status';
  import { formatDuration } from '@/utils/time';

  const route = useRoute();
  const router = useRouter();
  const { t } = useI18n();
  const toast = useToast();
  const authStore = useAuthStore();
  const projectStore = useProjectStore();
  const canReadAssistant = computed(() => authStore.hasPermission(PERMISSIONS.DIALOGUE_READ));

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const loadError = ref('');
  const operating = ref(false);

  const deployments = ref<DeploymentResp[]>([]);
  const isDeleteDialogOpen = ref(false);
  const pendingDelete = ref<DeploymentResp>();
  const deleteSubmitError = ref('');
  const searchText = ref('');
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const totalPages = computed(() => Math.ceil(pagination.total / pagination.pageSize));

  function readRouteApplicationId(value: unknown): string {
    return typeof value === 'string' ? value : '';
  }

  const query = reactive({
    application_id: readRouteApplicationId(route.query.application_id),
  });

  const appOptions = ref<ApplicationResp[]>([]);
  const appSelectOptions = computed(() =>
    appOptions.value.map((app) => ({
      value: app.id,
      label: app.name,
    }))
  );

  let listRequestSeq = 0;
  let appsRequestSeq = 0;
  let deleteRequestSeq = 0;
  let active = true;

  async function loadApps() {
    const requestSeq = ++appsRequestSeq;
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      appOptions.value = [];
      return;
    }
    try {
      const resp = await applicationApi.list(projectId, { per_page: 100 });
      if (!active || requestSeq !== appsRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      appOptions.value = resp.items;
    } catch (err: unknown) {
      if (!active || requestSeq !== appsRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      toast.error(err instanceof Error ? err.message : t('application.toast.loadFailed'));
    }
  }

  async function fetchDeployments() {
    const requestSeq = ++listRequestSeq;
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      deployments.value = [];
      pagination.total = 0;
      loadError.value = '';
      loadStatus.value = 'idle';
      return;
    }
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const res = await deploymentApi.list(projectId, {
        page: pagination.current,
        per_page: pagination.pageSize,
        application_id: query.application_id || undefined,
        search: searchText.value.trim() || undefined,
      });
      if (!active || requestSeq !== listRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      deployments.value = res.items;
      pagination.total = res.total;
      loadStatus.value = 'success';
    } catch (err: unknown) {
      if (!active || requestSeq !== listRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      const message = err instanceof Error ? err.message : t('deployment.toast.loadFailed');
      loadError.value = message;
      loadStatus.value = 'error';
      toast.error(message);
    }
  }

  function handleSearch() {
    pagination.current = 1;
    void fetchDeployments();
  }

  function handleApplicationChange(value: string | number | boolean) {
    const nextValue = String(value || '');
    if (query.application_id === nextValue) {
      return;
    }
    query.application_id = nextValue;
    pagination.current = 1;
    void fetchDeployments();
  }

  function goPage(p: number) {
    pagination.current = p;
    void fetchDeployments();
  }

  function handlePageSizeChange(pageSize: number) {
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchDeployments();
  }

  function openAssistant() {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      return;
    }
    void router.push({
      path: projectPath(projectId, '/assistant'),
      query: { scope: 'cd' },
    });
  }

  function openDeleteDialog(deployment: DeploymentResp) {
    if (operating.value) {
      return;
    }
    pendingDelete.value = deployment;
    deleteSubmitError.value = '';
    isDeleteDialogOpen.value = true;
  }

  function closeDeleteDialog() {
    isDeleteDialogOpen.value = false;
    pendingDelete.value = undefined;
    deleteSubmitError.value = '';
  }

  function handleDeleteDialogOpenChange(open: boolean) {
    if (!open) {
      if (operating.value) {
        return;
      }
      closeDeleteDialog();
      return;
    }
    isDeleteDialogOpen.value = true;
  }

  async function handleDelete() {
    const deployment = pendingDelete.value;
    const projectId = projectStore.activeProjectId;
    if (!deployment || !projectId || operating.value) {
      return;
    }
    const requestSeq = ++deleteRequestSeq;
    deleteSubmitError.value = '';
    operating.value = true;
    try {
      await deploymentApi.delete(projectId, deployment.id);
      if (
        !active ||
        requestSeq !== deleteRequestSeq ||
        projectStore.activeProjectId !== projectId
      ) {
        return;
      }
      toast.success(t('deployment.toast.deleteSuccess'));
      if (deployments.value.length === 1 && pagination.current > 1) {
        pagination.current -= 1;
      }
      closeDeleteDialog();
      await fetchDeployments();
    } catch (err: unknown) {
      if (
        !active ||
        requestSeq !== deleteRequestSeq ||
        projectStore.activeProjectId !== projectId
      ) {
        return;
      }
      deleteSubmitError.value =
        err instanceof Error ? err.message : t('deployment.toast.deleteFailed');
    } finally {
      if (active && requestSeq === deleteRequestSeq) {
        operating.value = false;
      }
    }
  }

  watch(
    () => route.query.application_id,
    (nextQueryValue) => {
      const nextValue = readRouteApplicationId(nextQueryValue);
      if (query.application_id === nextValue) {
        return;
      }
      query.application_id = nextValue;
      pagination.current = 1;
      if (projectStore.activeProjectId) {
        void fetchDeployments();
      }
    }
  );

  watch(
    () => projectStore.activeProjectId,
    (nextProjectId, prevProjectId) => {
      deleteRequestSeq += 1;
      operating.value = false;
      closeDeleteDialog();
      if (prevProjectId && prevProjectId !== nextProjectId) {
        query.application_id = '';
        searchText.value = '';
        pagination.current = 1;
        pagination.total = 0;
        deployments.value = [];
        appOptions.value = [];
        if (route.query.application_id) {
          void router.replace({ query: { ...route.query, application_id: undefined } });
        }
      }
      if (!nextProjectId) {
        listRequestSeq += 1;
        appsRequestSeq += 1;
        deployments.value = [];
        appOptions.value = [];
        pagination.total = 0;
        loadError.value = '';
        loadStatus.value = 'idle';
        return;
      }
      void fetchDeployments();
      void loadApps();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    listRequestSeq += 1;
    appsRequestSeq += 1;
    deleteRequestSeq += 1;
  });
</script>
