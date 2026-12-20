<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <DetailPageHeader :items="[]" :title="pipeline?.name || t('pipeline.detailTitle')" />
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="pipeline && !isTemplate"
          type="button"
          class="app-button-primary"
          :disabled="operating"
          @click="openRunDialog"
        >
          <Play class="size-4" />
          {{ t('pipeline.actions.run') }}
        </button>
        <button
          v-if="pipeline && isTemplate"
          type="button"
          class="app-button-primary"
          :disabled="operating"
          @click="goToInstantiation"
        >
          <CopyPlus class="size-4" />
          {{ t('pipeline.actions.reuse') }}
        </button>
        <button
          v-if="pipeline"
          type="button"
          class="app-button-danger"
          :disabled="operating"
          @click="openDeleteDialog"
        >
          <Trash2 class="size-4" />
          {{ t('common.delete') }}
        </button>
        <button type="button" class="app-button" @click="goToPipelines">
          <ArrowLeft class="size-4" />
          {{ t('common.back') }}
        </button>
      </div>
    </div>

    <AppLoadingState v-if="loadStatus === 'loading'" size="section" />
    <template v-else-if="pipeline">
      <DetailInfoCard
        :title="t('pipeline.sections.basic')"
        editable
        :disabled="operating"
        @edit="openInfoDialog"
      >
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('common.name') }}</dt>
            <dd>{{ pipeline.name }}</dd>
          </div>
          <div>
            <dt>{{ t('common.type') }}</dt>
            <dd>
              <AppBadge :tone="isTemplate ? 'info' : 'success'" variant="category">
                {{ isTemplate ? t('pipeline.kind.template') : t('pipeline.kind.application') }}
              </AppBadge>
            </dd>
          </div>
          <template v-if="!isTemplate">
            <div>
              <dt>{{ t('pipeline.fields.repository') }}</dt>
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
              <dt>{{ t('pipeline.fields.application') }}</dt>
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
                <span v-else class="text-muted-foreground">{{ t('pipeline.fields.unbound') }}</span>
              </dd>
            </div>
          </template>
          <div>
            <dt>{{ t('pipeline.fields.configVersion') }}</dt>
            <dd>v{{ pipeline.version }}</dd>
          </div>
          <div class="sm:col-span-2">
            <dt>{{ t('pipeline.fields.description') }}</dt>
            <dd>{{ pipeline.description || t('pipeline.fields.emptyDescription') }}</dd>
          </div>
          <div>
            <dt>{{ t('common.createdAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(pipeline.created_at) }}</dd>
          </div>
          <div>
            <dt>{{ t('common.updatedAt') }}</dt>
            <dd class="text-muted-foreground">{{ formatTime(pipeline.updated_at) }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <DetailInfoCard v-if="!isTemplate" :title="t('pipeline.sections.sourceAndVersion')">
        <dl class="app-detail-info-grid">
          <div>
            <dt>{{ t('pipeline.fields.sourceTemplate') }}</dt>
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
            <dt>{{ t('pipeline.fields.sourceVersion') }}</dt>
            <dd>{{ versionStrategyLabel }}</dd>
          </div>
        </dl>
      </DetailInfoCard>

      <PipelineStagesCard
        v-model:stages-view="stagesView"
        :project-id="projectStore.activeProjectId"
        :stages="orderedStages"
        :has-application-binding="hasApplicationBinding"
        :operating="operating"
        :updating-stages="updatingStages"
        :updated-stage-count="updatedStageCount"
        :stages-to-update-count="stagesToUpdateCount"
        @update-outdated="updateOutdatedStages"
        @add-stage="openStageDialog()"
        @edit-stage="openStageDialog"
        @remove-stage="removeStage"
      />

      <PipelineImagePushCard
        v-if="!isTemplate && imageOutputs.length"
        :project-id="projectStore.activeProjectId"
        :pipeline-id="pipelineId"
        :image-outputs="imageOutputs"
        :busy="operating"
        @update:busy="imagePushBusy = $event"
        @updated="pipeline = $event"
      />

      <DetailInfoCard
        :title="
          isTemplate
            ? t('pipeline.sections.variableConfig')
            : t('pipeline.sections.variableManagement')
        "
      >
        <template #actions>
          <button
            type="button"
            class="app-button-primary"
            :disabled="operating"
            @click="openAddVariableDialog"
          >
            <Plus class="size-4" />
            {{ t('pipeline.actions.addCustomVariable') }}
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

    <AppDialog
      v-model:open="deleteOpen"
      :title="t('pipeline.deletePipelineTitle')"
      :busy="operating"
    >
      <p class="text-sm text-muted-foreground">{{ t('pipeline.deleteDetailConfirm') }}</p>
      <p v-if="deleteError" class="app-field-error mt-3" role="alert">{{ deleteError }}</p>
      <template #footer>
        <AppDialogActions
          :busy="operating"
          :confirm-label="t('common.delete')"
          variant="destructive"
          @cancel="deleteOpen = false"
          @confirm="deletePipeline"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import { ArrowLeft, CopyPlus, Play, Plus, Trash2 } from '@lucide/vue';
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { pipelineApi } from '@/api/pipeline/pipeline';
  import VariableDeclarationsTable from '@/components/pipeline/VariableDeclarationsTable.vue';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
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
  import PipelineStagesCard from './components/PipelineStagesCard.vue';
  import PipelineVariableDialog from './components/PipelineVariableDialog.vue';
  import {
    pipelineConfigurationRequests,
    pipelineVariableRequestsWith,
    variableScopeKey,
  } from './pipelineVariables';

  const { t } = useI18n();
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
      ? t('pipeline.versionStrategy.fixedWithLabel', {
          label: pipeline.value.fixed_version_label || '',
        })
      : pipeline.value?.version_fork_strategy === 'latest'
        ? t('pipeline.versionStrategy.latest')
        : t('pipeline.versionStrategy.unboundComponents')
  );
  const pipelineVariableRows = computed(() => pipeline.value?.variables ?? []);
  const pipelineCustomVariables = computed(() =>
    pipelineConfigurationRequests(pipelineVariableRows.value)
  );

  function isStageOutdated(stage: PipelineStageNodeResp) {
    return (
      stage.latest_template_stage_version !== undefined && stage.latest_template_stage_version > 0
    );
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
      toast.error(reason instanceof Error ? reason.message : t('pipeline.toast.loadFailed'));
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
      toast.error(t('pipeline.selectProjectFirst'));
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
      toast.success(t('pipeline.variableDialog.reset'));
    } catch (reason) {
      if (active) {
        toast.error(
          reason instanceof Error ? reason.message : t('pipeline.variableDialog.resetFailed')
        );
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
      toast.error(t('pipeline.selectProjectFirst'));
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
      toast.success(t('pipeline.toast.stageDeleted'));
    } catch (reason) {
      if (active) {
        toast.error(
          reason instanceof Error ? reason.message : t('pipeline.toast.deleteStageFailed')
        );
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
      toast.error(t('pipeline.selectProjectFirst'));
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
          ? t('pipeline.toast.stagesUpdatedWithSkipped', {
              updated: updatedCount,
              skipped: skippedCount,
            })
          : t('pipeline.toast.stagesUpdated', { count: updatedCount })
      );
    } catch (reason) {
      if (!isCurrentContext()) {
        return;
      }
      shouldRefetch = true;
      const completedCount = updatedStageCount.value - skippedCount;
      toast.error(
        `${reason instanceof Error ? reason.message : t('pipeline.toast.updateStagesFailed')}${
          completedCount > 0
            ? t('pipeline.toast.updateStagesPartialSuffix', { count: completedCount })
            : ''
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
    const currentPipelineId = pipelineId.value;
    if (!projectId) {
      deleteError.value = t('pipeline.selectProjectFirst');
      return;
    }
    localSaving.value = true;
    try {
      await pipelineApi.delete(projectId, currentPipelineId);
      if (
        !active ||
        projectStore.activeProjectId !== projectId ||
        pipelineId.value !== currentPipelineId
      ) {
        return;
      }
      deleteOpen.value = false;
      toast.success(t('pipeline.toast.deleted'));
      await router.push(projectPath(projectId, '/pipeline'));
    } catch (reason) {
      if (
        active &&
        projectStore.activeProjectId === projectId &&
        pipelineId.value === currentPipelineId
      ) {
        deleteError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.deleteFailed');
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
