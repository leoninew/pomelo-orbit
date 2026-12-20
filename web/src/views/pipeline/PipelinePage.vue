<template>
  <div class="space-y-6">
    <div class="app-toolbar-scroll">
      <div class="app-toolbar-row">
        <SelectControl
          :model-value="kind"
          :options="pipelineKindOptions"
          placeholder="筛选流水线类型"
          width-class="w-40 shrink-0"
          @update:model-value="updatePipelineKind"
        />
        <SearchControl
          v-model="search"
          placeholder="搜索流水线"
          :loading="loadStatus === 'loading'"
          class="shrink-0"
          @search="searchPipelines"
        />
        <button
          class="app-button-primary ml-auto shrink-0"
          :disabled="operating"
          @click="openCreateDialog"
        >
          <Plus class="size-4" />
          新建模板
        </button>
      </div>
    </div>

    <div class="app-list-surface">
      <AppLoadingState v-if="loadStatus === 'loading'" />
      <p v-else-if="loadStatus === 'error'" class="py-16 text-center text-sm text-destructive">
        {{ loadError || '加载流水线失败' }}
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
              <th>名称</th>
              <th>类型</th>
              <th>代码仓库</th>
              <th>应用</th>
              <th>版本</th>
              <th>更新时间</th>
              <th>操作</th>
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
                  {{ pipeline.kind === 'template' ? '模板' : '应用' }}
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
                <span v-else class="text-muted-foreground">未绑定</span>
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
                <span v-else class="text-muted-foreground">未绑定</span>
              </td>
              <td>
                <AppBadge>v{{ pipeline.version }}</AppBadge>
              </td>
              <td class="whitespace-nowrap text-foreground">
                <AppTableTime :time="pipeline.updated_at" />
              </td>
              <td class="app-table-actions">
                <div class="flex items-center gap-3 whitespace-nowrap">
                  <button class="app-link" :disabled="operating" @click="openEditDialog(pipeline)">
                    编辑
                  </button>
                  <button
                    v-if="pipeline.kind === 'template'"
                    class="app-link"
                    :disabled="operating"
                    @click="openInstantiateDialog(pipeline)"
                  >
                    复用
                  </button>
                  <button
                    class="app-link-danger"
                    :disabled="operating"
                    @click="openDeleteDialog(pipeline)"
                  >
                    删除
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

  <AppDialog v-model:open="createOpen" title="创建流水线模板">
    <form class="space-y-4" @submit.prevent="createTemplate">
      <div class="space-y-1.5">
        <label for="pipeline-create-name" class="app-field-label block">
          名称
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
        <label for="pipeline-create-description" class="app-field-label block">说明</label>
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
    title="确认删除"
    width-class="w-[min(420px,calc(100vw-32px))]"
  >
    <p class="text-sm text-foreground">确定要删除这个流水线吗？此操作不可恢复。</p>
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
  const pipelineKindOptions = [
    { value: 'template', label: '模板' },
    { value: 'application', label: '应用' },
  ];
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
      const message = reason instanceof Error ? reason.message : '加载流水线失败';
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
    createNameError.value = trimmedName ? '' : '请输入模板名称';
    createSubmitError.value = '';
    if (createNameError.value) {
      return;
    }
    const projectId = projectStore.activeProjectId;
    if (!projectId) {
      createSubmitError.value = '请先选择项目';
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
      if (!active) {
        return;
      }
      createOpen.value = false;
      toast.success('模板已创建');
      await router.push(projectPath(projectId, `/pipeline/${pipeline.id}`));
    } catch (reason) {
      if (active) {
        createSubmitError.value = reason instanceof Error ? reason.message : '创建模板失败';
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
      toast.error('请先选择项目');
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
        throw new Error('只能从模板创建应用流水线');
      }
      selectedTemplate.value = detail;
      instantiateOpen.value = true;
    } catch (reason) {
      if (
        active &&
        requestSeq === instantiateLoadSeq &&
        projectStore.activeProjectId === projectId
      ) {
        toast.error(reason instanceof Error ? reason.message : '加载模板失败');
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
    pendingDeleteId.value = pipeline.id;
    deleteError.value = '';
    (document.activeElement as HTMLElement)?.blur();
    await nextTick();
    if (active) {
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
      deleteError.value = '请先选择项目';
      return;
    }
    localOperating.value = true;
    try {
      await pipelineApi.delete(projectId, pendingDeleteId.value);
      if (!active) {
        return;
      }
      toast.success('流水线已删除');
      deleteOpen.value = false;
      pendingDeleteId.value = '';
      if (pipelines.value.length === 1 && pagination.current > 1) {
        pagination.current -= 1;
      }
      await fetchPipelines();
    } catch (reason) {
      if (active) {
        deleteError.value = reason instanceof Error ? reason.message : '删除流水线失败';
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
