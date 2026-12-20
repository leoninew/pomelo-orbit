<template>
  <div class="repository-workspace space-y-6">
    <AppToolbar class="app-toolbar-simple" :aria-label="t('repository.toolbar')">
      <SearchControl
        v-model="searchText"
        :placeholder="t('repository.searchPlaceholder')"
        :loading="loadStatus === 'loading'"
        @search="handleSearch"
      />
      <button
        type="button"
        class="app-button-primary"
        :disabled="operating"
        @click="openCreateModal"
      >
        <Plus class="size-4" />
        {{ t('common.create') }}
      </button>
    </AppToolbar>

    <div class="repository-data app-list-surface">
      <AppLoadingState v-if="loadStatus === 'loading'" />
      <div v-else-if="loadStatus === 'error'" class="space-y-3 py-16 text-center">
        <p class="text-sm text-destructive" role="alert">
          {{ loadError || t('repository.loadListFailed') }}
        </p>
        <button type="button" class="app-button" @click="fetchRepositories">
          {{ t('common.retry') }}
        </button>
      </div>
      <AppEmptyState v-else-if="repositories.length === 0" />
      <div v-else class="overflow-x-auto">
        <table class="repository-table app-data-table">
          <colgroup>
            <col class="w-[17%]" />
            <col class="w-[13%]" />
            <col />
            <col class="w-22" />
            <col class="w-24" />
            <col class="w-22" />
            <col class="w-28" />
            <col class="w-28" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('repository.name') }}</th>
              <th>{{ t('repository.code') }}</th>
              <th>{{ t('repository.location') }}</th>
              <th>{{ t('repository.repositoryType') }}</th>
              <th>{{ t('repository.defaultBranch') }}</th>
              <th>{{ t('repository.gitCredential') }}</th>
              <th>{{ t('common.updatedAt') }}</th>
              <th>{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="repo in repositories" :key="repo.id">
              <td>
                <router-link
                  :to="
                    projectStore.activeProjectId
                      ? projectPath(projectStore.activeProjectId, `/repository/${repo.id}`)
                      : '/projects'
                  "
                  class="repository-name app-link"
                >
                  <FolderGit2 class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                  <AppTruncatedText :text="repo.name" class="min-w-0" />
                </router-link>
              </td>
              <td class="repository-code">
                <span class="app-code-chip"><AppTruncatedText :text="repo.code" /></span>
              </td>
              <td class="repository-location">
                <AppTruncatedText :text="repo.repository_url" />
              </td>
              <td class="whitespace-nowrap text-foreground">
                {{
                  repo.repository_type === 'local_directory'
                    ? t('repository.localDirectory')
                    : t('repository.remoteGit')
                }}
              </td>
              <td>
                <span class="repository-branch max-w-full">
                  <GitBranch class="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
                  <AppTruncatedText :text="repo.default_branch" />
                </span>
              </td>
              <td class="repository-credential whitespace-nowrap">
                <router-link
                  v-if="repo.git_credential_id && projectStore.activeProjectId"
                  :to="
                    projectPath(
                      projectStore.activeProjectId,
                      `/repository-credential/${repo.git_credential_id}`
                    )
                  "
                  class="app-link"
                >
                  {{ t('repository.credentialConfigured') }}
                </router-link>
              </td>
              <td class="repository-updated whitespace-nowrap">
                <AppTableTime :time="repo.updated_at" />
              </td>
              <td class="app-table-actions repository-actions whitespace-nowrap">
                <div class="flex items-center gap-3">
                  <button
                    type="button"
                    class="repository-edit app-link"
                    :disabled="operating"
                    @click="openEditModal(repo)"
                  >
                    {{ t('common.edit') }}
                  </button>
                  <button
                    type="button"
                    class="app-link-danger"
                    :disabled="operating"
                    @click="openDeleteDialog(repo)"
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
        v-if="loadStatus === 'success' && repositories.length > 0"
        :current="pagination.current"
        :page-size="pagination.pageSize"
        :total="pagination.total"
        :total-pages="totalPages"
        @change-page="goPage"
        @change-page-size="handlePageSizeChange"
      />
    </div>
  </div>

  <RepositoryFormDialog
    :open="showCreateModal"
    :project-id="projectStore.activeProjectId"
    :busy="operating"
    :field-errors="createFieldErrors"
    :submit-error="createFormError"
    @update:open="handleCreateModalOpenChange"
    @clear-submit-error="createFormError = ''"
    @submit="handleCreateOk"
  />

  <RepositoryFormDialog
    :open="showEditModal"
    :repository="editingRepository"
    :project-id="projectStore.activeProjectId"
    :busy="operating"
    :field-errors="editFieldErrors"
    :submit-error="editFormError"
    @update:open="handleEditModalOpenChange"
    @clear-submit-error="editFormError = ''"
    @submit="handleEditOk"
  />

  <RepositoryDeleteDialog
    :open="showDeleteDialog"
    :repository-name="pendingDelete?.name"
    :busy="operating"
    :submit-error="deleteSubmitError"
    @update:open="handleDeleteDialogOpenChange"
    @confirm="handleDeleteOk"
  />
</template>

<script setup lang="ts">
  import { FolderGit2, GitBranch, Plus } from '@lucide/vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import AppToolbar from '@/components/ui/AppToolbar.vue';
  import { repositoryApi } from '@/api/repository/repository';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useAbortableRequest } from '@/composables/useAbortableRequest';
  import { useToast } from '@/composables/useToast';
  import type { RepositoryResp } from '@/gen/proto/orbit/v1/repository/repository';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import RepositoryDeleteDialog from './components/RepositoryDeleteDialog.vue';
  import RepositoryFormDialog, {
    type RepositoryFormSubmitPayload,
  } from './components/RepositoryFormDialog.vue';
  import { repositoryFormFeedback, type RepositoryFormErrors } from './repositoryForm';

  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();
  const { loading: operating, execute: executeOp } = useAbortableRequest();

  let active = true;
  let fetchRequestSeq = 0;

  onUnmounted(() => {
    active = false;
    fetchRequestSeq += 1;
  });

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const loadError = ref('');
  const repositories = ref<RepositoryResp[]>([]);
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const totalPages = computed(() => Math.max(1, Math.ceil(pagination.total / pagination.pageSize)));
  const searchText = ref('');
  const appliedSearch = ref('');

  const showCreateModal = ref(false);
  const createFieldErrors = ref<RepositoryFormErrors>({});
  const createFormError = ref('');

  const showEditModal = ref(false);
  const editingRepository = ref<RepositoryResp>();
  const editFieldErrors = ref<RepositoryFormErrors>({});
  const editFormError = ref('');

  const showDeleteDialog = ref(false);
  const pendingDelete = ref<RepositoryResp>();
  const deleteSubmitError = ref('');

  function isCurrentProject(projectId: string): boolean {
    return active && projectStore.activeProjectId === projectId;
  }

  async function fetchRepositories() {
    const projectId = projectStore.activeProjectId;
    const seq = ++fetchRequestSeq;
    if (!projectId) {
      repositories.value = [];
      pagination.total = 0;
      loadStatus.value = 'idle';
      loadError.value = '';
      return;
    }
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const res = await repositoryApi.list(projectId, {
        page: pagination.current,
        per_page: pagination.pageSize,
        search: appliedSearch.value || undefined,
      });
      if (!isCurrentProject(projectId) || seq !== fetchRequestSeq) {
        return;
      }
      repositories.value = res.items;
      pagination.total = res.total;
      loadStatus.value = 'success';
    } catch (error: unknown) {
      if (!isCurrentProject(projectId) || seq !== fetchRequestSeq) {
        return;
      }
      loadError.value = error instanceof Error ? error.message : t('repository.loadListFailed');
      loadStatus.value = 'error';
    }
  }

  function handleSearch() {
    appliedSearch.value = searchText.value.trim();
    pagination.current = 1;
    void fetchRepositories();
  }

  function goPage(page: number) {
    if (page < 1 || page > totalPages.value || page === pagination.current) {
      return;
    }
    pagination.current = page;
    void fetchRepositories();
  }

  function handlePageSizeChange(pageSize: number) {
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchRepositories();
  }

  function openCreateModal() {
    if (operating.value) {
      return;
    }
    if (!projectStore.activeProjectId) {
      toast.error(t('repository.selectProjectFirst'));
      return;
    }
    createFieldErrors.value = {};
    createFormError.value = '';
    showCreateModal.value = true;
  }

  function handleCreateModalOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    showCreateModal.value = open;
    if (!open) {
      createFieldErrors.value = {};
      createFormError.value = '';
    }
  }

  function openEditModal(repository: RepositoryResp) {
    if (operating.value) {
      return;
    }
    if (!projectStore.activeProjectId) {
      toast.error(t('repository.selectProjectFirst'));
      return;
    }
    editingRepository.value = repository;
    editFieldErrors.value = {};
    editFormError.value = '';
    showEditModal.value = true;
  }

  function handleEditModalOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    showEditModal.value = open;
    if (!open) {
      editFieldErrors.value = {};
      editFormError.value = '';
    }
  }

  function openDeleteDialog(repository: RepositoryResp) {
    if (operating.value) {
      return;
    }
    pendingDelete.value = repository;
    deleteSubmitError.value = '';
    showDeleteDialog.value = true;
  }

  function handleDeleteDialogOpenChange(open: boolean) {
    if (!open && operating.value) {
      return;
    }
    showDeleteDialog.value = open;
    if (!open) {
      deleteSubmitError.value = '';
    }
  }

  async function handleCreateOk(payload: RepositoryFormSubmitPayload) {
    if (operating.value) {
      return;
    }
    createFieldErrors.value = {};
    createFormError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      createFormError.value = t('repository.selectProjectFirst');
      return;
    }
    try {
      await executeOp(async () => {
        const repository = await repositoryApi.create(projectId, {
          name: payload.name,
          code: payload.code,
          repository_type: payload.repository_type,
          repository_url: payload.repository_url,
          git_credential_id:
            payload.repository_type === 'remote_git'
              ? payload.git_credential_id || undefined
              : undefined,
          variable_overrides: [],
          default_branch: payload.default_branch,
        });
        if (!isCurrentProject(projectId)) {
          return;
        }
        toast.success(t('repository.createSuccess'));
        showCreateModal.value = false;
        await router.push(projectPath(projectId, `/repository/${repository.id}`));
      });
    } catch (error: unknown) {
      if (!isCurrentProject(projectId)) {
        return;
      }
      const feedback = repositoryFormFeedback(error, t);
      if (feedback?.kind === 'field') {
        createFieldErrors.value = { ...feedback.errors };
      } else if (feedback?.kind === 'form') {
        createFormError.value = feedback.message;
      } else {
        createFormError.value =
          error instanceof Error ? error.message : t('repository.createFailed');
      }
    }
  }

  async function handleEditOk(payload: RepositoryFormSubmitPayload) {
    const repository = editingRepository.value;
    if (operating.value || !repository) {
      return;
    }
    editFieldErrors.value = {};
    editFormError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      editFormError.value = t('repository.selectProjectFirst');
      return;
    }
    try {
      await executeOp(async () => {
        const updated = await repositoryApi.update(projectId, repository.id, {
          name: payload.name,
          repository_type: payload.repository_type,
          repository_url: payload.repository_url,
          git_credential_id:
            payload.repository_type === 'remote_git' ? payload.git_credential_id : '',
          default_branch: payload.default_branch,
        });
        if (!isCurrentProject(projectId)) {
          return;
        }
        repositories.value = repositories.value.map((item) =>
          item.id === updated.id ? updated : item
        );
        editingRepository.value = updated;
        toast.success(t('repository.updateSuccess'));
        showEditModal.value = false;
      });
    } catch (error: unknown) {
      if (!isCurrentProject(projectId)) {
        return;
      }
      const feedback = repositoryFormFeedback(error, t);
      if (feedback?.kind === 'field') {
        editFieldErrors.value = { ...feedback.errors };
      } else if (feedback?.kind === 'form') {
        editFormError.value = feedback.message;
      } else {
        editFormError.value = error instanceof Error ? error.message : t('repository.updateFailed');
      }
    }
  }

  async function handleDeleteOk() {
    const repository = pendingDelete.value;
    if (operating.value || !repository) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      deleteSubmitError.value = t('repository.selectProjectFirst');
      return;
    }
    deleteSubmitError.value = '';
    try {
      await executeOp(async () => {
        await repositoryApi.delete(projectId, repository.id);
        if (!isCurrentProject(projectId)) {
          return;
        }
        toast.success(t('repository.deleteSuccess'));
        showDeleteDialog.value = false;
        pendingDelete.value = undefined;
        if (repositories.value.length === 1 && pagination.current > 1) {
          pagination.current -= 1;
        }
        await fetchRepositories();
      });
    } catch (error: unknown) {
      if (!isCurrentProject(projectId)) {
        return;
      }
      deleteSubmitError.value =
        error instanceof Error ? error.message : t('repository.deleteFailed');
    }
  }

  watch(
    () => projectStore.activeProjectId,
    () => {
      fetchRequestSeq += 1;
      showCreateModal.value = false;
      showEditModal.value = false;
      showDeleteDialog.value = false;
      editingRepository.value = undefined;
      pendingDelete.value = undefined;
      createFieldErrors.value = {};
      createFormError.value = '';
      editFieldErrors.value = {};
      editFormError.value = '';
      deleteSubmitError.value = '';
      repositories.value = [];
      searchText.value = '';
      appliedSearch.value = '';
      pagination.current = 1;
      pagination.total = 0;
      void fetchRepositories();
    },
    { immediate: true }
  );
</script>
