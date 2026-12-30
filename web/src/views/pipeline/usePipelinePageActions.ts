import { computed, nextTick, reactive, ref, type Ref } from 'vue';
import type { RouteLocationNormalizedLoaded, Router } from 'vue-router';
import { pipelineApi } from '@/api/pipeline/pipeline';
import type { useToast } from '@/composables/useToast';
import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
import { projectPath } from '@/router/projectScope';

export interface UsePipelinePageActionsOptions {
  projectId: () => string | null;
  pipelines: Ref<PipelineResp[]>;
  pagination: { current: number; pageSize: number; total: number };
  isActive: () => boolean;
  fetchPipelines: () => Promise<void>;
  route: RouteLocationNormalizedLoaded;
  router: Router;
  t: (key: string) => string;
  toast: ReturnType<typeof useToast>;
}

export function usePipelinePageActions(options: UsePipelinePageActionsOptions) {
  const {
    projectId: getProjectId,
    pipelines,
    pagination,
    isActive,
    fetchPipelines,
    route,
    router,
    t,
    toast,
  } = options;

  const localOperating = ref(false);
  const editBusy = ref(false);
  const instantiateBusy = ref(false);
  const operating = computed(() => localOperating.value || editBusy.value || instantiateBusy.value);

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

  let instantiateLoadSeq = 0;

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
    const projectId = getProjectId();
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
      if (!isActive() || getProjectId() !== projectId) {
        return;
      }
      createOpen.value = false;
      toast.success(t('pipeline.toast.templateCreated'));
      await router.push(projectPath(projectId, `/pipeline/${pipeline.id}`));
    } catch (reason) {
      if (isActive() && getProjectId() === projectId) {
        createSubmitError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.createTemplateFailed');
      }
    } finally {
      if (isActive()) {
        localOperating.value = false;
      }
    }
  }

  async function loadAndOpenInstantiate(templateId: string, requireTemplate = false) {
    const projectId = getProjectId();
    if (!projectId) {
      toast.error(t('pipeline.selectProjectFirst'));
      return;
    }
    const requestSeq = ++instantiateLoadSeq;
    localOperating.value = true;
    try {
      const detail = await pipelineApi.get(projectId, templateId);
      if (!isActive() || requestSeq !== instantiateLoadSeq || getProjectId() !== projectId) {
        return;
      }
      if (requireTemplate && detail.kind !== 'template') {
        throw new Error(t('pipeline.validation.onlyTemplateCanInstantiate'));
      }
      selectedTemplate.value = detail;
      instantiateOpen.value = true;
    } catch (reason) {
      if (isActive() && requestSeq === instantiateLoadSeq && getProjectId() === projectId) {
        toast.error(
          reason instanceof Error ? reason.message : t('pipeline.toast.loadTemplateFailed')
        );
      }
    } finally {
      if (isActive() && requestSeq === instantiateLoadSeq) {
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
    if (!id || !getProjectId()) {
      return;
    }
    try {
      await loadAndOpenInstantiate(id, true);
    } finally {
      if (isActive() && route.query.instantiate !== undefined) {
        const query = { ...route.query };
        delete query.instantiate;
        await router.replace({ query });
      }
    }
  }

  async function handlePipelineInstantiated(pipeline: PipelineResp) {
    const projectId = getProjectId();
    if (!isActive() || !projectId) {
      return;
    }
    await router.push(projectPath(projectId, `/pipeline/${pipeline.id}`));
  }

  async function openDeleteDialog(pipeline: PipelineResp) {
    if (operating.value) {
      return;
    }
    const projectId = getProjectId();
    pendingDeleteId.value = pipeline.id;
    deleteError.value = '';
    (document.activeElement as HTMLElement)?.blur();
    await nextTick();
    if (isActive() && getProjectId() === projectId) {
      deleteOpen.value = true;
    }
  }

  async function deletePipeline() {
    if (operating.value) {
      return;
    }
    deleteError.value = '';
    const projectId = getProjectId();
    if (!projectId) {
      deleteError.value = t('pipeline.selectProjectFirst');
      return;
    }
    localOperating.value = true;
    try {
      await pipelineApi.delete(projectId, pendingDeleteId.value);
      if (!isActive() || getProjectId() !== projectId) {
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
      if (isActive() && getProjectId() === projectId) {
        deleteError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.deleteFailed');
      }
    } finally {
      if (isActive()) {
        localOperating.value = false;
      }
    }
  }

  function disposeActions() {
    instantiateLoadSeq += 1;
  }

  return {
    editBusy,
    instantiateBusy,
    operating,
    createOpen,
    editOpen,
    instantiateOpen,
    deleteOpen,
    selectedTemplate,
    editingPipeline,
    createForm,
    createNameError,
    createSubmitError,
    deleteError,
    resetDialogsAndSelections,
    openCreateDialog,
    openEditDialog,
    handlePipelineUpdated,
    createTemplate,
    openInstantiateDialog,
    openInstantiationFromQuery,
    handlePipelineInstantiated,
    openDeleteDialog,
    deletePipeline,
    disposeActions,
  };
}
