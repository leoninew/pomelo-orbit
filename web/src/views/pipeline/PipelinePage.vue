<template>
  <div class="space-y-6">
    <div class="app-toolbar-scroll">
      <div class="app-toolbar-row">
        <SelectControl
          :model-value="list.kind"
          :options="list.pipelineKindOptions"
          :placeholder="t('pipeline.filterKind')"
          width-class="w-40 shrink-0"
          @update:model-value="list.updatePipelineKind"
        />
        <SearchControl
          v-model="list.search"
          :placeholder="t('pipeline.searchPlaceholder')"
          :loading="list.loadStatus === 'loading'"
          class="shrink-0"
          @search="list.searchPipelines"
        />
        <button
          type="button"
          class="app-button-primary ml-auto shrink-0"
          :disabled="actions.operating"
          @click="actions.openCreateDialog"
        >
          <Plus class="size-4" />
          {{ t('pipeline.createTemplate') }}
        </button>
      </div>
    </div>

    <div class="app-list-surface">
      <AppLoadingState v-if="list.loadStatus === 'loading'" />
      <p v-else-if="list.loadStatus === 'error'" class="py-16 text-center text-sm text-destructive">
        {{ list.loadError || t('pipeline.toast.loadFailed') }}
      </p>
      <AppEmptyState v-else-if="list.pipelines.length === 0" />
      <PipelineListTable
        v-else
        :pipelines="list.pipelines"
        :project-id="projectStore.activeProjectId"
        :operating="actions.operating"
        @edit="actions.openEditDialog"
        @reuse="actions.openInstantiateDialog"
        @delete="actions.openDeleteDialog"
      />
      <ListPagination
        :current="list.pagination.current"
        :page-size="list.pagination.pageSize"
        :total="list.pagination.total"
        :total-pages="list.totalPages"
        @change-page="list.goPage"
        @change-page-size="list.changePageSize"
      />
    </div>
  </div>

  <PipelineCreateTemplateDialog
    v-model:open="actions.createOpen"
    v-model:name="actions.createForm.name"
    v-model:description="actions.createForm.description"
    :name-error="actions.createNameError"
    :submit-error="actions.createSubmitError"
    :busy="actions.operating"
    @clear-name-error="actions.createNameError = ''"
    @submit="actions.createTemplate"
  />

  <PipelineEditDialog
    v-model:open="actions.editOpen"
    :project-id="projectStore.activeProjectId"
    :pipeline="actions.editingPipeline"
    :busy="actions.operating"
    @update:busy="actions.editBusy = $event"
    @saved="actions.handlePipelineUpdated"
  />

  <PipelineInstantiateDialog
    v-model:open="actions.instantiateOpen"
    :project-id="projectStore.activeProjectId"
    :template="actions.selectedTemplate"
    :busy="actions.operating"
    @update:busy="actions.instantiateBusy = $event"
    @created="actions.handlePipelineInstantiated"
  />

  <AppDialog
    v-model:open="actions.deleteOpen"
    :title="t('pipeline.deleteConfirmTitle')"
    :busy="actions.operating"
    width-class="w-[min(420px,calc(100vw-32px))]"
  >
    <p class="text-sm text-foreground">{{ t('pipeline.deleteListConfirm') }}</p>
    <p v-if="actions.deleteError" class="app-field-error mt-3" role="alert">
      {{ actions.deleteError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="actions.operating"
        variant="destructive"
        @cancel="actions.deleteOpen = false"
        @confirm="actions.deletePipeline"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { Plus } from '@lucide/vue';
  import { onUnmounted, reactive, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import { useProjectStore } from '@/stores/project';
  import PipelineCreateTemplateDialog from './components/PipelineCreateTemplateDialog.vue';
  import PipelineEditDialog from './components/PipelineEditDialog.vue';
  import PipelineInstantiateDialog from './components/PipelineInstantiateDialog.vue';
  import PipelineListTable from './components/PipelineListTable.vue';
  import { usePipelineList } from './usePipelineList';
  import { usePipelinePageActions } from './usePipelinePageActions';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();

  const listState = usePipelineList({
    projectId: () => projectStore.activeProjectId,
    t,
    toast,
  });
  const list = reactive(listState);

  const actions = reactive(
    usePipelinePageActions({
      projectId: () => projectStore.activeProjectId,
      pipelines: listState.pipelines,
      pagination: listState.pagination,
      isActive: listState.isActive,
      fetchPipelines: listState.fetchPipelines,
      route,
      router,
      t,
      toast,
    })
  );

  watch(
    () => route.query.instantiate,
    (templateID) => {
      void actions.openInstantiationFromQuery(templateID);
    }
  );

  watch(
    () => projectStore.activeProjectId,
    (projectId) => {
      actions.resetDialogsAndSelections();
      list.resetList();
      void list.fetchPipelines();
      if (projectId && route.query.instantiate) {
        void actions.openInstantiationFromQuery(route.query.instantiate);
      }
    },
    { immediate: true }
  );

  onUnmounted(() => {
    list.disposeList();
    actions.disposeActions();
  });
</script>
