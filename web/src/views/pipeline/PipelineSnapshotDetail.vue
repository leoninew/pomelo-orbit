<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="breadcrumbs" :title="t('pipeline.snapshot.title')" />
      <div class="flex flex-wrap items-center gap-2">
        <button type="button" class="app-button" @click="router.back()">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>
    <AppLoadingState v-if="loadStatus === 'loading'" size="section" />
    <template v-else-if="snapshot">
      <DetailInfoCard :title="t('pipeline.sections.frozenConfig')">
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('pipeline.fields.pipeline') }}</dt>
            <dd>
              <router-link
                :to="
                  projectStore.activeProjectId
                    ? projectPath(projectStore.activeProjectId, `/pipeline/${snapshot.pipeline_id}`)
                    : '/projects'
                "
                class="app-link"
              >
                {{ snapshot.pipeline_name }}
              </router-link>
            </dd>
          </div>
          <div>
            <dt>{{ t('pipeline.fields.configVersion') }}</dt>
            <dd>v{{ snapshot.pipeline_version }}</dd>
          </div>
          <div>
            <dt>{{ t('pipeline.fields.sourceTemplate') }}</dt>
            <dd>{{ snapshot.source_template_name }} v{{ snapshot.source_template_version }}</dd>
          </div>
          <div>
            <dt>{{ t('pipeline.fields.application') }}</dt>
            <dd>{{ snapshot.application_name || t('pipeline.fields.unbound') }}</dd>
          </div>
          <div>
            <dt>{{ t('pipeline.fields.repository') }}</dt>
            <dd>{{ snapshot.repository_name }}</dd>
          </div>
          <div>
            <dt>{{ t('pipeline.fields.sourceVersionStrategy') }}</dt>
            <dd>
              {{
                snapshot.version_fork_strategy === 'fixed'
                  ? t('pipeline.versionStrategy.fixedWithLabel', {
                      label: snapshot.fixed_version_label || '',
                    })
                  : snapshot.version_fork_strategy === 'latest'
                    ? t('pipeline.versionStrategy.latest')
                    : t('pipeline.versionStrategy.noAppVersion')
              }}
            </dd>
          </div>
          <div>
            <dt>{{ t('common.createdAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(snapshot.created_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>
      <DetailInfoCard :title="t('pipeline.sections.stagesSnapshot')">
        <StageViewTabs v-if="snapshot.stages_snapshot.length > 0" v-model="stagesView" />
        <AppEmptyState v-if="snapshot.stages_snapshot.length === 0" size="compact" />
        <div v-else-if="stagesView === 'list'" class="overflow-x-auto">
          <table class="app-data-table min-w-[760px]">
            <thead>
              <tr>
                <th>#</th>
                <th>{{ t('common.name') }}</th>
                <th>{{ t('pipeline.fields.image') }}</th>
                <th>{{ t('pipeline.fields.dependencies') }}</th>
                <th>{{ t('pipeline.fields.artifacts') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="stage in snapshot.stages_snapshot" :key="stage.id">
                <td>{{ stage.sort_order }}</td>
                <td>{{ stage.name }}</td>
                <td><AppTruncatedText :text="stage.image" class="max-w-xs" /></td>
                <td>
                  <div class="flex flex-wrap gap-1">
                    <AppBadge v-for="dependency in stage.depends_on" :key="dependency">
                      {{ stageName(dependency) }}
                    </AppBadge>
                  </div>
                </td>
                <td>{{ stage.artifacts.length }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else class="p-6">
          <div class="h-[500px]">
            <StageDAGView :stages="snapshot.stages_snapshot" :animated="true" />
          </div>
        </div>
      </DetailInfoCard>
      <DetailInfoCard :title="t('pipeline.sections.variablesSnapshot')">
        <VariableDeclarationsTable :variables="snapshot.variables" readonly />
      </DetailInfoCard>
    </template>
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { pipelineApi } from '@/api/pipeline/pipeline';
  import StageDAGView from '@/components/pipeline/StageDAGView.vue';
  import StageViewTabs from '@/components/pipeline/StageViewTabs.vue';
  import VariableDeclarationsTable from '@/components/pipeline/VariableDeclarationsTable.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useToast } from '@/composables/useToast';
  import type { PipelineSnapshotResp } from '@/gen/proto/orbit/v1/pipeline/snapshot';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { formatTime } from '@/utils/time';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const projectStore = useProjectStore();
  const toast = useToast();

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const snapshot = ref<PipelineSnapshotResp>();
  const stagesView = ref<'list' | 'dag'>('list');
  const snapshotId = computed(() => String(route.params.id || ''));

  let loadRequestSeq = 0;
  let active = true;

  const breadcrumbs = computed(() => {
    const currentSnapshot = snapshot.value;
    const projectId = projectStore.activeProjectId;
    if (!currentSnapshot || !projectId) {
      return [];
    }
    return [
      {
        label: currentSnapshot.pipeline_name,
        to: projectPath(projectId, `/pipeline/${currentSnapshot.pipeline_id}`),
      },
    ];
  });

  function stageName(id: string) {
    return snapshot.value?.stages_snapshot.find((stage) => stage.id === id)?.name || id;
  }

  async function fetchSnapshot() {
    const requestSeq = ++loadRequestSeq;
    const projectId = projectStore.activeProjectId;
    const currentSnapshotId = snapshotId.value;
    if (!projectId || !currentSnapshotId) {
      snapshot.value = undefined;
      loadStatus.value = 'idle';
      return;
    }
    loadStatus.value = 'loading';
    try {
      const data = await pipelineApi.getSnapshot(projectId, currentSnapshotId);
      if (
        !active ||
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        snapshotId.value !== currentSnapshotId
      ) {
        return;
      }
      snapshot.value = data;
      loadStatus.value = 'success';
    } catch (reason) {
      if (
        !active ||
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        snapshotId.value !== currentSnapshotId
      ) {
        return;
      }
      loadStatus.value = 'error';
      toast.error(reason instanceof Error ? reason.message : t('pipeline.snapshot.loadFailed'));
      await router.push(projectPath(projectId, '/pipeline'));
    }
  }

  watch(
    () => [snapshotId.value, projectStore.activeProjectId] as const,
    () => {
      snapshot.value = undefined;
      void fetchSnapshot();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    loadRequestSeq += 1;
  });
</script>
