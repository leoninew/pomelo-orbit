<template>
  <DetailInfoCard :title="t('pipelineRun.stageOrchestration')" actions-class="flex-nowrap">
    <template #actions>
      <SearchControl
        v-model="searchText"
        :placeholder="t('pipelineRun.searchStagesPlaceholder')"
        :loading="snapshotStatus === 'loading'"
        class="min-w-0 flex-1"
        @search="appliedSearch = searchText"
      />
    </template>

    <StageViewTabs v-if="snapshot?.stages_snapshot.length" v-model="stagesView" />
    <AppLoadingState v-if="snapshotStatus === 'loading'" size="compact" />
    <div v-else-if="snapshotStatus === 'error'" class="py-8 text-center text-sm">
      <p class="text-destructive">
        {{ snapshotError || t('pipelineRun.toast.loadSnapshotFailed') }}
      </p>
      <button type="button" class="app-button mt-3" @click="emit('retry-snapshot')">
        {{ t('common.retry') }}
      </button>
    </div>
    <AppEmptyState v-else-if="!snapshot || filteredStages.length === 0" size="compact" />

    <!-- List View -->
    <div v-else-if="stagesView === 'list'">
      <div class="overflow-x-auto">
        <table class="app-data-table min-w-[1000px]">
          <thead>
            <tr>
              <th>#</th>
              <th>{{ t('pipelineRun.stage') }}</th>
              <th>{{ t('pipelineRun.fields.executionImage') }}</th>
              <th>{{ t('pipelineRun.dependency') }}</th>
              <th>{{ t('pipelineRun.fields.artifactPush') }}</th>
              <th>{{ t('common.status') }}</th>
              <th>{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(stage, index) in filteredStages" :key="stage.id">
              <td class="text-muted-foreground">{{ index + 1 }}</td>
              <td>
                <span class="text-foreground">{{ stage.name }}</span>
              </td>
              <td class="text-foreground">{{ stage.image }}</td>
              <td>
                <div v-if="stage.depends_on.length" class="flex flex-wrap gap-1">
                  <AppBadge v-for="depId in stage.depends_on" :key="depId">
                    {{ snapshotStageMap[depId]?.name }}
                  </AppBadge>
                </div>
              </td>
              <td class="min-w-56">
                <ul v-if="stageArchiveTargets.has(stage.id)" class="space-y-2">
                  <li
                    v-for="target in stageArchiveTargets.get(stage.id)"
                    :key="target.artifact_name"
                  >
                    <div class="break-words">
                      {{ target.artifact_name }} →
                      {{ target.registry_name || target.registry_id }}
                    </div>
                    <code class="app-code-content block break-all">
                      {{
                        archiveImageRef(
                          target.host,
                          target.namespace,
                          target.image_name,
                          target.tag
                        )
                      }}
                    </code>
                  </li>
                </ul>
                <span v-else class="text-muted-foreground">-</span>
              </td>
              <td>
                <div class="flex items-center gap-1.5">
                  <AppBadge
                    variant="status"
                    :tone="statusTone(stageRunMap[stage.id]?.status ?? 'waiting_to_run')"
                  >
                    {{ stageRunMap[stage.id]?.status ?? 'waiting_to_run' }}
                  </AppBadge>
                  <AppPopover v-if="stageRunMap[stage.id]?.error_message">
                    <template #trigger>
                      <button
                        type="button"
                        class="app-icon-button-danger size-7"
                        :title="t('pipelineRun.viewErrorDetails')"
                        :aria-label="t('pipelineRun.viewErrorDetails')"
                      >
                        <CircleAlert class="size-4" aria-hidden="true" />
                      </button>
                    </template>
                    <p class="mb-1 font-medium">
                      {{ t('pipelineRun.fields.errorMessage') }}
                    </p>
                    <p
                      class="app-code-content whitespace-pre-wrap break-words text-muted-foreground"
                    >
                      {{ stageRunMap[stage.id]?.error_message }}
                    </p>
                  </AppPopover>
                </div>
              </td>
              <td class="app-table-actions">
                <button
                  v-if="stageRunMap[stage.id]"
                  type="button"
                  class="app-link"
                  @click="openStageLog(stage.id)"
                >
                  {{ t('pipelineRun.viewLog') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- DAG View -->
    <div v-else class="p-6">
      <div class="h-[500px]">
        <StageDAGView
          :stages="filteredStages"
          :stage-runs="stageRuns"
          :animated="true"
          @view-stage="emit('view-stage-log', $event)"
        />
      </div>
    </div>
  </DetailInfoCard>
</template>

<script setup lang="ts">
  import { CircleAlert } from '@lucide/vue';
  import { computed, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import StageDAGView from '@/components/pipeline/StageDAGView.vue';
  import StageViewTabs from '@/components/pipeline/StageViewTabs.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppPopover from '@/components/ui/AppPopover.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import type { PipelineSnapshotResp } from '@/gen/proto/orbit/v1/pipeline/snapshot';
  import type { RunArchiveTargetResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_run';
  import type { PipelineStageRunResp } from '@/gen/proto/orbit/v1/pipeline_run/pipeline_stage_run';
  import { statusTone } from '@/utils/status';
  import { archiveImageRef } from '@/views/pipeline/archiveBindings';
  import {
    buildSnapshotStageMap,
    buildStageRunMap,
    filterSnapshotStages,
    groupArchiveTargetsByStage,
  } from '../pipelineRunDetail';

  const props = defineProps<{
    contextKey: string;
    snapshot?: PipelineSnapshotResp;
    snapshotStatus: 'idle' | 'loading' | 'success' | 'error';
    snapshotError: string;
    stageRuns: PipelineStageRunResp[];
    archiveTargets: RunArchiveTargetResp[];
  }>();

  const emit = defineEmits<{
    'retry-snapshot': [];
    'view-stage-log': [stageRun: PipelineStageRunResp];
  }>();

  const { t } = useI18n();
  const stagesView = ref<'list' | 'dag'>('list');
  const searchText = ref('');
  const appliedSearch = ref('');

  watch(
    () => props.contextKey,
    () => {
      stagesView.value = 'list';
      searchText.value = '';
      appliedSearch.value = '';
    }
  );

  const stageRunMap = computed(() => buildStageRunMap(props.stageRuns));
  const stageArchiveTargets = computed(() => groupArchiveTargetsByStage(props.archiveTargets));
  const snapshotStageMap = computed(() =>
    buildSnapshotStageMap(props.snapshot?.stages_snapshot ?? [])
  );
  const filteredStages = computed(() =>
    filterSnapshotStages(props.snapshot?.stages_snapshot ?? [], appliedSearch.value)
  );

  function openStageLog(stageId: string) {
    const stageRun = stageRunMap.value[stageId];
    if (stageRun) {
      emit('view-stage-log', stageRun);
    }
  }
</script>
