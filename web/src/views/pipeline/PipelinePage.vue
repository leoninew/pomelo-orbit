<template>
  <div class="space-y-6">
    <div class="app-toolbar-scroll">
      <div class="app-toolbar-row">
        <SelectControl
          :model-value="kind"
          :options="pipelineKindOptions"
          :placeholder="t('pipeline.filterKind')"
          width-class="w-40 shrink-0"
          @update:model-value="updatePipelineKind"
        />
        <SearchControl
          v-model="search"
          :placeholder="t('pipeline.searchPlaceholder')"
          :loading="loadStatus === 'loading'"
          class="shrink-0"
          @search="searchPipelines"
        />
        <button
          type="button"
          class="app-button-primary ml-auto shrink-0"
          :disabled="operating"
          @click="openCreateDialog"
        >
          <Plus class="size-4" />
          {{ t('pipeline.createTemplate') }}
        </button>
      </div>
    </div>

    <div class="app-list-surface">
      <AppLoadingState v-if="loadStatus === 'loading'" />
      <p v-else-if="loadStatus === 'error'" class="py-16 text-center text-sm text-destructive">
        {{ loadError || t('pipeline.toast.loadFailed') }}
      </p>
      <AppEmptyState v-else-if="pipelines.length === 0" />
      <div v-else class="overflow-x-auto">
        <table class="app-data-table table-fixed min-w-[960px]">
          <colgroup>
            <col class="w-[20%]" />
            <col class="w-28" />
            <col />
            <col />
            <col class="w-16" />
            <col class="w-28" />
            <col class="w-40" />
          </colgroup>
          <thead>
            <tr>
              <th>{{ t('common.name') }}</th>
              <th>{{ t('common.type') }}</th>
              <th>{{ t('pipeline.fields.repository') }}</th>
              <th>{{ t('pipeline.fields.application') }}</th>
              <th>{{ t('pipeline.fields.version') }}</th>
              <th>{{ t('common.updatedAt') }}</th>
              <th>{{ t('common.operation') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="pipeline in pipelines" :key="pipeline.id">
              <td>
                <AppTruncatedText :text="pipeline.name" as-child>
                  <router-link
                    :to="
                      projectStore.activeProjectId
                        ? projectPath(projectStore.activeProjectId, `/pipeline/${pipeline.id}`)
                        : '/projects'
                    "
                    class="app-link"
                  >
                    {{ pipeline.name }}
                  </router-link>
                </AppTruncatedText>
              </td>
              <td>
                <AppBadge
                  :tone="pipeline.kind === 'template' ? 'info' : 'success'"
                  variant="category"
                >
                  {{
                    pipeline.kind === 'template'
                      ? t('pipeline.kind.template')
                      : t('pipeline.kind.application')
                  }}
                </AppBadge>
              </td>
              <td class="text-foreground">
                <template v-if="pipeline.kind === 'application' && pipeline.repository_id">
                  <AppTruncatedText :text="pipeline.repository_name" as-child>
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
                  </AppTruncatedText>
                </template>
                <span v-else class="text-muted-foreground">{{ t('pipeline.fields.unbound') }}</span>
              </td>
              <td class="text-foreground">
                <template
                  v-if="
                    pipeline.kind === 'application' &&
                    pipeline.application_id &&
                    pipeline.application_name
                  "
                >
                  <AppTruncatedText :text="pipeline.application_name" as-child>
                    <router-link
                      :to="
                        projectStore.activeProjectId
                          ? projectPath(
                              projectStore.activeProjectId,
                              `/application/${pipeline.application_id}`
                            )
                          : '/projects'
                      "
                      class="app-link"
                    >
                      {{ pipeline.application_name }}
                    </router-link>
                  </AppTruncatedText>
                </template>
                <span v-else class="text-muted-foreground">{{ t('pipeline.fields.unbound') }}</span>
              </td>
              <td>
                <AppBadge>v{{ pipeline.version }}</AppBadge>
              </td>
              <td class="whitespace-nowrap text-foreground">
                <AppTableTime :time="pipeline.updated_at" />
              </td>
              <td class="app-table-actions">
                <div class="flex items-center gap-3 whitespace-nowrap">
                  <button
                    type="button"
                    class="app-link"
                    :disabled="operating"
                    @click="openEditDialog(pipeline)"
                  >
                    {{ t('common.edit') }}
                  </button>
                  <button
                    v-if="pipeline.kind === 'template'"
                    type="button"
                    class="app-link"
                    :disabled="operating"
                    @click="openInstantiateDialog(pipeline)"
                  >
                    {{ t('pipeline.actions.reuse') }}
                  </button>
                  <button
                    type="button"
                    class="app-link-danger"
                    :disabled="operating"
                    @click="openDeleteDialog(pipeline)"
                  >
                    {{ t('common.delete') }}
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <ListPagination
        :current="pagination.current"
        :page-size="pagination.pageSize"
        :total="pagination.total"
        :total-pages="totalPages"
        @change-page="goPage"
        @change-page-size="changePageSize"
      />
    </div>
  </div>

  <AppDialog v-model:open="createOpen" :title="t('pipeline.createTemplateTitle')" :busy="operating">
    <form class="space-y-4" @submit.prevent="createTemplate">
      <div class="space-y-1.5">
        <label for="pipeline-create-name" class="app-field-label block">
          {{ t('common.name') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="pipeline-create-name"
          v-model="createForm.name"
          :disabled="operating"
          :class="createNameError ? 'app-input-error' : ''"
          :aria-invalid="createNameError ? 'true' : undefined"
          :aria-describedby="createNameError ? 'pipeline-create-name-error' : undefined"
          @input="createNameError = ''"
        />
        <p
          v-if="createNameError"
          id="pipeline-create-name-error"
          class="app-field-error"
          role="alert"
        >
          {{ createNameError }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label for="pipeline-create-description" class="app-field-label block">
          {{ t('pipeline.fields.description') }}
        </label>
        <AppInput
          id="pipeline-create-description"
          v-model="createForm.description"
          :disabled="operating"
        />
      </div>
      <p v-if="createSubmitError" class="app-field-error" role="alert">{{ createSubmitError }}</p>
    </form>
    <template #footer>
      <AppDialogActions :busy="operating" @cancel="createOpen = false" @confirm="createTemplate" />
    </template>
  </AppDialog>

  <PipelineEditDialog
    v-model:open="editOpen"
    :project-id="projectStore.activeProjectId"
    :pipeline="editingPipeline"
    :busy="operating"
    @update:busy="editBusy = $event"
    @saved="handlePipelineUpdated"
  />

  <PipelineInstantiateDialog
    v-model:open="instantiateOpen"
    :project-id="projectStore.activeProjectId"
    :template="selectedTemplate"
    :busy="operating"
    @update:busy="instantiateBusy = $event"
    @created="handlePipelineInstantiated"
  />

  <AppDialog
    v-model:open="deleteOpen"
    :title="t('pipeline.deleteConfirmTitle')"
    :busy="operating"
    width-class="w-[min(420px,calc(100vw-32px))]"
  >
    <p class="text-sm text-foreground">{{ t('pipeline.deleteListConfirm') }}</p>
    <p v-if="deleteError" class="app-field-error mt-3" role="alert">{{ deleteError }}</p>
    <template #footer>
      <AppDialogActions
        :busy="operating"
        variant="destructive"
        @cancel="deleteOpen = false"
        @confirm="deletePipeline"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { Plus } from '@lucide/vue';
  import { computed, nextTick, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { pipelineApi } from '@/api/pipeline/pipeline';
  import AppBadge from '@/components/ui/AppBadge.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import AppTableTime from '@/components/ui/AppTableTime.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ListPagination from '@/components/ui/ListPagination.vue';
  import SearchControl from '@/components/ui/SearchControl.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
  import { useProjectStore } from '@/stores/project';
  import { projectPath } from '@/router/projectScope';
  import PipelineEditDialog from './components/PipelineEditDialog.vue';
  import PipelineInstantiateDialog from './components/PipelineInstantiateDialog.vue';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const toast = useToast();
  const projectStore = useProjectStore();

  const loadStatus = ref<'idle' | 'loading' | 'success' | 'error'>('idle');
  const loadError = ref('');
  const localOperating = ref(false);
  const editBusy = ref(false);
  const instantiateBusy = ref(false);
  const operating = computed(() => localOperating.value || editBusy.value || instantiateBusy.value);

  const pipelines = ref<PipelineResp[]>([]);
  const search = ref('');
  const kind = ref<'' | 'template' | 'application'>('');
  const pipelineKindOptions = computed(() => [
    { value: 'template', label: t('pipeline.kind.template') },
    { value: 'application', label: t('pipeline.kind.application') },
  ]);
  const pagination = reactive({ current: 1, pageSize: 20, total: 0 });
  const createOpen = ref(false);
  const editOpen = ref(false);
  const instantiateOpen = ref(false);
  const deleteOpen = ref(false);
  const selectedTemplate = ref<PipelineResp>();
  const editingPipeline = ref<PipelineResp>();
  const pendingDeleteId = ref('');
  const createForm = reactive({ name: '', description: '' });
  const createNameError = ref('');
  const createSubmitError = ref('');
  const deleteError = ref('');

  let loadRequestSeq = 0;
  let instantiateLoadSeq = 0;
  let active = true;

  const totalPages = computed(() => Math.ceil(pagination.total / pagination.pageSize));

  function resetDialogsAndSelections() {
    instantiateLoadSeq += 1;
    createOpen.value = false;
    editOpen.value = false;
    instantiateOpen.value = false;
    deleteOpen.value = false;
    selectedTemplate.value = undefined;
    editingPipeline.value = undefined;
    pendingDeleteId.value = '';
    createNameError.value = '';
    createSubmitError.value = '';
    deleteError.value = '';
  }

  async function fetchPipelines() {
    const requestSeq = ++loadRequestSeq;
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      pipelines.value = [];
      pagination.total = 0;
      loadError.value = '';
      loadStatus.value = 'idle';
      return;
    }
    loadStatus.value = 'loading';
    loadError.value = '';
    try {
      const response = await pipelineApi.list(projectId, {
        kind: kind.value || undefined,
        search: search.value.trim() || undefined,
        page: pagination.current,
        per_page: pagination.pageSize,
      });
      if (!active || requestSeq !== loadRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      pipelines.value = response.items;
      pagination.total = response.total;
      loadStatus.value = 'success';
    } catch (reason) {
      if (!active || requestSeq !== loadRequestSeq || projectStore.activeProjectId !== projectId) {
        return;
      }
      const message = reason instanceof Error ? reason.message : t('pipeline.toast.loadFailed');
      loadError.value = message;
      loadStatus.value = 'error';
      toast.error(message);
    }
  }

  function searchPipelines() {
    pagination.current = 1;
    void fetchPipelines();
  }

  function updatePipelineKind(value: string | number) {
    if (value !== '' && value !== 'template' && value !== 'application') {
      return;
    }
    kind.value = value;
    searchPipelines();
  }

  function goPage(page: number) {
    pagination.current = page;
    void fetchPipelines();
  }

  function changePageSize(pageSize: number) {
    pagination.pageSize = pageSize;
    pagination.current = 1;
    void fetchPipelines();
  }

  function openCreateDialog() {
    if (operating.value) {
      return;
    }
    Object.assign(createForm, { name: '', description: '' });
    createNameError.value = '';
    createSubmitError.value = '';
    createOpen.value = true;
  }

  function openEditDialog(pipeline: PipelineResp) {
    if (operating.value) {
      return;
    }
    editingPipeline.value = pipeline;
    editOpen.value = true;
  }

  function handlePipelineUpdated(updated: PipelineResp) {
    pipelines.value = pipelines.value.map((item) => (item.id === updated.id ? updated : item));
    editingPipeline.value = updated;
  }

  async function createTemplate() {
    if (operating.value) {
      return;
    }
    const trimmedName = createForm.name.trim();
    createNameError.value = trimmedName ? '' : t('pipeline.validation.templateNameRequired');
    createSubmitError.value = '';
    if (createNameError.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      createSubmitError.value = t('pipeline.selectProjectFirst');
      return;
    }
    localOperating.value = true;
    try {
      const pipeline = await pipelineApi.create(projectId, {
        kind: 'template',
        name: trimmedName,
        description: createForm.description,
        variable_declarations: [],
      });
      if (!active || projectStore.activeProjectId !== projectId) {
        return;
      }
      createOpen.value = false;
      toast.success(t('pipeline.toast.templateCreated'));
      await router.push(projectPath(projectId, `/pipeline/${pipeline.id}`));
    } catch (reason) {
      if (active && projectStore.activeProjectId === projectId) {
        createSubmitError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.createTemplateFailed');
      }
    } finally {
      if (active) {
        localOperating.value = false;
      }
    }
  }

  async function loadAndOpenInstantiate(templateId: string, requireTemplate = false) {
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      toast.error(t('pipeline.selectProjectFirst'));
      return;
    }
    const requestSeq = ++instantiateLoadSeq;
    localOperating.value = true;
    try {
      const detail = await pipelineApi.get(projectId, templateId);
      if (
        !active ||
        requestSeq !== instantiateLoadSeq ||
        projectStore.activeProjectId !== projectId
      ) {
        return;
      }
      if (requireTemplate && detail.kind !== 'template') {
        throw new Error(t('pipeline.validation.onlyTemplateCanInstantiate'));
      }
      selectedTemplate.value = detail;
      instantiateOpen.value = true;
    } catch (reason) {
      if (
        active &&
        requestSeq === instantiateLoadSeq &&
        projectStore.activeProjectId === projectId
      ) {
        toast.error(
          reason instanceof Error ? reason.message : t('pipeline.toast.loadTemplateFailed')
        );
      }
    } finally {
      if (active && requestSeq === instantiateLoadSeq) {
        localOperating.value = false;
      }
    }
  }

  function openInstantiateDialog(template: PipelineResp) {
    if (operating.value) {
      return;
    }
    void loadAndOpenInstantiate(template.id);
  }

  async function openInstantiationFromQuery(templateID: unknown) {
    const id = typeof templateID === 'string' ? templateID.trim() : '';
    if (!id || !projectStore.activeProjectId) {
      return;
    }
    try {
      await loadAndOpenInstantiate(id, true);
    } finally {
      if (active && route.query.instantiate !== undefined) {
        const query = { ...route.query };
        delete query.instantiate;
        await router.replace({ query });
      }
    }
  }

  async function handlePipelineInstantiated(pipeline: PipelineResp) {
    const projectId = projectStore.activeProjectId;
    if (!active || !projectId) {
      return;
    }
    await router.push(projectPath(projectId, `/pipeline/${pipeline.id}`));
  }

  async function openDeleteDialog(pipeline: PipelineResp) {
    if (operating.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    pendingDeleteId.value = pipeline.id;
    deleteError.value = '';
    (document.activeElement as HTMLElement)?.blur();
    await nextTick();
    if (active && projectStore.activeProjectId === projectId) {
      deleteOpen.value = true;
    }
  }

  async function deletePipeline() {
    if (operating.value) {
      return;
    }
    deleteError.value = '';
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      deleteError.value = t('pipeline.selectProjectFirst');
      return;
    }
    localOperating.value = true;
    try {
      await pipelineApi.delete(projectId, pendingDeleteId.value);
      if (!active || projectStore.activeProjectId !== projectId) {
        return;
      }
      toast.success(t('pipeline.toast.deleted'));
      deleteOpen.value = false;
      pendingDeleteId.value = '';
      if (pipelines.value.length === 1 && pagination.current > 1) {
        pagination.current -= 1;
      }
      await fetchPipelines();
    } catch (reason) {
      if (active && projectStore.activeProjectId === projectId) {
        deleteError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.deleteFailed');
      }
    } finally {
      if (active) {
        localOperating.value = false;
      }
    }
  }

  watch(
    () => route.query.instantiate,
    (templateID) => {
      void openInstantiationFromQuery(templateID);
    }
  );

  watch(
    () => projectStore.activeProjectId,
    (projectId) => {
      resetDialogsAndSelections();
      pipelines.value = [];
      pagination.current = 1;
      pagination.total = 0;
      void fetchPipelines();
      if (projectId && route.query.instantiate) {
        void openInstantiationFromQuery(route.query.instantiate);
      }
    },
    { immediate: true }
  );

  onUnmounted(() => {
    active = false;
    loadRequestSeq += 1;
    instantiateLoadSeq += 1;
  });
</script>
