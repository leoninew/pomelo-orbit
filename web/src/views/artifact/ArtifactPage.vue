<template>
  <div class="space-y-6">
    <div class="app-toolbar-scroll" :aria-label="t('artifact.toolbar')">
      <div class="app-toolbar-row">
        <ArtifactRegistrySelect
          :model-value="query.artifact_registry_id"
          :project-id="projectStore.activeProjectId"
          :disabled="!projectStore.activeProjectId"
          :placeholder="t('artifact.filterRegistry')"
          width-class="app-toolbar-select"
          @update:model-value="handleRegistryChange"
        />

        <RepositorySelect
          :model-value="query.repository_id"
          :project-id="projectStore.activeProjectId"
          :placeholder="t('artifact.filterRepository')"
          width-class="app-toolbar-select"
          @update:model-value="handleRepositoryChange"
        />

        <SearchControl
          v-model="query.search"
          :placeholder="t('artifact.searchPlaceholder')"
          :disabled="!projectStore.activeProjectId"
          :loading="listLoading"
          class="shrink-0"
          @search="handleSearch"
        />
      </div>
    </div>

    <div class="app-list-surface">
      <AppEmptyState
        v-if="!projectStore.activeProjectId"
        :message="t('artifact.selectProjectFirst')"
      />
      <AppLoadingState v-else-if="listLoading" />
      <div v-else-if="listError" class="py-16 text-center text-destructive" role="alert">
        <p class="text-sm">{{ listError }}</p>
      </div>
      <AppEmptyState v-else-if="artifacts.length === 0" :message="t('artifact.empty')" />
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
              <th>{{ t('artifact.fields.storage') }}</th>
              <th>{{ t('artifact.fields.imageRef') }}</th>
              <th>{{ t('artifact.fields.sourcePipelineRun') }}</th>
              <th>{{ t('artifact.fields.generatedVersion') }}</th>
              <th>{{ t('artifact.fields.createdAt') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="artifact in artifacts" :key="artifact.id">
              <td class="break-all">
                <router-link
                  :to="
                    projectStore.activeProjectId
                      ? {
                          path: projectPath(
                            projectStore.activeProjectId,
                            `/artifact/${artifact.id}`
                          ),
                          query:
                            artifact.project_id !== projectStore.activeProjectId
                              ? { scope: 'shared' }
                              : undefined,
                        }
                      : '/projects'
                  "
                  class="app-link"
                >
                  {{ artifact.id }}
                </router-link>
              </td>
              <td class="overflow-hidden">
                <ArtifactStorageDisplay
                  :project-id="projectStore.activeProjectId ?? ''"
                  :artifact="artifact"
                  truncate
                />
              </td>
              <td class="overflow-hidden text-foreground">
                <AppTruncatedText :text="artifact.image_ref" />
              </td>
              <td class="overflow-hidden">
                <ArtifactPipelineRunLink
                  v-if="artifact.project_id === projectStore.activeProjectId"
                  :project-id="projectStore.activeProjectId ?? ''"
                  :pipeline-run-id="artifact.pipeline_run_id"
                  :pipeline-run-exists="artifact.pipeline_run_exists"
                  truncate
                />
                <AppTruncatedText
                  v-else-if="artifact.pipeline_run_id"
                  :text="artifact.pipeline_run_id"
                  class="text-muted-foreground"
                />
                <span v-else class="text-muted-foreground">-</span>
              </td>
              <td class="overflow-hidden">
                <AppTruncatedText
                  v-if="
                    artifact.project_id === projectStore.activeProjectId &&
                    artifact.generated_version_id &&
                    artifact.generated_version_label
                  "
                  :text="artifact.generated_version_label"
                  as-child
                >
                  <router-link
                    :to="
                      projectStore.activeProjectId
                        ? projectPath(
                            projectStore.activeProjectId,
                            `/version/${artifact.generated_version_id}`
                          )
                        : '/projects'
                    "
                    class="app-link"
                  >
                    {{ artifact.generated_version_label }}
                  </router-link>
                </AppTruncatedText>
                <AppTruncatedText
                  v-else-if="artifact.generated_version_label"
                  :text="artifact.generated_version_label"
                  class="text-muted-foreground"
                />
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
  import { useI18n } from 'vue-i18n';
  import { artifactApi } from '@/api/artifact/artifact';
  import ArtifactPipelineRunLink from '@/components/artifact/ArtifactPipelineRunLink.vue';
  import ArtifactStorageDisplay from '@/components/artifact/ArtifactStorageDisplay.vue';
  import ArtifactRegistrySelect from '@/components/artifact_registry/ArtifactRegistrySelect.vue';
  import RepositorySelect from '@/components/repository/RepositorySelect.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import {
    applyRegistryFilter,
    createDefaultArtifactFilter,
    toArtifactListFilterParams,
  } from './artifactFilter';

  const { t } = useI18n();
  const projectStore = useProjectStore();
  const artifacts = ref<ArtifactResp[]>([]);
  const listLoading = ref(false);
  const listError = ref('');
  const pagination = reactive({ current: 1, pageSize: 10, total: 0 });
  const totalPages = computed(() => Math.ceil(pagination.total / pagination.pageSize));
  const query = reactive(createDefaultArtifactFilter());
  let requestId = 0;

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
      listError.value = err instanceof Error ? err.message : t('artifact.loadListFailed');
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
