<template>
  <div class="space-y-6">
    <AppToolbar class="app-toolbar-scroll" :aria-label="t('pipelineRun.toolbar')">
      <div class="app-toolbar-row">
        <RepositorySelect
          :model-value="repositoryId"
          :project-id="projectStore.activeProjectId"
          :placeholder="t('pipelineRun.filterRepository')"
          width-class="app-toolbar-select"
          @update:model-value="updateRepositoryId"
        />
        <SearchControl
          v-model="searchText"
          :placeholder="t('pipelineRun.searchPlaceholder')"
          :loading="loadStatus === 'loading'"
          class="shrink-0"
          @search="handleSearch"
        />
      </div>
    </AppToolbar>
    <div class="app-list-surface">
      <AppLoadingState v-if="loadStatus === 'loading'" />
      <p v-else-if="loadStatus === 'error'" class="py-16 text-center text-sm text-destructive">
        {{ loadError || t('pipelineRun.toast.loadFailed') }}
      </p>
      <AppEmptyState v-else-if="runs.length === 0" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table min-w-[1120px]">
          <thead>
            <tr>
              <th>ID</th>
              <th>{{ t('pipelineRun.fields.pipeline') }}</th>
              <th>{{ t('pipelineRun.fields.repository') }}</th>
              <th>{{ t('pipelineRun.fields.ref') }}</th>
              <th>{{ t('common.status') }}</th>
              <th>{{ t('pipelineRun.fields.startTime') }}</th>
              <th>{{ t('pipelineRun.fields.duration') }}</th>
              <th>{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="run in runs" :key="run.id">
              <td class="break-all">
                <router-link
                  :to="
                    projectStore.activeProjectId
                      ? projectPath(projectStore.activeProjectId, `/pipeline-run/${run.id}`)
                      : '/projects'
                  "
                  class="app-link"
                >
                  {{ run.id }}
                </router-link>
              </td>
              <td>
                <router-link
                  :to="
                    projectStore.activeProjectId
                      ? projectPath(projectStore.activeProjectId, `/pipeline/${run.pipeline_id}`)
                      : '/projects'
                  "
                  class="app-link"
                >
                  {{ run.pipeline_name }}
                </router-link>
              </td>
              <td>
                <router-link
                  :to="
                    projectStore.activeProjectId
                      ? projectPath(
                          projectStore.activeProjectId,
                          `/repository/${run.repository_id}`
                        )
                      : '/projects'
                  "
                  class="app-link"
                >
                  {{ run.repository_name }}
                </router-link>
              </td>
              <td class="text-foreground">{{ run.repository_ref }}</td>
              <td>
                <AppBadge variant="status" :tone="statusTone(run.status)">
                  {{ run.status }}
                </AppBadge>
              </td>
              <td class="whitespace-nowrap text-foreground">
                <AppTableTime :time="run.started_at" />
              </td>
              <td class="whitespace-nowrap text-foreground">
                {{ formatDuration(run.started_at, run.finished_at) }}
              </td>
              <td class="app-table-actions whitespace-nowrap">
                <button
                  v-if="isComplete(run.status)"
                  type="button"
                  class="app-link-danger"
                  :disabled="operating"
                  @click="openDeleteDialog(run)"
                >
                  {{ t('common.delete') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <ListPagination
        v-if="loadStatus !== 'error'"
        :current="pagination.current"
        :page-size="pagination.pageSize"
        :total="pagination.total"
        :total-pages="totalPages"
        @change-page="goPage"
        @change-page-size="changePageSize"
      />
    </div>

    <AppDialog
      :open="isDeleteDialogOpen"
      :title="t('pipelineRun.confirmDelete')"
      width-class="w-[min(420px,calc(100vw-32px))]"
      @update:open="handleDeleteDialogOpenChange"
    >
      <p class="text-sm text-foreground">
        {{ t('pipelineRun.deleteConfirm', { id: pendingDelete?.id ?? '' }) }}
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
  import AppToolbar from '@/components/ui/AppToolbar.vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { pipelineRunApi } from '@/api/pipeline_run/pipeline_run';
  import RepositorySelect from '@/components/repository/RepositorySelect.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { PipelineRunResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_run';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { isComplete, statusTone } from '@/utils/status';
  import { formatDuration } from '@/utils/time';

  const projectStore = useProjectStore();
  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const { t } = useI18n();

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const loadError = ref('');
  const operating = ref(false);

  function readRouteRepositoryId(value: unknown): string {
    return typeof value === 'string' ? value : '';
  }

  const runs = ref<PipelineRunResp[]>([]);
  const repositoryId = ref(readRouteRepositoryId(route.query.repository_id));
  const searchText = ref('');
  const appliedSearch = ref('');
  const isDeleteDialogOpen = ref(false);
  const pendingDelete = ref<PipelineRunResp>();
  const deleteSubmitError = ref('');
  const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
  const totalPages = computed(() => Math.ceil(pagination.total / pagination.pageSize));

  let listRequestSeq = 0;
  let deleteRequestSeq = 0;
  let active = true;

  async function fetchRuns() {
    const requestSeq = ++listRequestSeq;
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      runs.value = [];
      pagination.total = 0;
      loadError.value = '';
      loadStatus.value = 'idle';
      return;
    }
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const response = await pipelineRunApi.list(projectId, {
        repository_id: repositoryId.value || undefined,
        search: appliedSearch.value.trim() || undefined,
        page: pagination.current,
        per_page: pagination.pageSize,
      });
      if (!active || requestSeq !== listRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      runs.value = response.items;
      pagination.total = response.total;
      loadStatus.value = 'success';
    } catch (reason) {
      if (!active || requestSeq !== listRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      const message = reason instanceof Error ? reason.message : t('pipelineRun.toast.loadFailed');
      loadError.value = message;
      loadStatus.value = 'error';
      toast.error(message);
    }
  }

  function updateRepositoryId(value: string | number | boolean) {
    const nextId = String(value || '');
    if (nextId === repositoryId.value) {
      return;
    }
    void router.replace({ query: { ...route.query, repository_id: nextId || undefined } });
  }

  function handleSearch() {
    appliedSearch.value = searchText.value;
    pagination.current = 1;
    void fetchRuns();
  }

  function goPage(page: number) {
    pagination.current = page;
    void fetchRuns();
  }

  function changePageSize(pageSize: number) {
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchRuns();
  }

  function openDeleteDialog(run: PipelineRunResp) {
    if (operating.value) {
      return;
    }
    pendingDelete.value = run;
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
    const run = pendingDelete.value;
    const projectId = projectStore.activeProjectId;
    if (!run || !projectId || operating.value) {
      return;
    }
    const requestSeq = ++deleteRequestSeq;
    deleteSubmitError.value = '';
    operating.value = true;
    try {
      await pipelineRunApi.delete(projectId, run.id);
      if (
        !active ||
        requestSeq !== deleteRequestSeq ||
        projectStore.activeProjectId !== projectId
      ) {
        return;
      }
      toast.success(t('pipelineRun.toast.deleteSuccess'));
      if (runs.value.length === 1 && pagination.current > 1) {
        pagination.current -= 1;
      }
      closeDeleteDialog();
      await fetchRuns();
    } catch (error) {
      if (
        !active ||
        requestSeq !== deleteRequestSeq ||
        projectStore.activeProjectId !== projectId
      ) {
        return;
      }
      deleteSubmitError.value =
        error instanceof Error ? error.message : t('pipelineRun.toast.deleteFailed');
    } finally {
      if (active && requestSeq === deleteRequestSeq) {
        operating.value = false;
      }
    }
  }

  watch(
    () => route.query.repository_id,
    (value) => {
      const nextId = readRouteRepositoryId(value);
      if (nextId === repositoryId.value) {
        return;
      }
      repositoryId.value = nextId;
      pagination.current = 1;
      if (projectStore.activeProjectId) {
        void fetchRuns();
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
        repositoryId.value = '';
        searchText.value = '';
        appliedSearch.value = '';
        runs.value = [];
        pagination.current = 1;
        pagination.total = 0;
        if (route.query.repository_id) {
          void router.replace({ query: { ...route.query, repository_id: undefined } });
        }
      }
      if (!nextProjectId) {
        listRequestSeq += 1;
        runs.value = [];
        pagination.total = 0;
        loadError.value = '';
        loadStatus.value = 'idle';
        return;
      }
      void fetchRuns();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    listRequestSeq += 1;
    deleteRequestSeq += 1;
  });
</script>
