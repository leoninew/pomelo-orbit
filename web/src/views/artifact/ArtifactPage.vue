<template>
  <div class="space-y-6">
    <div class="app-toolbar-scroll" aria-label="制品工具栏">
      <div class="app-toolbar-row">
        <SelectControl
          :model-value="query.storage_type"
          :options="ARTIFACT_STORAGE_TYPE_OPTIONS"
          aria-label="筛选存储类型"
          placeholder="筛选存储类型"
          :disabled="!projectStore.activeProjectId"
          width-class="w-40 shrink-0"
          @update:model-value="handleStorageTypeChange"
        />

        <ArtifactRegistrySelect
          :model-value="query.artifact_registry_id"
          :project-id="projectStore.activeProjectId"
          :disabled="!projectStore.activeProjectId || isRegistryFilterDisabled(query.storage_type)"
          placeholder="筛选制品仓库"
          width-class="app-toolbar-select"
          @update:model-value="handleRegistryChange"
        />

        <RepositorySelect
          :model-value="query.repository_id"
          :project-id="projectStore.activeProjectId"
          placeholder="筛选代码仓库"
          width-class="app-toolbar-select"
          @update:model-value="handleRepositoryChange"
        />

        <SearchControl
          v-model="query.search"
          placeholder="搜索镜像名/Tag/地址/仓库"
          :disabled="!projectStore.activeProjectId"
          :loading="listLoading"
          class="shrink-0"
          @search="handleSearch"
        />
      </div>
    </div>

    <div class="app-list-surface">
      <AppEmptyState v-if="!projectStore.activeProjectId" message="请先选择项目" />
      <AppLoadingState v-else-if="listLoading" />
      <div v-else-if="listError" class="py-16 text-center text-destructive" role="alert">
        <p class="text-sm">{{ listError }}</p>
      </div>
      <AppEmptyState v-else-if="artifacts.length === 0" message="暂无镜像制品记录" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table table-fixed min-w-[1200px]">
          <colgroup>
            <col class="w-[21%]" />
            <col class="w-[13%]" />
            <col class="w-[24%]" />
            <col class="w-[19%]" />
            <col class="w-[11%]" />
            <col class="w-[12%]" />
          </colgroup>
          <thead>
            <tr>
              <th>ID</th>
              <th>存储位置</th>
              <th>镜像地址</th>
              <th>来源流水线记录</th>
              <th>生成版本</th>
              <th>创建时间</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="{ artifact, storage } in artifactRows" :key="artifact.id">
              <td class="break-all">
                <router-link :to="`/artifact/${artifact.id}`" class="app-link">
                  {{ artifact.id }}
                </router-link>
              </td>
              <td class="overflow-hidden">
                <AppBadge v-if="storage.kind === 'local'">本地镜像</AppBadge>
                <AppTruncatedText
                  v-else-if="storage.kind === 'registry'"
                  :text="storage.registryName"
                  as-child
                >
                  <router-link :to="`/artifact-registry/${storage.registryId}`" class="app-link">
                    {{ storage.registryName }}
                  </router-link>
                </AppTruncatedText>
                <div v-else class="flex min-w-0 items-center gap-1.5">
                  <AppTruncatedText
                    :text="storage.registryName"
                    class="min-w-0 text-muted-foreground"
                  />
                  <AppBadge class="shrink-0">已删除</AppBadge>
                </div>
              </td>
              <td class="overflow-hidden text-foreground">
                <AppTruncatedText :text="artifact.image_ref" />
              </td>
              <td class="overflow-hidden">
                <AppTruncatedText
                  v-if="artifact.pipeline_run_exists"
                  :text="artifact.pipeline_run_id"
                  as-child
                >
                  <router-link :to="`/pipeline-run/${artifact.pipeline_run_id}`" class="app-link">
                    {{ artifact.pipeline_run_id }}
                  </router-link>
                </AppTruncatedText>
                <div v-else class="flex min-w-0 items-center gap-1.5">
                  <AppTruncatedText
                    :text="artifact.pipeline_run_id"
                    class="min-w-0 text-muted-foreground"
                  />
                  <AppBadge class="shrink-0">已删除</AppBadge>
                </div>
              </td>
              <td class="overflow-hidden">
                <AppTruncatedText
                  v-if="artifact.generated_version_id && artifact.generated_version_label"
                  :text="artifact.generated_version_label"
                  as-child
                >
                  <router-link :to="`/version/${artifact.generated_version_id}`" class="app-link">
                    {{ artifact.generated_version_label }}
                  </router-link>
                </AppTruncatedText>
                <span v-else class="text-muted-foreground">-</span>
              </td>
              <td class="text-foreground">
                <AppTableTime :time="artifact.created_at" />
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
        @change-page-size="handlePageSizeChange"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';
  import { artifactApi } from '@/api/artifact/artifact';
  import ArtifactRegistrySelect from '@/components/artifact_registry/ArtifactRegistrySelect.vue';
  import RepositorySelect from '@/components/repository/RepositorySelect.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import SelectControl, { type SelectOptionValue } from '@/components/ui/SelectControl.vue';
  import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
  import { useProjectStore } from '@/stores/project';
  import {
    ARTIFACT_STORAGE_TYPE_OPTIONS,
    applyRegistryFilter,
    applyStorageTypeFilter,
    createDefaultArtifactFilter,
    isRegistryFilterDisabled,
    resolveArtifactStorageDisplay,
    toArtifactListFilterParams,
    type ArtifactStorageFilter,
  } from './artifactFilter';

  const projectStore = useProjectStore();
  const artifacts = ref<ArtifactResp[]>([]);
  const artifactRows = computed(() =>
    artifacts.value.map((artifact) => ({
      artifact,
      storage: resolveArtifactStorageDisplay(artifact),
    }))
  );
  const listLoading = ref(false);
  const listError = ref('');
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const totalPages = computed(() => Math.ceil(pagination.total / pagination.pageSize));
  const query = reactive(createDefaultArtifactFilter());
  let requestId = 0;

  function handleStorageTypeChange(value: SelectOptionValue) {
    const nextValue = String(value) as ArtifactStorageFilter;
    if (query.storage_type === nextValue) {
      return;
    }
    Object.assign(query, applyStorageTypeFilter(query, nextValue));
    handleSearch();
  }

  function handleRegistryChange(value: string) {
    if (query.artifact_registry_id === value) {
      return;
    }
    Object.assign(query, applyRegistryFilter(query, value));
    handleSearch();
  }

  function handleRepositoryChange(value: string) {
    if (query.repository_id === value) {
      return;
    }
    query.repository_id = value;
    handleSearch();
  }

  function handleSearch() {
    pagination.current = 1;
    void fetchArtifacts();
  }

  async function fetchArtifacts() {
    const projectId = projectStore.activeProjectId;
    const currentRequestId = ++requestId;
    if (!projectId) {
      artifacts.value = [];
      pagination.total = 0;
      listLoading.value = false;
      listError.value = '';
      return;
    }
    listLoading.value = true;
    listError.value = '';
    try {
      const resp = await artifactApi.list(projectId, {
        page: pagination.current,
        per_page: pagination.pageSize,
        ...toArtifactListFilterParams(query),
      });
      if (currentRequestId !== requestId || projectStore.activeProjectId !== projectId) {
        return;
      }
      artifacts.value = resp.items;
      pagination.total = resp.total;
    } catch (err: unknown) {
      if (currentRequestId !== requestId || projectStore.activeProjectId !== projectId) {
        return;
      }
      listError.value = err instanceof Error ? err.message : '获取制品列表失败';
    } finally {
      if (currentRequestId === requestId) {
        listLoading.value = false;
      }
    }
  }

  function goPage(page: number) {
    pagination.current = page;
    void fetchArtifacts();
  }

  function handlePageSizeChange(pageSize: number) {
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchArtifacts();
  }

  watch(
    () => projectStore.activeProjectId,
    () => {
      Object.assign(query, createDefaultArtifactFilter());
      artifacts.value = [];
      listError.value = '';
      pagination.current = 1;
      pagination.total = 0;
      void fetchArtifacts();
    },
    { immediate: true }
  );
</script>
