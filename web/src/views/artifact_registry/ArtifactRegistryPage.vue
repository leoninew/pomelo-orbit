<template>
  <div class="space-y-6">
    <div class="app-toolbar-simple" role="toolbar" :aria-label="t('artifactRegistry.toolbar')">
      <SearchControl
        v-model="searchText"
        :placeholder="t('artifactRegistry.searchPlaceholder')"
        :disabled="!projectId || deleting"
        :loading="listLoading"
        @search="search"
      />
      <button
        type="button"
        class="app-button-primary"
        :disabled="!projectId || deleting"
        @click="openEditor()"
      >
        <Plus class="size-4" aria-hidden="true" />
        {{ t('common.create') }}
      </button>
    </div>

    <div class="app-list-surface">
      <AppEmptyState v-if="!projectId" :message="t('artifactRegistry.selectProjectFirst')" />
      <AppLoadingState v-else-if="listLoading" />
      <div v-else-if="listError" class="flex flex-col items-center gap-3 py-16 text-center">
        <p class="text-sm text-destructive" role="alert">{{ listError }}</p>
        <button type="button" class="app-button" :disabled="listLoading" @click="loadRegistries">
          {{ t('common.retry') }}
        </button>
      </div>
      <AppEmptyState v-else-if="registries.length === 0" :message="t('artifactRegistry.empty')" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table table-fixed min-w-[920px]">
          <colgroup>
            <col class="w-[20%]" />
            <col class="w-[22%]" />
            <col class="w-[16%]" />
            <col class="w-[15%]" />
            <col class="w-[15%]" />
            <col class="w-[12%]" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('artifactRegistry.fields.name') }}</th>
              <th>{{ t('artifactRegistry.fields.host') }}</th>
              <th>{{ t('artifactRegistry.fields.namespace') }}</th>
              <th>{{ t('artifactRegistry.fields.pushCredential') }}</th>
              <th>{{ t('artifactRegistry.fields.pullCredential') }}</th>
              <th>{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="registry in registries" :key="registry.id">
              <td class="overflow-hidden">
                <AppTruncatedText :text="registry.name" as-child>
                  <router-link
                    :to="
                      projectId
                        ? projectPath(projectId, `/artifact-registry/${registry.id}`)
                        : '/projects'
                    "
                    class="app-link"
                  >
                    {{ registry.name }}
                  </router-link>
                </AppTruncatedText>
              </td>
              <td class="overflow-hidden">
                <AppTruncatedText :text="registry.host" />
              </td>
              <td class="overflow-hidden">
                <AppTruncatedText :text="registry.namespace || t('artifactRegistry.none')" />
              </td>
              <td class="overflow-hidden">
                <AppTruncatedText
                  :text="
                    registry.push_credential_name ||
                    registry.push_credential_id ||
                    t('artifactRegistry.unconfigured')
                  "
                />
              </td>
              <td class="overflow-hidden">
                <AppTruncatedText
                  :text="
                    registry.pull_credential_name ||
                    registry.pull_credential_id ||
                    t('artifactRegistry.unconfigured')
                  "
                />
              </td>
              <td class="app-table-actions whitespace-nowrap">
                <button
                  type="button"
                  class="app-link mr-3"
                  :disabled="deleting"
                  @click="openEditor(registry)"
                >
                  {{ t('common.edit') }}
                </button>
                <button
                  type="button"
                  class="app-link-danger"
                  :disabled="deleting"
                  @click="openDelete(registry)"
                >
                  {{ t('common.delete') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <ListPagination
        v-if="!listLoading && !listError && Boolean(projectId) && registries.length > 0"
        :current="pagination.current"
        :page-size="pagination.pageSize"
        :total="pagination.total"
        :total-pages="totalPages"
        @change-page="goPage"
        @change-page-size="changePageSize"
      />
    </div>
  </div>

  <ArtifactRegistryEditorDialog
    v-model:open="editorOpen"
    :project-id="projectId"
    :registry="editingRegistry"
    @saved="handleSaved"
  />

  <ArtifactRegistryDeleteDialog
    :open="Boolean(pendingDelete)"
    :registry-name="pendingDelete?.name"
    :busy="deleting"
    :submit-error="deleteError"
    @update:open="handleDeleteDialogOpenChange"
    @confirm="deleteRegistry"
  />
</template>

<script setup lang="ts">
  import { Plus } from '@lucide/vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import ArtifactRegistryDeleteDialog from './ArtifactRegistryDeleteDialog.vue';
  import ArtifactRegistryEditorDialog from './ArtifactRegistryEditorDialog.vue';
  import { isAbortError } from '@/utils/api-error';

  const { t } = useI18n();
  const router = useRouter();
  const projectStore = useProjectStore();
  const projectId = computed(() => projectStore.activeProjectId);
  const toast = useToast();

  const registries = ref<ArtifactRegistryResp[]>([]);
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const totalPages = computed(() => Math.max(1, Math.ceil(pagination.total / pagination.pageSize)));
  const searchText = ref('');
  const appliedSearch = ref('');
  const listLoading = ref(false);
  const listError = ref('');
  const editorOpen = ref(false);
  const editingRegistry = ref<ArtifactRegistryResp>();
  const pendingDelete = ref<ArtifactRegistryResp>();
  const deleting = ref(false);
  const deleteError = ref('');

  let active = true;
  let listSeq = 0;
  let deleteSeq = 0;
  let listAbort: AbortController | undefined;
  let deleteAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    listSeq += 1;
    deleteSeq += 1;
    listAbort?.abort();
    deleteAbort?.abort();
  });

  async function loadRegistries() {
    const currentProject = projectId.value;
    const seq = ++listSeq;
    listAbort?.abort();
    listAbort = undefined;
    if (!currentProject) {
      registries.value = [];
      pagination.total = 0;
      listLoading.value = false;
      listError.value = '';
      return;
    }
    const controller = new AbortController();
    listAbort = controller;
    listLoading.value = true;
    listError.value = '';
    try {
      const result = await artifactRegistryApi.list(
        currentProject,
        {
          page: pagination.current,
          per_page: pagination.pageSize,
          search: appliedSearch.value || undefined,
        },
        controller.signal
      );
      if (!active || seq !== listSeq || projectId.value !== currentProject) {
        return;
      }
      registries.value = result.items;
      pagination.total = result.total;
    } catch (error) {
      if (!active || seq !== listSeq || projectId.value !== currentProject || isAbortError(error)) {
        return;
      }
      listError.value = error instanceof Error ? error.message : t('artifactRegistry.loadFailed');
    } finally {
      if (listAbort === controller) {
        listAbort = undefined;
      }
      if (active && seq === listSeq) {
        listLoading.value = false;
      }
    }
  }

  function search() {
    appliedSearch.value = searchText.value.trim();
    pagination.current = 1;
    void loadRegistries();
  }

  function goPage(page: number) {
    if (page < 1 || page > totalPages.value || page === pagination.current) {
      return;
    }
    pagination.current = page;
    void loadRegistries();
  }

  function changePageSize(pageSize: number) {
    if (pageSize === pagination.pageSize) {
      return;
    }
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void loadRegistries();
  }

  function openEditor(registry?: ArtifactRegistryResp) {
    if (!projectId.value || deleting.value) {
      return;
    }
    editingRegistry.value = registry;
    editorOpen.value = true;
  }

  async function handleSaved(saved: ArtifactRegistryResp, isEdit: boolean) {
    if (!active) {
      return;
    }
    if (!isEdit) {
      await router.push(
        projectId.value
          ? projectPath(projectId.value, `/artifact-registry/${saved.id}`)
          : '/projects'
      );
      return;
    }
    if (!appliedSearch.value) {
      const exists = registries.value.some((item) => item.id === saved.id);
      if (exists) {
        registries.value = registries.value.map((item) => (item.id === saved.id ? saved : item));
        return;
      }
    }
    void loadRegistries();
  }

  function openDelete(registry: ArtifactRegistryResp) {
    if (deleting.value) {
      return;
    }
    pendingDelete.value = registry;
    deleteError.value = '';
  }

  function handleDeleteDialogOpenChange(nextOpen: boolean) {
    if (!nextOpen && !deleting.value) {
      pendingDelete.value = undefined;
      deleteError.value = '';
    }
  }

  async function deleteRegistry() {
    const currentProject = projectId.value;
    const registry = pendingDelete.value;
    if (!currentProject || !registry || deleting.value) {
      return;
    }
    const seq = ++deleteSeq;
    deleteAbort?.abort();
    const controller = new AbortController();
    deleteAbort = controller;
    deleting.value = true;
    deleteError.value = '';
    try {
      await artifactRegistryApi.delete(currentProject, registry.id, controller.signal);
      if (
        !active ||
        seq !== deleteSeq ||
        projectId.value !== currentProject ||
        pendingDelete.value?.id !== registry.id
      ) {
        return;
      }
      pendingDelete.value = undefined;
      deleteError.value = '';
      toast.success(t('artifactRegistry.deleted'));
      if (registries.value.length === 1 && pagination.current > 1) {
        pagination.current -= 1;
      }
      void loadRegistries();
    } catch (error) {
      if (
        active &&
        seq === deleteSeq &&
        projectId.value === currentProject &&
        pendingDelete.value?.id === registry.id &&
        !isAbortError(error)
      ) {
        deleteError.value =
          error instanceof Error ? error.message : t('artifactRegistry.deleteFailed');
      }
    } finally {
      if (deleteAbort === controller) {
        deleteAbort = undefined;
      }
      if (active && seq === deleteSeq) {
        deleting.value = false;
      }
    }
  }

  watch(
    projectId,
    () => {
      deleteSeq += 1;
      deleteAbort?.abort();
      deleteAbort = undefined;
      deleting.value = false;
      editorOpen.value = false;
      editingRegistry.value = undefined;
      pendingDelete.value = undefined;
      deleteError.value = '';
      searchText.value = '';
      appliedSearch.value = '';
      registries.value = [];
      listError.value = '';
      pagination.current = 1;
      pagination.total = 0;
      void loadRegistries();
    },
    { immediate: true }
  );
</script>
