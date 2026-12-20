<template>
  <div class="space-y-6">
    <AppToolbar class="app-toolbar-simple" :aria-label="t('project.toolbar')">
      <div class="app-toolbar-row shrink-0">
        <label for="project-status-filter" class="sr-only">{{ t('project.filterStatus') }}</label>
        <SelectControl
          id="project-status-filter"
          :model-value="statusFilter"
          :options="statusSelectOptions"
          :disabled="loadStatus === 'loading'"
          :placeholder="t('project.filterStatus')"
          width-class="w-40 shrink-0"
          @update:model-value="handleStatusChange"
        />
        <SearchControl
          v-model="searchText"
          class="shrink-0"
          :placeholder="t('project.searchPlaceholder')"
          :loading="loadStatus === 'loading'"
          @search="handleSearch"
        />
      </div>
      <div class="flex items-center gap-3">
        <button type="button" class="app-button" :disabled="operating" @click="openHandoverDialog">
          <Upload class="size-4" />
          {{ t('project.importHandover') }}
        </button>
        <button
          type="button"
          class="app-button-primary"
          :disabled="operating"
          @click="openCreateDialog"
        >
          <Plus class="size-4" />
          {{ t('project.createProject') }}
        </button>
      </div>
    </AppToolbar>

    <div class="app-list-surface">
      <AppLoadingState v-if="loadStatus === 'loading'" />
      <div v-else-if="loadStatus === 'error'" class="space-y-3 py-16 text-center">
        <p class="text-sm text-destructive" role="alert">
          {{ loadError || t('project.loadFailed') }}
        </p>
        <button type="button" class="app-button" @click="fetchProjects">
          {{ t('common.retry') }}
        </button>
      </div>
      <AppEmptyState v-else-if="filteredProjects.length === 0" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table min-w-[900px]">
          <colgroup>
            <col class="w-[20%]" />
            <col class="w-[15%]" />
            <col class="w-[10%]" />
            <col class="w-[20%]" />
            <col class="w-[20%]" />
            <col class="w-[15%]" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('project.name') }}</th>
              <th>{{ t('project.code') }}</th>
              <th>{{ t('common.status') }}</th>
              <th>{{ t('common.createdAt') }}</th>
              <th>{{ t('common.updatedAt') }}</th>
              <th>{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="project in pagedProjects" :key="project.id">
              <td class="max-w-0 text-foreground">
                <AppTruncatedText :text="project.name" as-child>
                  <router-link :to="`/project/${project.id}`" class="app-link">
                    {{ project.name }}
                  </router-link>
                </AppTruncatedText>
              </td>
              <td class="whitespace-nowrap text-foreground">{{ project.code }}</td>
              <td>
                <AppBadge v-if="project.is_active" variant="status" tone="success">
                  {{ t('project.active') }}
                </AppBadge>
                <AppBadge v-else variant="status" tone="default">
                  {{ t('project.deprecated') }}
                </AppBadge>
              </td>
              <td class="whitespace-nowrap text-foreground">
                <AppTableTime :time="project.created_at" />
              </td>
              <td class="whitespace-nowrap text-foreground">
                <AppTableTime :time="project.updated_at" />
              </td>
              <td class="app-table-actions whitespace-nowrap">
                <div class="flex items-center gap-3">
                  <button
                    type="button"
                    class="app-link"
                    :disabled="operating"
                    @click="openEditDialog(project)"
                  >
                    {{ t('common.edit') }}
                  </button>
                  <button
                    v-if="project.is_active"
                    type="button"
                    class="app-link-danger"
                    :disabled="operating"
                    @click="openDeprecateDialog(project)"
                  >
                    {{ t('project.deprecate') }}
                  </button>
                  <template v-else>
                    <button
                      type="button"
                      class="app-link"
                      :disabled="operating"
                      @click="handleRestore(project)"
                    >
                      {{ t('project.restore') }}
                    </button>
                    <button
                      type="button"
                      class="app-link-danger"
                      :disabled="operating"
                      @click="openDeleteDialog(project)"
                    >
                      {{ t('common.delete') }}
                    </button>
                  </template>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <ListPagination
        v-if="loadStatus === 'success' && filteredProjects.length > 0"
        :current="pagination.current"
        :page-size="pagination.pageSize"
        :total="filteredProjects.length"
        :total-pages="totalPages"
        @change-page="goPage"
        @change-page-size="handlePageSizeChange"
      />
    </div>

    <ProjectFormDialog
      :open="isDialogOpen"
      :project="editingProject"
      :busy="operating"
      :submit-error="submitError"
      @update:open="handleFormDialogOpenChange"
      @submit="handleSave"
    />

    <ProjectHandoverImportDialog
      :open="isHandoverDialogOpen"
      :target-projects="projectStore.activeProjects"
      @update:open="handleHandoverOpenChange"
      @imported="handleHandoverImported"
    />

    <ProjectLifecycleDialogs
      :deprecate-open="isDeprecateDialogOpen"
      :delete-open="isDeleteDialogOpen"
      :deprecate-project-name="deprecatingProject?.name"
      :delete-project-name="deletingProject?.name"
      :busy="operating"
      :deprecate-error="deprecateSubmitError"
      :delete-error="deleteSubmitError"
      @update:deprecate-open="handleDeprecateOpenChange"
      @update:delete-open="handleDeleteOpenChange"
      @confirm-deprecate="handleDeprecate"
      @confirm-delete="handleDelete"
    />
  </div>
</template>

<script setup lang="ts">
  import { Plus, Upload } from '@lucide/vue';
  import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import AppToolbar from '@/components/ui/AppToolbar.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import SelectControl, { type SelectOptionValue } from '@/components/ui/SelectControl.vue';
  import { useAbortableRequest } from '@/composables/useAbortableRequest';
  import { useToast } from '@/composables/useToast';
  import type { ProjectResp } from '@/gen/proto/orbit/v1/project/project';
  import { useProjectStore } from '@/stores/project';
  import { useProjectInitializationStore } from '@/stores/projectInitialization';
  import { defaultReadyRedirect } from '@/router/projectReadiness';
  import { useStorageStore } from '@/stores/storage';
  import ProjectFormDialog from './components/ProjectFormDialog.vue';
  import ProjectHandoverImportDialog from './components/ProjectHandoverImportDialog.vue';
  import ProjectLifecycleDialogs from './components/ProjectLifecycleDialogs.vue';
  import {
    PROJECT_STATUS_FILTER_KEY,
    filterProjects,
    parseProjectStatusFilter,
    type ProjectStatusFilter,
  } from './projectFilter';

  const router = useRouter();
  const route = useRoute();
  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();
  const initializationStore = useProjectInitializationStore();
  const storageStore = useStorageStore();
  const { loading: operating, execute: executeOp } = useAbortableRequest();

  let active = true;
  let fetchRequestSeq = 0;

  onUnmounted(() => {
    active = false;
    fetchRequestSeq += 1;
  });

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const loadError = ref('');
  const statusFilter = ref<ProjectStatusFilter>(
    parseProjectStatusFilter(storageStore.getItem<string>(PROJECT_STATUS_FILTER_KEY))
  );
  const statusSelectOptions = computed(() => [
    { value: 'active', label: t('project.active') },
    { value: 'deprecated', label: t('project.deprecated') },
  ]);
  const searchText = ref('');
  const appliedSearch = ref('');
  const isDialogOpen = ref(false);
  const isDeprecateDialogOpen = ref(false);
  const isDeleteDialogOpen = ref(false);
  const isHandoverDialogOpen = ref(false);
  const editingProject = ref<ProjectResp | null>(null);
  const deprecatingProject = ref<ProjectResp | null>(null);
  const deletingProject = ref<ProjectResp | null>(null);
  const pagination = reactive({ current: 1, pageSize: 10 });
  const submitError = ref('');
  const deprecateSubmitError = ref('');
  const deleteSubmitError = ref('');

  const filteredProjects = computed(() =>
    filterProjects(projectStore.projects, statusFilter.value, appliedSearch.value)
  );
  const totalPages = computed(() =>
    Math.max(1, Math.ceil(filteredProjects.value.length / pagination.pageSize))
  );
  watch(totalPages, (pages) => {
    if (pagination.current > pages) {
      pagination.current = pages;
    }
  });
  const pagedProjects = computed(() => {
    const start = (pagination.current - 1) * pagination.pageSize;
    return filteredProjects.value.slice(start, start + pagination.pageSize);
  });

  function clearHandoverQuery() {
    if (route.query.handover === undefined) {
      return;
    }
    const nextQuery = { ...route.query };
    delete nextQuery.handover;
    void router.replace({ query: nextQuery });
  }

  function openCreateDialog() {
    if (operating.value) {
      return;
    }
    editingProject.value = null;
    submitError.value = '';
    isDialogOpen.value = true;
  }

  function openEditDialog(project: ProjectResp) {
    if (operating.value) {
      return;
    }
    editingProject.value = project;
    submitError.value = '';
    isDialogOpen.value = true;
  }

  function handleFormDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isDialogOpen.value = nextOpen;
    if (!nextOpen) {
      submitError.value = '';
    }
  }

  function openHandoverDialog() {
    if (operating.value) {
      return;
    }
    isHandoverDialogOpen.value = true;
  }

  function handleHandoverOpenChange(nextOpen: boolean) {
    isHandoverDialogOpen.value = nextOpen;
    if (!nextOpen) {
      clearHandoverQuery();
    }
  }

  function handleHandoverImported(project: ProjectResp) {
    void router.push({ name: 'ProjectDetail', params: { id: project.id } });
  }

  function openDeprecateDialog(project: ProjectResp) {
    if (operating.value) {
      return;
    }
    deprecatingProject.value = project;
    deprecateSubmitError.value = '';
    isDeprecateDialogOpen.value = true;
  }

  function handleDeprecateOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isDeprecateDialogOpen.value = nextOpen;
    if (!nextOpen) {
      deprecateSubmitError.value = '';
    }
  }

  function openDeleteDialog(project: ProjectResp) {
    if (operating.value) {
      return;
    }
    deletingProject.value = project;
    deleteSubmitError.value = '';
    isDeleteDialogOpen.value = true;
  }

  function handleDeleteOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    isDeleteDialogOpen.value = nextOpen;
    if (!nextOpen) {
      deleteSubmitError.value = '';
    }
  }

  function handleSearch() {
    appliedSearch.value = searchText.value;
    pagination.current = 1;
  }

  function handleStatusChange(value: SelectOptionValue) {
    statusFilter.value = parseProjectStatusFilter(String(value));
    storageStore.setItem(PROJECT_STATUS_FILTER_KEY, statusFilter.value);
    pagination.current = 1;
  }

  function goPage(page: number) {
    pagination.current = page;
  }

  function handlePageSizeChange(pageSize: number) {
    pagination.pageSize = pageSize;
    pagination.current = 1;
  }

  async function fetchProjects() {
    const seq = ++fetchRequestSeq;
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      await projectStore.fetchProjects();
      if (!active || seq !== fetchRequestSeq) {
        return;
      }
      loadStatus.value = 'success';
    } catch (error: unknown) {
      if (!active || seq !== fetchRequestSeq) {
        return;
      }
      loadError.value = error instanceof Error ? error.message : t('project.loadFailed');
      loadStatus.value = 'error';
    }
  }

  async function handleSave(payload: { name: string; code: string }) {
    if (operating.value) {
      return;
    }
    submitError.value = '';
    const editing = editingProject.value;
    try {
      await executeOp(async () => {
        if (editing) {
          await projectStore.updateProject(editing.id, { name: payload.name });
          if (!active) {
            return;
          }
          toast.success(t('project.updated'));
          isDialogOpen.value = false;
        } else {
          const project = await projectStore.createProject({
            name: payload.name,
            code: payload.code,
          });
          if (!active) {
            return;
          }
          toast.success(t('project.created'));
          isDialogOpen.value = false;
          projectStore.setActiveProject(project.id);
          await router.push({
            name: 'ProjectInitialization',
            params: { id: project.id },
            query: { returnTo: defaultReadyRedirect(project.id) },
          });
        }
      });
    } catch (error: unknown) {
      if (!active) {
        return;
      }
      submitError.value = error instanceof Error ? error.message : t('project.saveFailed');
    }
  }

  async function handleDeprecate() {
    if (operating.value || !deprecatingProject.value) {
      return;
    }
    deprecateSubmitError.value = '';
    const projectId = deprecatingProject.value.id;
    try {
      await executeOp(async () => {
        await projectStore.deprecateProject(projectId);
        if (!active) {
          return;
        }
        toast.success(t('project.deprecatedToast'));
        isDeprecateDialogOpen.value = false;
      });
    } catch (error: unknown) {
      if (!active) {
        return;
      }
      deprecateSubmitError.value = error instanceof Error ? error.message : t('project.saveFailed');
    }
  }

  async function handleRestore(project: ProjectResp) {
    if (operating.value) {
      return;
    }
    try {
      await executeOp(async () => {
        await projectStore.restoreProject(project.id);
        if (!active) {
          return;
        }
        toast.success(t('project.restoredToast'));
      });
    } catch (error: unknown) {
      if (!active) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('project.restoreFailed'));
    }
  }

  async function handleDelete() {
    if (operating.value || !deletingProject.value) {
      return;
    }
    deleteSubmitError.value = '';
    const projectId = deletingProject.value.id;
    try {
      await executeOp(async () => {
        await projectStore.deleteProject(projectId);
        initializationStore.clear(projectId);
        if (!active) {
          return;
        }
        toast.success(t('project.deletedToast'));
        isDeleteDialogOpen.value = false;
      });
    } catch (error: unknown) {
      if (!active) {
        return;
      }
      deleteSubmitError.value = error instanceof Error ? error.message : t('project.deleteFailed');
    }
  }

  watch(
    () => route.query.handover,
    (handover) => {
      if (handover === 'import') {
        isHandoverDialogOpen.value = true;
      }
    },
    { immediate: true }
  );

  onMounted(() => {
    void fetchProjects();
  });
</script>
