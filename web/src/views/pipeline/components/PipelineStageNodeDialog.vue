<template>
  <AppDialog
    :open="open"
    :title="stage ? t('pipeline.stage.editTitle') : t('pipeline.stage.addTitle')"
    width-class="w-[min(760px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="submit">
      <div v-if="!stage" class="space-y-1.5">
        <label class="app-field-label block">
          {{ t('pipeline.fields.stage') }}
          <span class="text-destructive">*</span>
        </label>
        <ComboboxSelect
          v-model="form.source_template_stage_id"
          :options="stageTemplateOptions"
          :disabled="isBusy || templatesLoading"
          :placeholder="
            templatesLoading
              ? t('pipeline.placeholders.loadingStageTemplates')
              : t('pipeline.placeholders.selectStage')
          "
          :invalid="Boolean(errors.sourceTemplateStageId)"
          @update:model-value="selectStageTemplate"
        />
        <p v-if="errors.sourceTemplateStageId" class="app-field-error" role="alert">
          {{ errors.sourceTemplateStageId }}
        </p>
        <p v-if="templatesLoadError" class="app-field-error" role="alert">
          {{ templatesLoadError }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label for="pipeline-stage-sort-order" class="app-field-label block">
          {{ t('pipeline.fields.sortOrder') }}
        </label>
        <AppInput
          id="pipeline-stage-sort-order"
          v-model="form.sort_order"
          type="number"
          min="0"
          step="1"
          :disabled="isBusy"
          :class="errors.sortOrder ? 'app-input-error' : ''"
          :aria-invalid="errors.sortOrder ? 'true' : undefined"
          :aria-describedby="errors.sortOrder ? 'pipeline-stage-sort-order-error' : undefined"
          @input="errors.sortOrder = ''"
        />
        <p
          v-if="errors.sortOrder"
          id="pipeline-stage-sort-order-error"
          class="app-field-error"
          role="alert"
        >
          {{ errors.sortOrder }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label for="pipeline-stage-name" class="app-field-label block">
          {{ t('common.name') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="pipeline-stage-name"
          v-model="form.name"
          :disabled="isBusy"
          :class="errors.name ? 'app-input-error' : ''"
          :aria-invalid="errors.name ? 'true' : undefined"
          :aria-describedby="errors.name ? 'pipeline-stage-name-error' : undefined"
          @input="errors.name = ''"
        />
        <p v-if="errors.name" id="pipeline-stage-name-error" class="app-field-error" role="alert">
          {{ errors.name }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label for="pipeline-stage-description" class="app-field-label block">
          {{ t('pipeline.fields.description') }}
        </label>
        <AppInput id="pipeline-stage-description" v-model="form.description" :disabled="isBusy" />
      </div>
      <fieldset class="space-y-2">
        <legend class="app-field-label">{{ t('pipeline.fields.dependsOnStages') }}</legend>
        <label
          v-for="item in otherStages"
          :key="item.id"
          class="flex items-center gap-2 text-sm text-foreground"
        >
          <input
            v-model="form.depends_on"
            type="checkbox"
            :value="item.id"
            :disabled="isBusy"
            class="app-checkbox"
          />
          {{ item.name }}
        </label>
      </fieldset>
      <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>
    </form>
    <template #title-actions>
      <button
        v-if="stage?.latest_template_stage_version"
        type="button"
        class="app-button-warning shrink-0"
        :disabled="isBusy"
        @click="openTemplateUpdate"
      >
        {{
          t('pipeline.actions.updateToTemplateVersion', {
            version: stage.latest_template_stage_version,
          })
        }}
      </button>
    </template>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-disabled="!stage && (templatesLoading || Boolean(templatesLoadError))"
        @cancel="close"
        @confirm="submit"
      />
    </template>
  </AppDialog>

  <AppDialog
    :open="templateUpdateOpen"
    :title="t('pipeline.stage.templateUpdateTitle')"
    @update:open="handleTemplateUpdateOpenChange"
  >
    <AppLoadingState v-if="templateUpdateLoading" size="compact" />
    <div v-else-if="templateUpdatePreview" class="space-y-3">
      <div
        v-for="difference in templateUpdatePreview.differences"
        :key="difference.field"
        class="grid gap-2 border-b border-border pb-3 text-sm last:border-0"
      >
        <p class="font-medium text-foreground">
          {{ templateUpdateFieldLabel(difference.field) }}
        </p>
        <div class="grid gap-2 sm:grid-cols-2">
          <pre
            class="app-code-content whitespace-pre-wrap break-words rounded-md border border-border bg-background p-2.5 text-muted-foreground"
            >{{ difference.current }}</pre>
          <pre
            class="app-code-content whitespace-pre-wrap break-words rounded-md border border-border bg-background p-2.5 text-foreground"
            >{{ difference.target }}</pre>
        </div>
      </div>
      <p class="text-sm text-muted-foreground">{{ t('pipeline.stage.templateUpdateKeepHint') }}</p>
    </div>
    <p v-if="templateUpdateError" class="app-field-error mt-3" role="alert">
      {{ templateUpdateError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="t('pipeline.actions.updateAndSave')"
        :confirm-disabled="templateUpdateLoading || !templateUpdatePreview?.available"
        @cancel="closeTemplateUpdate"
        @confirm="applyTemplateUpdate"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { pipelineApi } from '@/api/pipeline/pipeline';
  import { pipelineStageApi } from '@/api/pipeline/pipeline_stage';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import ComboboxSelect, { type ComboboxOptionValue } from '@/components/ui/ComboboxSelect.vue';
  import { useToast } from '@/composables/useToast';
  import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
  import type {
    PipelineStageNodeResp,
    PipelineStageResp,
    PipelineStageTemplateUpdatePreviewResp,
  } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
  import { validateStageSortOrder } from '../pipelineVariables';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      projectId: string | null;
      pipelineId: string;
      orderedStages: PipelineStageNodeResp[];
      stage?: PipelineStageNodeResp;
      busy?: boolean;
    }>(),
    {
      stage: undefined,
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
    'update:busy': [busy: boolean];
    saved: [pipeline: PipelineResp];
    'refresh-requested': [];
  }>();

  const { t } = useI18n();
  const toast = useToast();
  const saving = ref(false);
  const templatesLoading = ref(false);
  const templatesLoadError = ref('');
  const stageTemplates = ref<PipelineStageResp[]>([]);
  const submitError = ref('');
  const form = reactive({
    source_template_stage_id: '',
    name: '',
    depends_on: [] as string[],
    sort_order: '0',
    description: '',
  });
  const errors = reactive({
    sourceTemplateStageId: '',
    name: '',
    sortOrder: '',
  });

  const templateUpdateOpen = ref(false);
  const templateUpdateLoading = ref(false);
  const templateUpdatePreview = ref<PipelineStageTemplateUpdatePreviewResp>();
  const templateUpdateError = ref('');

  let templatesRequestSeq = 0;
  let previewRequestSeq = 0;
  let active = true;

  const isBusy = computed(() => props.busy || saving.value);
  const otherStages = computed(() =>
    props.orderedStages.filter((item) => item.id !== props.stage?.id)
  );
  const stageTemplateOptions = computed(() =>
    stageTemplates.value.map((item) => ({
      value: item.id,
      label: `${item.name} v${item.version}`,
    }))
  );

  function resetDialogState() {
    templatesRequestSeq += 1;
    previewRequestSeq += 1;
    templatesLoading.value = false;
    templatesLoadError.value = '';
    submitError.value = '';
    templateUpdateOpen.value = false;
    templateUpdateLoading.value = false;
    templateUpdatePreview.value = undefined;
    templateUpdateError.value = '';
    Object.assign(errors, { sourceTemplateStageId: '', name: '', sortOrder: '' });
    if (props.stage) {
      Object.assign(form, {
        source_template_stage_id: props.stage.source_template_stage_id,
        name: props.stage.name,
        depends_on: [...props.stage.depends_on],
        sort_order: String(props.stage.sort_order),
        description: props.stage.description,
      });
      return;
    }
    Object.assign(form, {
      source_template_stage_id: '',
      name: '',
      depends_on: [],
      sort_order: String((props.orderedStages.at(-1)?.sort_order ?? 0) + 1),
      description: '',
    });
  }

  async function loadStageTemplates() {
    const projectId = props.projectId;
    if (!projectId) {
      templatesLoadError.value = t('pipeline.selectProjectFirst');
      return;
    }
    const requestSeq = ++templatesRequestSeq;
    templatesLoading.value = true;
    templatesLoadError.value = '';
    try {
      const response = await pipelineStageApi.list(projectId, { per_page: 100 });
      if (
        !active ||
        !props.open ||
        requestSeq !== templatesRequestSeq ||
        props.projectId !== projectId
      ) {
        return;
      }
      stageTemplates.value = response.items;
    } catch (reason) {
      if (
        !active ||
        !props.open ||
        requestSeq !== templatesRequestSeq ||
        props.projectId !== projectId
      ) {
        return;
      }
      templatesLoadError.value =
        reason instanceof Error ? reason.message : t('pipeline.toast.loadStageTemplatesFailed');
    } finally {
      if (active && requestSeq === templatesRequestSeq) {
        templatesLoading.value = false;
      }
    }
  }

  watch(
    () => [props.open, props.stage?.id, props.projectId, props.pipelineId] as const,
    ([open]) => {
      resetDialogState();
      if (open && !props.stage) {
        void loadStageTemplates();
      }
    },
    { immediate: true }
  );

  function selectStageTemplate(value: ComboboxOptionValue) {
    form.source_template_stage_id = String(value || '');
    errors.sourceTemplateStageId = '';
    const template = stageTemplates.value.find((item) => item.id === form.source_template_stage_id);
    if (!template) {
      return;
    }
    form.name = template.name;
    form.description = template.description;
    errors.name = '';
  }

  function close() {
    if (isBusy.value) {
      return;
    }
    emit('update:open', false);
  }

  function handleOpenChange(open: boolean) {
    if (!open) {
      close();
      return;
    }
    emit('update:open', true);
  }

  function closeTemplateUpdate() {
    if (isBusy.value) {
      return;
    }
    previewRequestSeq += 1;
    templateUpdateOpen.value = false;
    templateUpdateLoading.value = false;
    templateUpdatePreview.value = undefined;
    templateUpdateError.value = '';
  }

  function handleTemplateUpdateOpenChange(open: boolean) {
    if (!open) {
      closeTemplateUpdate();
      return;
    }
    templateUpdateOpen.value = true;
  }

  function templateUpdateFieldLabel(field: string) {
    const map: Record<string, string> = {
      name: t('pipeline.stage.templateUpdateFields.name'),
      image: t('pipeline.stage.templateUpdateFields.image'),
      script: t('pipeline.stage.templateUpdateFields.script'),
      description: t('pipeline.stage.templateUpdateFields.description'),
      artifacts: t('pipeline.stage.templateUpdateFields.artifacts'),
    };
    return map[field] || field;
  }

  async function openTemplateUpdate() {
    const stage = props.stage;
    const projectId = props.projectId;
    if (!stage || !projectId || isBusy.value) {
      return;
    }
    const requestSeq = ++previewRequestSeq;
    templateUpdateOpen.value = true;
    templateUpdateLoading.value = true;
    templateUpdatePreview.value = undefined;
    templateUpdateError.value = '';
    try {
      const preview = await pipelineApi.previewStageTemplateUpdate(
        projectId,
        props.pipelineId,
        stage.id
      );
      if (
        !active ||
        !templateUpdateOpen.value ||
        requestSeq !== previewRequestSeq ||
        props.projectId !== projectId
      ) {
        return;
      }
      if (!preview.available) {
        templateUpdateOpen.value = false;
        toast.error(t('pipeline.stage.templateUpdateNoUpdate'));
        emit('refresh-requested');
        return;
      }
      templateUpdatePreview.value = preview;
    } catch (reason) {
      if (!active || requestSeq !== previewRequestSeq || props.projectId !== projectId) {
        return;
      }
      templateUpdateOpen.value = false;
      toast.error(
        reason instanceof Error ? reason.message : t('pipeline.toast.loadTemplateUpdateFailed')
      );
    } finally {
      if (active && requestSeq === previewRequestSeq) {
        templateUpdateLoading.value = false;
      }
    }
  }

  async function applyTemplateUpdate() {
    const preview = templateUpdatePreview.value;
    const stage = props.stage;
    const projectId = props.projectId;
    if (!preview || !stage || !projectId || isBusy.value) {
      return;
    }
    templateUpdateError.value = '';
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await pipelineApi.updateStageTemplate(projectId, props.pipelineId, stage.id, {
        expected_source_template_stage_version: preview.expected_source_template_stage_version,
        target_template_stage_version: preview.target_template_stage_version,
      });
      if (!active) {
        return;
      }
      templateUpdateOpen.value = false;
      emit('saved', updated);
      emit('update:open', false);
      toast.success(t('pipeline.toast.stageTemplateUpdated'));
    } catch (reason) {
      if (active) {
        templateUpdateError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.updateStageTemplateFailed');
        emit('refresh-requested');
      }
    } finally {
      if (active) {
        saving.value = false;
        emit('update:busy', false);
      }
    }
  }

  async function submit() {
    if (
      isBusy.value ||
      (!props.stage && (templatesLoading.value || Boolean(templatesLoadError.value)))
    ) {
      return;
    }
    const sortOrderResult = validateStageSortOrder(form.sort_order);
    errors.sourceTemplateStageId =
      !props.stage && !form.source_template_stage_id ? t('pipeline.validation.stageRequired') : '';
    errors.name = form.name.trim() ? '' : t('pipeline.validation.stageNameRequired');
    errors.sortOrder = sortOrderResult.error ? t(sortOrderResult.error) : '';
    submitError.value = '';
    if (
      errors.sourceTemplateStageId ||
      errors.name ||
      !sortOrderResult.valid ||
      sortOrderResult.value === undefined
    ) {
      return;
    }
    const projectId = props.projectId;
    if (!projectId) {
      submitError.value = t('pipeline.selectProjectFirst');
      return;
    }
    const sortOrder = sortOrderResult.value;
    const trimmedName = form.name.trim();
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = props.stage
        ? await pipelineApi.updateStage(projectId, props.pipelineId, props.stage.id, {
            name: trimmedName,
            depends_on: { items: [...form.depends_on] },
            sort_order: sortOrder,
            description: form.description,
          })
        : await pipelineApi.importStage(projectId, props.pipelineId, {
            source_template_stage_id: form.source_template_stage_id,
            name: trimmedName,
            description: form.description,
            depends_on: [...form.depends_on],
            sort_order: sortOrder,
          });
      if (!active) {
        return;
      }
      emit('saved', updated);
      emit('update:open', false);
      toast.success(t('pipeline.toast.stageSaved'));
    } catch (reason) {
      if (active) {
        submitError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.saveStageFailed');
      }
    } finally {
      if (active) {
        saving.value = false;
        emit('update:busy', false);
      }
    }
  }

  onUnmounted(() => {
    active = false;
    templatesRequestSeq += 1;
    previewRequestSeq += 1;
  });
</script>
