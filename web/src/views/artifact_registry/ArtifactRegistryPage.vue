<template>
  <div class="space-y-6">
    <div class="app-toolbar-simple" aria-label="制品仓库工具栏">
      <SearchControl
        v-model="searchText"
        placeholder="搜索制品仓库"
        :disabled="!projectId"
        :loading="listLoading"
        @search="search"
      />
      <button
        type="button"
        class="app-button-primary px-5"
        :disabled="!projectId"
        @click="openEditor()"
      >
        <Plus class="size-4" aria-hidden="true" />
        创建
      </button>
    </div>

    <div class="app-list-surface">
      <AppEmptyState v-if="!projectId" message="请先选择项目" />
      <AppLoadingState v-else-if="listLoading" />
      <p v-else-if="listError" class="py-16 text-center text-sm text-destructive" role="alert">
        {{ listError }}
      </p>
      <AppEmptyState v-else-if="registries.length === 0" message="没有匹配的制品仓库" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table min-w-[720px]">
          <thead>
            <tr>
              <th>名称</th>
              <th>Registry 主机</th>
              <th>默认命名空间</th>
              <th>推送凭据</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="registry in registries" :key="registry.id">
              <td>
                <router-link :to="`/artifact-registry/${registry.id}`" class="app-link">
                  {{ registry.name }}
                </router-link>
              </td>
              <td>{{ registry.host }}</td>
              <td>{{ registry.namespace || '无' }}</td>
              <td>{{ registry.credential_name }}</td>
              <td class="app-table-actions whitespace-nowrap">
                <button type="button" class="app-link mr-3" @click="openEditor(registry)">
                  编辑
                </button>
                <button type="button" class="app-link-danger" @click="openDelete(registry)">
                  删除
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <ListPagination
        v-if="!listLoading && !listError"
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

  <AppDialog :open="!!pendingDelete" title="删除制品仓库" @update:open="closeDelete">
    <p v-if="pendingDelete" class="break-words text-sm">
      确定删除「{{ pendingDelete.name }}」？外部镜像和凭据不会被删除。
    </p>
    <p v-if="deleteError" class="app-field-error" role="alert">{{ deleteError }}</p>
    <template #footer>
      <AppDialogActions
        :busy="deleting"
        variant="destructive"
        confirm-label="删除"
        @cancel="closeDelete"
        @confirm="deleteRegistry"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { Plus } from '@lucide/vue';
  import { computed, reactive, ref, watch } from 'vue';
  import { useRouter } from 'vue-router';
  import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
  import { useProjectStore } from '@/stores/project';
  import ArtifactRegistryEditorDialog from './ArtifactRegistryEditorDialog.vue';

  const router = useRouter();
  const projectStore = useProjectStore();
  const projectId = computed(() => projectStore.activeProjectId);
  const toast = useToast();

  const registries = ref<ArtifactRegistryResp[]>([]);
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const totalPages = computed(() => Math.ceil(pagination.total / pagination.pageSize));
  const searchText = ref('');
  const listLoading = ref(false);
  const listError = ref('');
  const editorOpen = ref(false);
  const editingRegistry = ref<ArtifactRegistryResp>();
  const pendingDelete = ref<ArtifactRegistryResp>();
  const deleting = ref(false);
  const deleteError = ref('');

  async function loadRegistries() {
    const currentProject = projectId.value;
    if (!currentProject) {
      return;
    }
    listLoading.value = true;
    listError.value = '';
    try {
      const result = await artifactRegistryApi.list(currentProject, {
        page: pagination.current,
        per_page: pagination.pageSize,
        search: searchText.value.trim(),
      });
      if (projectId.value !== currentProject) {
        return;
      }
      registries.value = result.items;
      pagination.total = result.total;
    } catch (error) {
      if (projectId.value === currentProject) {
        listError.value = error instanceof Error ? error.message : '获取制品仓库失败';
      }
    } finally {
      if (projectId.value === currentProject) {
        listLoading.value = false;
      }
    }
  }

  function search() {
    pagination.current = 1;
    void loadRegistries();
  }

  function goPage(page: number) {
    pagination.current = page;
    void loadRegistries();
  }

  function changePageSize(pageSize: number) {
    pagination.pageSize = pageSize;
    search();
  }

  function openEditor(registry?: ArtifactRegistryResp) {
    if (!projectId.value) {
      return;
    }
    editingRegistry.value = registry;
    editorOpen.value = true;
  }

  async function handleSaved(saved: ArtifactRegistryResp, isEdit: boolean) {
    if (!isEdit) {
      await router.push(`/artifact-registry/${saved.id}`);
      return;
    }
    void loadRegistries();
  }

  function openDelete(registry: ArtifactRegistryResp) {
    pendingDelete.value = registry;
    deleteError.value = '';
  }

  function closeDelete() {
    if (!deleting.value) {
      pendingDelete.value = undefined;
    }
  }

  async function deleteRegistry() {
    const currentProject = projectId.value;
    const registry = pendingDelete.value;
    if (!currentProject || !registry || deleting.value) {
      return;
    }
    deleting.value = true;
    deleteError.value = '';
    try {
      await artifactRegistryApi.delete(currentProject, registry.id);
      if (pendingDelete.value !== registry) {
        return;
      }
      pendingDelete.value = undefined;
      toast.success('已删除制品仓库');
      if (registries.value.length === 1 && pagination.current > 1) {
        pagination.current -= 1;
      }
      void loadRegistries();
    } catch (error) {
      if (pendingDelete.value === registry) {
        deleteError.value = error instanceof Error ? error.message : '删除制品仓库失败';
      }
    } finally {
      deleting.value = false;
    }
  }

  watch(
    projectId,
    () => {
      editorOpen.value = false;
      editingRegistry.value = undefined;
      pendingDelete.value = undefined;
      searchText.value = '';
      registries.value = [];
      pagination.total = 0;
      search();
    },
    { immediate: true }
  );
</script>
