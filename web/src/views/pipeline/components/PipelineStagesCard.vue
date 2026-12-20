<template>
  <DetailInfoCard :title="t('pipeline.sections.stages')">
    <template #actions>
      <button
        v-if="hasOutdatedStages"
        type="button"
        class="app-button-warning"
        :disabled="operating"
        @click="emit('update-outdated')"
      >
        <RefreshCw class="size-4" :class="updatingStages ? 'animate-spin' : ''" />
        {{
          updatingStages
            ? t('pipeline.actions.updatingStages', {
                done: updatedStageCount,
                total: stagesToUpdateCount,
              })
            : t('pipeline.actions.update')
        }}
      </button>
      <button
        type="button"
        class="app-button-primary"
        :disabled="operating"
        @click="emit('add-stage')"
      >
        <Plus class="size-4" />
        {{ t('pipeline.actions.importStage') }}
      </button>
    </template>
    <StageViewTabs
      v-if="stages.length > 0"
      :model-value="stagesView"
      @update:model-value="emit('update:stages-view', $event)"
    />
    <AppEmptyState v-if="stages.length === 0" size="compact" />
    <div v-else-if="stagesView === 'list'" class="overflow-x-auto">
      <table class="app-data-table min-w-[920px]">
        <thead>
          <tr>
            <th>#</th>
            <th>{{ t('common.name') }}</th>
            <th>{{ t('pipeline.fields.image') }}</th>
            <th>{{ t('pipeline.fields.version') }}</th>
            <th>{{ t('pipeline.fields.dependencies') }}</th>
            <th v-if="hasApplicationBinding">{{ t('pipeline.fields.componentMapping') }}</th>
            <th class="w-32">{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="stage in stages" :key="stage.id">
            <td>{{ stage.sort_order }}</td>
            <td>
              <router-link
                :to="
                  projectId
                    ? projectPath(projectId, `/pipeline-stage/${stage.source_template_stage_id}`)
                    : '/projects'
                "
                class="app-link"
              >
                {{ stage.name }}
              </router-link>
            </td>
            <td class="text-foreground">
              <AppTruncatedText :text="stage.image" class="max-w-xs" />
            </td>
            <td>
              <div class="flex items-center gap-2">
                <span>v{{ stage.source_template_stage_version }}</span>
                <AppBadge v-if="isStageOutdated(stage)" variant="pill" tone="warning">
                  v{{ stage.latest_template_stage_version }}
                </AppBadge>
              </div>
            </td>
            <td>
              <div class="flex flex-wrap gap-1">
                <AppBadge v-for="dependency in stage.depends_on" :key="dependency">
                  {{ stageName(dependency) }}
                </AppBadge>
              </div>
            </td>
            <td v-if="hasApplicationBinding">
              <div class="flex flex-wrap gap-1">
                <AppBadge
                  v-for="artifact in mappedArtifacts(stage)"
                  :key="artifact.name"
                  variant="pill"
                >
                  {{ artifact.component_name }}
                </AppBadge>
              </div>
            </td>
            <td class="app-table-actions">
              <div class="flex items-center gap-3">
                <button
                  type="button"
                  class="app-link"
                  :disabled="operating"
                  @click="emit('edit-stage', stage)"
                >
                  {{ t('common.edit') }}
                </button>
                <button
                  type="button"
                  class="app-link-danger"
                  :disabled="operating"
                  @click="emit('remove-stage', stage)"
                >
                  {{ t('common.delete') }}
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-else class="p-6">
      <div class="h-[500px]">
        <StageDAGView :stages="stages" :animated="true" />
      </div>
    </div>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { Plus, RefreshCw } from '@lucide/vue';
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import StageDAGView from '@/components/pipeline/StageDAGView.vue';
  import StageViewTabs from '@/components/pipeline/StageViewTabs.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import type { PipelineStageNodeResp } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
  import { projectPath } from '@/router/projectScope';

  const props = defineProps<{
    projectId: string | null;
    stages: PipelineStageNodeResp[];
    hasApplicationBinding: boolean;
    stagesView: 'list' | 'dag';
    operating: boolean;
    updatingStages: boolean;
    updatedStageCount: number;
    stagesToUpdateCount: number;
  }>();

  const emit = defineEmits<{
    'update:stages-view': [view: 'list' | 'dag'];
    'update-outdated': [];
    'add-stage': [];
    'edit-stage': [stage: PipelineStageNodeResp];
    'remove-stage': [stage: PipelineStageNodeResp];
  }>();

  const { t } = useI18n();

  const hasOutdatedStages = computed(() => props.stages.some(isStageOutdated));

  function stageName(id: string) {
    return props.stages.find((stage) => stage.id === id)?.name || id;
  }

  function isStageOutdated(stage: PipelineStageNodeResp) {
    return (
      stage.latest_template_stage_version !== undefined && stage.latest_template_stage_version > 0
    );
  }

  function mappedArtifacts(stage: PipelineStageNodeResp) {
    return stage.artifacts.filter((artifact) => artifact.component_name);
  }
</script>
