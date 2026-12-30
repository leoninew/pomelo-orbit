<template>
  <DetailInfoCard :title="t('artifactRegistry.artifactsTitle')">
    <template #actions>
      <SearchControl
        :model-value="search"
        :placeholder="t('artifactRegistry.artifactSearchPlaceholder')"
        :disabled="!activeProjectId || !hasRegistry || detailLoading"
        :loading="artifactsLoading"
        class="shrink-0"
        @update:model-value="emit('update:search', $event)"
        @search="emit('search')"
      />
    </template>

    <AppEmptyState
      v-if="!activeProjectId"
      :message="t('artifactRegistry.selectProjectFirst')"
      size="compact"
    />
    <AppLoadingState v-else-if="detailLoading" size="compact" />
    <AppEmptyState
      v-else-if="detailError || !hasRegistry"
      :message="t('artifactRegistry.artifactsEmpty')"
      size="compact"
    />
    <AppLoadingState v-else-if="artifactsLoading" size="compact" />
    <div v-else-if="artifactsError" class="flex flex-col items-center gap-3 py-12 text-center">
      <p class="text-sm text-destructive" role="alert">{{ artifactsError }}</p>
      <button type="button" class="app-button" :disabled="artifactsLoading" @click="emit('retry')">
        {{ t('common.retry') }}
      </button>
    </div>
    <AppEmptyState
      v-else-if="artifacts.length === 0"
      :message="t('artifactRegistry.artifactsEmpty')"
      size="compact"
    />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table table-fixed min-w-[1160px]">
        <colgroup>
          <col class="w-[23%]" />
          <col class="w-[30%]" />
          <col class="w-[21%]" />
          <col class="w-[13%]" />
          <col class="w-[13%]" />
        </colgroup>
        <thead>
          <tr>
            <th>{{ t('artifactRegistry.fields.id') }}</th>
            <th>{{ t('artifactRegistry.fields.imageRef') }}</th>
            <th>{{ t('artifactRegistry.fields.pipelineRun') }}</th>
            <th>{{ t('artifactRegistry.fields.generatedVersion') }}</th>
            <th>{{ t('common.createdAt') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="artifact in artifacts" :key="artifact.id">
            <td class="break-all">
              <router-link
                :to="
                  activeProjectId
                    ? {
                        path: projectPath(
                          activeProjectId,
                          `/artifact/${encodeURIComponent(artifact.id)}`
                        ),
                        query:
                          artifact.project_id !== activeProjectId ? { scope: 'shared' } : undefined,
                      }
                    : '/projects'
                "
                class="app-link"
              >
                {{ artifact.id }}
              </router-link>
            </td>
            <td class="overflow-hidden text-foreground">
              <AppTruncatedText :text="artifact.image_ref" />
            </td>
            <td class="overflow-hidden">
              <ArtifactPipelineRunLink
                v-if="artifact.project_id === activeProjectId"
                :project-id="activeProjectId ?? ''"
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
                  artifact.project_id === activeProjectId &&
                  artifact.generated_version_id &&
                  artifact.generated_version_label
                "
                :text="artifact.generated_version_label"
                as-child
              >
                <router-link
                  :to="
                    activeProjectId
                      ? projectPath(
                          activeProjectId,
                          `/version/${encodeURIComponent(artifact.generated_version_id)}`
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
      v-if="
        !detailLoading &&
        !detailError &&
        Boolean(activeProjectId) &&
        hasRegistry &&
        !artifactsLoading &&
        !artifactsError &&
        artifacts.length > 0
      "
      :current="pagination.current"
      :page-size="pagination.pageSize"
      :total="pagination.total"
      :total-pages="totalPages"
      @change-page="emit('change-page', $event)"
      @change-page-size="emit('change-page-size', $event)"
    />
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import ArtifactPipelineRunLink from '@/components/artifact/ArtifactPipelineRunLink.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
  import { projectPath } from '@/router/projectScope';

  defineProps<{
    activeProjectId: string | null;
    hasRegistry: boolean;
    detailLoading: boolean;
    detailError: string;
    search: string;
    artifacts: ArtifactResp[];
    artifactsLoading: boolean;
    artifactsError: string;
    pagination: { current: number; pageSize: number; total: number };
    totalPages: number;
  }>();

  const emit = defineEmits<{
    'update:search': [value: string];
    search: [];
    retry: [];
    'change-page': [page: number];
    'change-page-size': [pageSize: number];
  }>();

  const { t } = useI18n();
</script>
