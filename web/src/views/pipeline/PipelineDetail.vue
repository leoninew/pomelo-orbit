<template>
  <div class="flex flex-col gap-4">
    <PipelineDetailHeader
      :pipeline="detail.pipeline"
      :is-template="detail.isTemplate"
      :operating="actions.operating"
      @run="actions.openRunDialog"
      @reuse="actions.goToInstantiation"
      @delete="actions.openDeleteDialog"
      @back="detail.goToPipelines"
    />

    <AppLoadingState v-if="detail.loadStatus === 'loading'" size="section" />
    <template v-else-if="detail.pipeline">
      <PipelineBasicInfoCard
        :pipeline="detail.pipeline"
        :project-id="projectStore.activeProjectId"
        :is-template="detail.isTemplate"
        :has-application-binding="detail.hasApplicationBinding"
        :version-strategy-label="detail.versionStrategyLabel"
        :operating="actions.operating"
        @edit="actions.openInfoDialog"
      />

      <PipelineStagesCard
        v-model:stages-view="detail.stagesView"
        :project-id="projectStore.activeProjectId"
        :stages="detail.orderedStages"
        :has-application-binding="detail.hasApplicationBinding"
        :operating="actions.operating"
        :updating-stages="actions.updatingStages"
        :updated-stage-count="actions.updatedStageCount"
        :stages-to-update-count="actions.stagesToUpdateCount"
        @update-outdated="actions.updateOutdatedStages"
        @add-stage="actions.openStageDialog()"
        @edit-stage="actions.openStageDialog"
        @remove-stage="actions.removeStage"
      />

      <PipelineImagePushCard
        v-if="!detail.isTemplate && detail.imageOutputs.length"
        :project-id="projectStore.activeProjectId"
        :pipeline-id="pipelineId"
        :image-outputs="detail.imageOutputs"
        :busy="actions.operating"
        @update:busy="actions.imagePushBusy = $event"
        @updated="detail.pipeline = $event"
      />

      <DetailInfoCard
        :title="
          detail.isTemplate
            ? t('pipeline.sections.variableConfig')
            : t('pipeline.sections.variableManagement')
        "
      >
        <template #actions>
          <button
            type="button"
            class="app-button-primary"
            :disabled="actions.operating"
            @click="actions.openAddVariableDialog"
          >
            <Plus class="size-4" />
            {{ t('pipeline.actions.addCustomVariable') }}
          </button>
        </template>
        <VariableDeclarationsTable
          :variables="detail.pipelineVariableRows"
          :readonly="false"
          :allow-override="true"
          :disabled="actions.operating"
          @edit="actions.openEditVariableDialog"
          @delete="actions.deleteVariable"
          @override="actions.openOverrideVariableDialog"
        />
      </DetailInfoCard>
    </template>

    <PipelineEditDialog
      v-model:open="actions.infoOpen"
      :project-id="projectStore.activeProjectId"
      :pipeline="detail.pipeline"
      :busy="actions.operating"
      @update:busy="actions.infoBusy = $event"
      @saved="detail.pipeline = $event"
    />

    <PipelineStageNodeDialog
      v-model:open="actions.stageOpen"
      :project-id="projectStore.activeProjectId"
      :pipeline-id="pipelineId"
      :ordered-stages="detail.orderedStages"
      :stage="actions.editingStage"
      :busy="actions.operating"
      @update:busy="actions.stageBusy = $event"
      @saved="detail.pipeline = $event"
      @refresh-requested="detail.fetchPipeline"
    />

    <PipelineRunDialog
      v-model:open="actions.runOpen"
      :project-id="projectStore.activeProjectId"
      :pipeline-id="pipelineId"
      :repository-id="detail.pipeline?.repository_id"
      :busy="actions.operating"
      @update:busy="actions.runBusy = $event"
      @triggered="detail.handlePipelineTriggered"
    />

    <PipelineVariableDialog
      v-model:open="actions.variableOpen"
      :project-id="projectStore.activeProjectId"
      :pipeline-id="pipelineId"
      :existing-variables="detail.pipelineCustomVariables"
      :mode="actions.variableDialogMode"
      :target-variable="actions.targetVariable"
      :busy="actions.operating"
      @update:busy="actions.variableBusy = $event"
      @saved="detail.pipeline = $event"
    />

    <AppDialog
      v-model:open="actions.deleteOpen"
      :title="t('pipeline.deletePipelineTitle')"
      :busy="actions.operating"
    >
      <p class="text-sm text-muted-foreground">{{ t('pipeline.deleteDetailConfirm') }}</p>
      <p v-if="actions.deleteError" class="app-field-error mt-3" role="alert">
        {{ actions.deleteError }}
      </p>
      <template #footer>
        <AppDialogActions
          :busy="actions.operating"
          :confirm-label="t('common.delete')"
          variant="destructive"
          @cancel="actions.deleteOpen = false"
          @confirm="actions.deletePipeline"
        />
      </template>
    </AppDialog>
  </div>
</template>

<script setup lang="ts">
  import { Plus } from '@lucide/vue';
  import { computed, onUnmounted, reactive, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import VariableDeclarationsTable from '@/components/pipeline/VariableDeclarationsTable.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import { useToast } from '@/composables/useToast';
  import { useProjectStore } from '@/stores/project';
  import PipelineBasicInfoCard from './components/PipelineBasicInfoCard.vue';
  import PipelineDetailHeader from './components/PipelineDetailHeader.vue';
  import PipelineEditDialog from './components/PipelineEditDialog.vue';
  import PipelineImagePushCard from './components/PipelineImagePushCard.vue';
  import PipelineRunDialog from './components/PipelineRunDialog.vue';
  import PipelineStageNodeDialog from './components/PipelineStageNodeDialog.vue';
  import PipelineStagesCard from './components/PipelineStagesCard.vue';
  import PipelineVariableDialog from './components/PipelineVariableDialog.vue';
  import { usePipelineDetail } from './usePipelineDetail';
  import { usePipelineDetailActions } from './usePipelineDetailActions';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();

  const pipelineId = computed(() => String(route.params.id || ''));

  const detailState = usePipelineDetail({
    pipelineId: () => pipelineId.value,
    projectId: () => projectStore.activeProjectId,
    router,
    t,
    toast,
  });
  const detail = reactive(detailState);

  const actions = reactive(
    usePipelineDetailActions({
      pipelineId: () => pipelineId.value,
      projectId: () => projectStore.activeProjectId,
      pipeline: detailState.pipeline,
      outdatedStages: detailState.outdatedStages,
      pipelineCustomVariables: detailState.pipelineCustomVariables,
      isActive: detailState.isActive,
      fetchPipeline: detailState.fetchPipeline,
      router,
      t,
      toast,
    })
  );

  watch(
    () => [pipelineId.value, projectStore.activeProjectId] as const,
    () => {
      actions.resetOutdatedUpdate();
      actions.closeOverlays();
      detail.pipeline = undefined;
      void detail.fetchPipeline();
    },
    { immediate: true }
  );

  onUnmounted(() => {
    detail.dispose();
    actions.dispose();
  });
</script>
