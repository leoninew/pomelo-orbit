<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="pipeline?.name || '流水线详情'" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="pipeline && !isTemplate"
          class="app-button-primary"
          :disabled="operating"
          @click="openRunDialog"
        >
          <Play class="size-4" />
          运行
        </button>
        <button
          v-if="pipeline && isTemplate"
          class="app-button-primary"
          :disabled="operating"
          @click="goToInstantiation"
        >
          <CopyPlus class="size-4" />
          复用
        </button>
        <button
          v-if="pipeline"
          class="app-button-danger"
          :disabled="operating"
          @click="openDeleteDialog"
        >
          <Trash2 class="size-4" />
          删除
        </button>
        <button class="app-button" @click="goToPipelines">
          <ArrowLeft class="size-4" />
          返回
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loadStatus === 'loading'" size="section" />
    <template v-else-if="pipeline">
      <DetailInfoCard title="基本信息" editable :disabled="operating" @edit="openInfoDialog">
        <dl class="app-detail-info-grid">
          <div>
            <dt>名称</dt>
            <dd>{{ pipeline.name }}</dd>
          </div>
          <div>
            <dt>类型</dt>
            <dd>
              <AppBadge :tone="isTemplate ? 'info' : 'success'" variant="category">
                {{ isTemplate ? '模板' : '应用' }}
              </AppBadge>
            </dd>
          </div>
          <template v-if="!isTemplate">
            <div>
              <dt>代码仓库</dt>
              <dd>
                <router-link
                  :to="
                    projectStore.activeProjectId
                      ? projectPath(
                          projectStore.activeProjectId,
                          `/repository/${pipeline.repository_id}`
                        )
                      : '/projects'
                  "
                  class="app-link"
                >
                  {{ pipeline.repository_name }}
                </router-link>
              </dd>
            </div>
            <div>
              <dt>应用</dt>
              <dd>
                <router-link
                  v-if="hasApplicationBinding && projectStore.activeProjectId"
                  :to="
                    projectPath(
                      projectStore.activeProjectId,
                      `/application/${pipeline.application_id}`
                    )
                  "
                  class="app-link"
                >
                  {{ pipeline.application_name }}
                </router-link>
                <span v-else class="text-muted-foreground">未绑定</span>
              </dd>
            </div>
          </template>
          <div>
            <dt>配置版本</dt>
            <dd>v{{ pipeline.version }}</dd>
          </div>
          <div class="sm:col-span-2">
            <dt>说明</dt>
            <dd>{{ pipeline.description || '未填写' }}</dd>
          </div>
          <div>
            <dt>创建时间</dt>
            <dd class="text-muted-foreground">{{ formatTime(pipeline.created_at) }}</dd>
          </div>
          <div>
            <dt>更新时间</dt>
            <dd class="text-muted-foreground">{{ formatTime(pipeline.updated_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard v-if="!isTemplate" title="来源与版本">
        <dl class="app-detail-info-grid">
          <div>
            <dt>来源模板</dt>
            <dd>
              <router-link
                :to="
                  projectStore.activeProjectId
                    ? projectPath(
                        projectStore.activeProjectId,
                        `/pipeline/${pipeline.source_pipeline_id}`
                      )
                    : '/projects'
                "
                class="app-link"
              >
                {{ pipeline.source_template_name }} v{{ pipeline.source_template_version }}
              </router-link>
            </dd>
          </div>
          <div v-if="hasApplicationBinding">
            <dt>来源版本</dt>
            <dd>{{ versionStrategyLabel }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard title="构建阶段">
        <template #actions>
          <button
            v-if="outdatedStages.length > 0"
            class="app-button-warning"
            :disabled="operating"
            @click="updateOutdatedStages"
          >
            <RefreshCw class="size-4" :class="updatingStages ? 'animate-spin' : ''" />
            {{
              updatingStages
                ? `正在更新 ${updatedStageCount}/${stagesToUpdateCount} 个构建阶段`
                : '更新'
            }}
          </button>
          <button class="app-button-primary" :disabled="operating" @click="openStageDialog()">
            <Plus class="size-4" />
            引入阶段
          </button>
        </template>
        <StageViewTabs v-if="pipeline.stage_nodes.length > 0" v-model="stagesView" />
        <AppEmptyState v-if="pipeline.stage_nodes.length === 0" size="compact" />
        <div v-else-if="stagesView === 'list'" class="overflow-x-auto">
          <table class="app-data-table min-w-[920px]">
            <thead>
              <tr>
                <th>#</th>
                <th>名称</th>
                <th>镜像</th>
                <th>版本</th>
                <th>依赖</th>
                <th v-if="hasApplicationBinding">组件映射</th>
                <th class="w-32">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="stage in orderedStages" :key="stage.id">
                <td>{{ stage.sort_order }}</td>
                <td>
                  <router-link
                    :to="
                      projectStore.activeProjectId
                        ? projectPath(
                            projectStore.activeProjectId,
                            `/pipeline-stage/${stage.source_template_stage_id}`
                          )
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
                    <button class="app-link" :disabled="operating" @click="openStageDialog(stage)">
                      编辑
                    </button>
                    <button
                      class="app-link-danger"
                      :disabled="operating"
                      @click="removeStage(stage)"
                    >
                      删除
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else class="p-6">
          <div class="h-[500px]">
            <StageDAGView :stages="orderedStages" :animated="true" />
          </div>
        </div>
      </DetailInfoCard>

      <PipelineImagePushCard
        v-if="!isTemplate && imageOutputs.length"
        :project-id="projectStore.activeProjectId"
        :pipeline-id="pipelineId"
        :image-outputs="imageOutputs"
        :busy="operating"
        @update:busy="imagePushBusy = $event"
        @updated="pipeline = $event"
      />

      <DetailInfoCard :title="isTemplate ? '变量配置' : '变量管理'">
        <template #actions>
          <button class="app-button-primary" :disabled="operating" @click="openAddVariableDialog">
            <Plus class="size-4" />
            添加自定义变量
          </button>
        </template>
        <VariableDeclarationsTable
          :variables="pipelineVariableRows"
          :readonly="false"
          :allow-override="true"
          :disabled="operating"
          @edit="openEditVariableDialog"
          @delete="deleteVariable"
          @override="openOverrideVariableDialog"
        />
      </DetailInfoCard>
    </template>

    <PipelineEditDialog
      v-model:open="infoOpen"
      :project-id="projectStore.activeProjectId"
      :pipeline="pipeline"
      :busy="operating"
      @update:busy="infoBusy = $event"
      @saved="pipeline = $event"
    />

    <PipelineStageNodeDialog
      v-model:open="stageOpen"
      :project-id="projectStore.activeProjectId"
      :pipeline-id="pipelineId"
      :ordered-stages="orderedStages"
      :stage="editingStage"
      :busy="operating"
      @update:busy="stageBusy = $event"
      @saved="pipeline = $event"
      @refresh-requested="fetchPipeline"
    />

    <PipelineRunDialog
      v-model:open="runOpen"
      :project-id="projectStore.activeProjectId"
      :pipeline-id="pipelineId"
      :repository-id="pipeline?.repository_id"
      :busy="operating"
      @update:busy="runBusy = $event"
      @triggered="handlePipelineTriggered"
    />

    <PipelineVariableDialog
      v-model:open="variableOpen"
      :project-id="projectStore.activeProjectId"
      :pipeline-id="pipelineId"
      :existing-variables="pipelineCustomVariables"
      :mode="variableDialogMode"
      :target-variable="targetVariable"
      :busy="operating"
      @update:busy="variableBusy = $event"
      @saved="pipeline = $event"
    />

    <AppDialog v-model:open="deleteOpen" title="删除流水线">
      <p class="text-sm text-muted-foreground">删除后不能恢复。运行和制品历史会保留其执行快照。</p>
      <p v-if="deleteError" class="app-field-error mt-3" role="alert">{{ deleteError }}</p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          confirm-label="删除"
          variant="destructive"
          @cancel="deleteOpen = false"
          @confirm="deletePipeline"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, CopyPlus, Play, Plus, RefreshCw, Trash2 } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useRoute, useRouter } from 'vue-router';
  import { pipelineApi } from '@/api/pipeline/pipeline';
  import StageDAGView from '@/components/pipeline/StageDAGView.vue';
  import StageViewTabs from '@/components/pipeline/StageViewTabs.vue';
  import VariableDeclarationsTable from '@/components/pipeline/VariableDeclarationsTable.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import DetailPageHeader from '@/components/ui/DetailPageHeader.vue';
  import { useToast } from '@/composables/useToast';
  import type { VariableResp } from '@/gen/proto/orbit/v1/common/common';
  import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
  import type { PipelineStageNodeResp } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import { formatTime } from '@/utils/time';
  import { editableVariableConfiguration } from '@/utils/variableDeclaration';
  import PipelineEditDialog from './components/PipelineEditDialog.vue';
  import PipelineImagePushCard, {
    type PipelineImageOutput,
  } from './components/PipelineImagePushCard.vue';
  import PipelineRunDialog from './components/PipelineRunDialog.vue';
  import PipelineStageNodeDialog from './components/PipelineStageNodeDialog.vue';
  import PipelineVariableDialog from './components/PipelineVariableDialog.vue';
  import {
    pipelineConfigurationRequests,
    pipelineVariableRequestsWith,
    variableScopeKey,
  } from './pipelineVariables';

  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();

  const pipelineId = computed(() => String(route.params.id || ''));
  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const localSaving = ref(false);
  const infoBusy = ref(false);
  const stageBusy = ref(false);
  const imagePushBusy = ref(false);
  const runBusy = ref(false);
  const variableBusy = ref(false);
  const operating = computed(
    () =>
      localSaving.value ||
      infoBusy.value ||
      stageBusy.value ||
      imagePushBusy.value ||
      runBusy.value ||
      variableBusy.value
  );

  const pipeline = ref<PipelineResp>();
  const stagesView = ref<'list' | 'dag'>('list');
  const updatingStages = ref(false);
  const updatedStageCount = ref(0);
  const stagesToUpdateCount = ref(0);

  const infoOpen = ref(false);
  const stageOpen = ref(false);
  const editingStage = ref<PipelineStageNodeResp>();
  const runOpen = ref(false);
  const variableOpen = ref(false);
  const variableDialogMode = ref<'add' | 'edit' | 'override'>('add');
  const targetVariable = ref<VariableResp>();
  const deleteOpen = ref(false);
  const deleteError = ref('');

  let loadRequestSeq = 0;
  let outdatedUpdateSeq = 0;
  let active = true;

  const isTemplate = computed(() => pipeline.value?.kind === 'template');
  const hasApplicationBinding = computed(() =>
    Boolean(pipeline.value?.application_id && pipeline.value.application_name)
  );
  const orderedStages = computed(() =>
    [...(pipeline.value?.stage_nodes || [])].sort(
      (left, right) => left.sort_order - right.sort_order
    )
  );
  const imageOutputs = computed<PipelineImageOutput[]>(() =>
    orderedStages.value.flatMap((stage) =>
      stage.artifacts
        .filter((artifact) => artifact.collector === 'docker_image')
        .map((artifact) => ({ stage, artifact }))
    )
  );
  const outdatedStages = computed(() => orderedStages.value.filter(isStageOutdated));
  const versionStrategyLabel = computed(() =>
    pipeline.value?.version_fork_strategy === 'fixed'
      ? `固定版本 ${pipeline.value.fixed_version_label || ''}`
      : pipeline.value?.version_fork_strategy === 'latest'
        ? '最新版本'
        : '未绑定组件制品'
  );
  const pipelineVariableRows = computed(() => pipeline.value?.variables ?? []);
  const pipelineCustomVariables = computed(() =>
    pipelineConfigurationRequests(pipelineVariableRows.value)
  );

  function stageName(id: string) {
    return pipeline.value?.stage_nodes.find((stage) => stage.id === id)?.name || id;
  }

  function isStageOutdated(stage: PipelineStageNodeResp) {
    return (
      stage.latest_template_stage_version !== undefined && stage.latest_template_stage_version > 0
    );
  }

  function mappedArtifacts(stage: PipelineStageNodeResp) {
    return stage.artifacts.filter((artifact) => artifact.component_name);
  }

  function closeOverlays() {
    infoOpen.value = false;
    stageOpen.value = false;
    editingStage.value = undefined;
    runOpen.value = false;
    variableOpen.value = false;
    targetVariable.value = undefined;
    deleteOpen.value = false;
    deleteError.value = '';
  }

  async function fetchPipeline() {
    const requestSeq = ++loadRequestSeq;
    const projectId = projectStore.activeProjectId;
    const currentPipelineId = pipelineId.value;
    if (!projectId || !currentPipelineId) {
      pipeline.value = undefined;
      loadStatus.value = 'idle';
      return;
    }
    loadStatus.value = 'loading';
    try {
      const data = await pipelineApi.get(projectId, currentPipelineId);
      if (
        !active ||
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        pipelineId.value !== currentPipelineId
      ) {
        return;
      }
      pipeline.value = data;
      loadStatus.value = 'success';
    } catch (reason) {
      if (
        !active ||
        requestSeq !== loadRequestSeq ||
        projectStore.activeProjectId !== projectId ||
        pipelineId.value !== currentPipelineId
      ) {
        return;
      }
      loadStatus.value = 'error';
      toast.error(reason instanceof Error ? reason.message : '加载流水线失败');
      await router.push(projectPath(projectId, '/pipeline'));
    }
  }

  function openInfoDialog() {
    if (!pipeline.value || operating.value) {
      return;
    }
    infoOpen.value = true;
  }

  function openStageDialog(stage?: PipelineStageNodeResp) {
    if (operating.value) {
      return;
    }
    editingStage.value = stage;
    stageOpen.value = true;
  }

  function openRunDialog() {
    if (!pipeline.value?.repository_id || operating.value) {
      return;
    }
    runOpen.value = true;
  }

  function goToPipelines() {
    const projectId = projectStore.activeProjectId;
    void router.push(projectId ? projectPath(projectId, '/pipeline') : '/projects');
  }

  async function handlePipelineTriggered(runId: string) {
    const projectId = projectStore.activeProjectId;
    if (!active || !projectId) {
      return;
    }
    await router.push(projectPath(projectId, `/pipeline-run/${runId}`));
  }

  function openAddVariableDialog() {
    if (operating.value) {
      return;
    }
    variableDialogMode.value = 'add';
    targetVariable.value = undefined;
    variableOpen.value = true;
  }

  function openEditVariableDialog(variable: VariableResp) {
    if (operating.value || !editableVariableConfiguration(variable)) {
      return;
    }
    variableDialogMode.value = 'edit';
    targetVariable.value = variable;
    variableOpen.value = true;
  }

  function openOverrideVariableDialog(variable: VariableResp) {
    if (
      operating.value ||
      variable.scope !== 'stage' ||
      !variable.stage_binding ||
      variable.configuration?.editable ||
      variable.stage_override?.editable
    ) {
      return;
    }
    variableDialogMode.value = 'override';
    targetVariable.value = variable;
    variableOpen.value = true;
  }

  async function deleteVariable(variable: VariableResp) {
    if (operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      toast.error('请先选择项目');
      return;
    }
    const currentPipelineId = pipelineId.value;
    localSaving.value = true;
    try {
      const updated = await pipelineApi.update(projectId, currentPipelineId, {
        variable_declarations: {
          items: pipelineVariableRequestsWith(
            pipelineCustomVariables.value,
            undefined,
            variableScopeKey(variable)
          ),
        },
      });
      if (
        !active ||
        projectStore.activeProjectId !== projectId ||
        pipelineId.value !== currentPipelineId
      ) {
        return;
      }
      pipeline.value = updated;
      toast.success('变量已重置');
    } catch (reason) {
      if (active) {
        toast.error(reason instanceof Error ? reason.message : '重置变量失败');
      }
    } finally {
      if (active) {
        localSaving.value = false;
      }
    }
  }

  async function removeStage(stage: PipelineStageNodeResp) {
    if (operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      toast.error('请先选择项目');
      return;
    }
    const currentPipelineId = pipelineId.value;
    localSaving.value = true;
    try {
      const updated = await pipelineApi.deleteStage(projectId, currentPipelineId, stage.id);
      if (
        !active ||
        projectStore.activeProjectId !== projectId ||
        pipelineId.value !== currentPipelineId
      ) {
        return;
      }
      pipeline.value = updated;
      toast.success('阶段已删除');
    } catch (reason) {
      if (active) {
        toast.error(reason instanceof Error ? reason.message : '删除阶段失败');
      }
    } finally {
      if (active) {
        localSaving.value = false;
      }
    }
  }

  async function updateOutdatedStages() {
    const stages = [...outdatedStages.value];
    if (stages.length === 0 || operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    const currentPipelineId = pipelineId.value;
    if (!projectId || !currentPipelineId) {
      toast.error('请先选择项目');
      return;
    }

    const updateSeq = ++outdatedUpdateSeq;
    const isCurrentContext = () =>
      active &&
      updateSeq === outdatedUpdateSeq &&
      projectStore.activeProjectId === projectId &&
      pipelineId.value === currentPipelineId;

    let skippedCount = 0;
    let shouldRefetch = false;
    updatingStages.value = true;
    updatedStageCount.value = 0;
    stagesToUpdateCount.value = stages.length;
    localSaving.value = true;
    try {
      for (const stage of stages) {
        if (!isCurrentContext()) {
          return;
        }
        const preview = await pipelineApi.previewStageTemplateUpdate(
          projectId,
          currentPipelineId,
          stage.id
        );
        if (!isCurrentContext()) {
          return;
        }
        if (!preview.available) {
          skippedCount += 1;
          updatedStageCount.value += 1;
          shouldRefetch = true;
          continue;
        }
        const updated = await pipelineApi.updateStageTemplate(
          projectId,
          currentPipelineId,
          stage.id,
          {
            expected_source_template_stage_version: preview.expected_source_template_stage_version,
            target_template_stage_version: preview.target_template_stage_version,
          }
        );
        if (!isCurrentContext()) {
          return;
        }
        pipeline.value = updated;
        updatedStageCount.value += 1;
      }
      if (!isCurrentContext()) {
        return;
      }
      const updatedCount = stages.length - skippedCount;
      toast.success(
        skippedCount > 0
          ? `已更新 ${updatedCount} 个构建阶段，${skippedCount} 个当前不可更新`
          : `已更新 ${updatedCount} 个构建阶段`
      );
    } catch (reason) {
      if (!isCurrentContext()) {
        return;
      }
      shouldRefetch = true;
      const completedCount = updatedStageCount.value - skippedCount;
      toast.error(
        `${reason instanceof Error ? reason.message : '更新构建阶段失败'}${
          completedCount > 0 ? `，已更新 ${completedCount} 个构建阶段` : ''
        }`
      );
    } finally {
      if (active && updateSeq === outdatedUpdateSeq) {
        updatingStages.value = false;
        updatedStageCount.value = 0;
        stagesToUpdateCount.value = 0;
        localSaving.value = false;
      }
      if (shouldRefetch && isCurrentContext()) {
        await fetchPipeline();
      }
    }
  }

  function goToInstantiation() {
    const projectId = projectStore.activeProjectId;
    if (operating.value || !projectId) {
      return;
    }
    void router.push({
      path: projectPath(projectId, '/pipeline'),
      query: { instantiate: pipelineId.value },
    });
  }

  function openDeleteDialog() {
    if (operating.value) {
      return;
    }
    deleteError.value = '';
    deleteOpen.value = true;
  }

  async function deletePipeline() {
    if (operating.value) {
      return;
    }
    deleteError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      deleteError.value = '请先选择项目';
      return;
    }
    localSaving.value = true;
    try {
      await pipelineApi.delete(projectId, pipelineId.value);
      if (!active) {
        return;
      }
      deleteOpen.value = false;
      toast.success('流水线已删除');
      await router.push(projectPath(projectId, '/pipeline'));
    } catch (reason) {
      if (active) {
        deleteError.value = reason instanceof Error ? reason.message : '删除流水线失败';
      }
    } finally {
      if (active) {
        localSaving.value = false;
      }
    }
  }

  watch(
    () => [pipelineId.value, projectStore.activeProjectId] as const,
    () => {
      outdatedUpdateSeq += 1;
      updatingStages.value = false;
      updatedStageCount.value = 0;
      stagesToUpdateCount.value = 0;
      closeOverlays();
      pipeline.value = undefined;
      void fetchPipeline();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    loadRequestSeq += 1;
    outdatedUpdateSeq += 1;
  });
</script>
