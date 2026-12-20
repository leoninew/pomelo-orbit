<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="breadcrumbs" title="执行快照" />
      <div class="flex flex-wrap items-center gap-2">
        <button class="app-button" @click="router.back()">
          <ArrowLeft class="size-4" />
          返回
        </button>
      </div>
    </div>
    <AppLoadingState v-if="loadStatus === 'loading'" size="section" />
    <template v-else-if="snapshot">
      <DetailInfoCard title="冻结的流水线配置">
        <dl class="app-detail-info-grid">
          <div>
            <dt>流水线</dt>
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
            <dt>配置版本</dt>
            <dd>v{{ snapshot.pipeline_version }}</dd>
          </div>
          <div>
            <dt>来源模板</dt>
            <dd>{{ snapshot.source_template_name }} v{{ snapshot.source_template_version }}</dd>
          </div>
          <div>
            <dt>应用</dt>
            <dd>{{ snapshot.application_name || '未绑定' }}</dd>
          </div>
          <div>
            <dt>代码仓库</dt>
            <dd>{{ snapshot.repository_name }}</dd>
          </div>
          <div>
            <dt>来源版本策略</dt>
            <dd>
              {{
                snapshot.version_fork_strategy === 'fixed'
                  ? `固定版本 ${snapshot.fixed_version_label || ''}`
                  : snapshot.version_fork_strategy === 'latest'
                    ? '最新版本'
                    : '不生成应用版本'
              }}
            </dd>
          </div>
          <div>
            <dt>创建时间</dt>
            <dd class="text-muted-foreground">{{ formatTime(snapshot.created_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>
      <DetailInfoCard title="阶段快照">
        <StageViewTabs v-if="snapshot.stages_snapshot.length > 0" v-model="stagesView" />
        <AppEmptyState v-if="snapshot.stages_snapshot.length === 0" size="compact" />
        <div v-else-if="stagesView === 'list'" class="overflow-x-auto">
          <table class="app-data-table min-w-[760px]">
            <thead>
              <tr>
                <th>#</th>
                <th>名称</th>
                <th>镜像</th>
                <th>依赖</th>
                <th>制品</th>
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
      <DetailInfoCard title="变量快照">
        <VariableDeclarationsTable :variables="snapshot.variables" readonly />
      </DetailInfoCard>
    </template>
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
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
      toast.error(reason instanceof Error ? reason.message : '加载快照失败');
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
