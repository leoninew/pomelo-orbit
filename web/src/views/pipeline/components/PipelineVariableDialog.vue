<template>
  <AppDialog :open="open" :title="dialogTitle" @update:open="handleOpenChange">
    <form class="space-y-4" novalidate @submit.prevent="submit">
      <div class="space-y-1.5">
        <label for="pipeline-variable-name" class="app-field-label block">
          {{ t('pipeline.fields.variableName') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="pipeline-variable-name"
          v-model="form.name"
          :disabled="isBusy || mode !== 'add'"
          :class="nameError ? 'app-input-error' : ''"
          :aria-invalid="nameError ? 'true' : undefined"
          :aria-describedby="nameError ? 'pipeline-variable-name-error' : undefined"
          @input="nameError = ''"
        />
        <p v-if="nameError" id="pipeline-variable-name-error" class="app-field-error" role="alert">
          {{ nameError }}
        </p>
      </div>
      <label class="flex items-center gap-2 text-sm text-foreground">
        <input v-model="form.secret" type="checkbox" class="app-checkbox" :disabled="isBusy" />
        {{ t('pipeline.fields.secretVariable') }}
      </label>
      <div class="space-y-1.5">
        <label for="pipeline-variable-description" class="app-field-label block">
          {{ t('pipeline.fields.description') }}
        </label>
        <AppInput
          id="pipeline-variable-description"
          v-model="form.description"
          :disabled="isBusy"
        />
      </div>
      <div class="space-y-1.5">
        <label for="pipeline-variable-value" class="app-field-label block">
          {{ t('pipeline.fields.currentValue') }}
        </label>
        <AppInput
          id="pipeline-variable-value"
          v-model="form.value"
          :type="form.secret ? 'password' : 'text'"
          :disabled="isBusy"
        />
        <p v-if="originalHint" class="app-field-hint">{{ originalHint }}</p>
      </div>
      <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>
    </form>
    <template #footer>
      <AppDialogActions :busy="isBusy" @cancel="close" @confirm="submit" />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { pipelineApi } from '@/api/pipeline/pipeline';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import { useToast } from '@/composables/useToast';
  import type { VariableDeclarationReq, VariableResp } from '@/gen/proto/orbit/v1/common/common';
  import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
  import {
    activeVariableConfiguration,
    editableVariableConfiguration,
    effectiveVariableValue,
  } from '@/utils/variableDeclaration';
  import {
    displayVariableValue,
    formatOriginalVariableHint,
    pipelineVariableRequestsWith,
  } from '../pipelineVariables';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      projectId: string | null;
      pipelineId: string;
      existingVariables: VariableDeclarationReq[];
      mode: 'add' | 'edit' | 'override';
      targetVariable?: VariableResp;
      busy?: boolean;
    }>(),
    {
      targetVariable: undefined,
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
    'update:busy': [busy: boolean];
    saved: [pipeline: PipelineResp];
  }>();

  const { t } = useI18n();
  const toast = useToast();
  const saving = ref(false);
  const nameError = ref('');
  const submitError = ref('');
  const originalHint = ref('');
  const form = reactive({
    name: '',
    value: '',
    description: '',
    secret: false,
    stageId: '',
  });
  let active = true;

  const isBusy = computed(() => props.busy || saving.value);
  const dialogTitle = computed(() =>
    props.mode === 'edit'
      ? t('pipeline.variableDialog.editTitle')
      : props.mode === 'override'
        ? t('pipeline.variableDialog.overrideTitle')
        : t('pipeline.variableDialog.addTitle')
  );

  function syncForm() {
    nameError.value = '';
    submitError.value = '';
    originalHint.value = '';
    if (props.mode === 'edit' && props.targetVariable) {
      const configuration = editableVariableConfiguration(props.targetVariable);
      Object.assign(form, {
        name: props.targetVariable.name,
        value: displayVariableValue(effectiveVariableValue(configuration)),
        description: configuration?.description || '',
        secret: configuration?.secret || false,
        stageId: props.targetVariable.stage_binding?.stage_id || '',
      });
      originalHint.value = formatOriginalVariableHint(props.targetVariable, t);
      return;
    }
    if (props.mode === 'override' && props.targetVariable) {
      const configuration = activeVariableConfiguration(props.targetVariable);
      Object.assign(form, {
        name: props.targetVariable.name,
        value: displayVariableValue(effectiveVariableValue(configuration)),
        description: configuration?.description || '',
        secret: configuration?.secret || false,
        stageId: props.targetVariable.stage_binding?.stage_id || '',
      });
      originalHint.value = formatOriginalVariableHint(props.targetVariable, t);
      return;
    }
    Object.assign(form, {
      name: '',
      value: '',
      description: '',
      secret: false,
      stageId: '',
    });
  }

  watch(
    () => [props.open, props.mode, props.targetVariable] as const,
    () => {
      syncForm();
    },
    { immediate: true }
  );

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

  async function submit() {
    if (isBusy.value) {
      return;
    }
    const name = form.name.trim();
    nameError.value = !name
      ? t('pipeline.validation.variableNameRequired')
      : props.mode === 'add' &&
          props.existingVariables.some(
            (variable) => variable.name === name && variable.stage_id === form.stageId
          )
        ? t('pipeline.validation.variableNameExists')
        : '';
    submitError.value = '';
    if (nameError.value) {
      return;
    }
    const projectId = props.projectId;
    if (!projectId) {
      submitError.value = t('pipeline.selectProjectFirst');
      return;
    }
    const variable: VariableDeclarationReq = {
      name,
      description: form.description.trim(),
      default: undefined,
      value: form.value,
      secret: form.secret,
      source: 'pipeline_custom',
      editable: true,
      stage_id: form.stageId,
    };
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await pipelineApi.update(projectId, props.pipelineId, {
        variable_declarations: {
          items: pipelineVariableRequestsWith(props.existingVariables, variable),
        },
      });
      if (!active) {
        return;
      }
      emit('saved', updated);
      emit('update:open', false);
      toast.success(
        props.mode === 'edit'
          ? t('pipeline.variableDialog.updated')
          : props.mode === 'override'
            ? t('pipeline.variableDialog.overridden')
            : t('pipeline.variableDialog.added')
      );
    } catch (reason) {
      if (active) {
        submitError.value =
          reason instanceof Error ? reason.message : t('pipeline.variableDialog.saveFailed');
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
  });
</script>
