<template>
  <AppDialog :open="open" :title="t('pipeline.runDialog.title')" @update:open="handleOpenChange">
    <AppLoadingState v-if="loading" size="compact" />
    <form v-else class="space-y-4" novalidate @submit.prevent="submit">
      <div class="space-y-1.5">
        <label for="pipeline-run-repository-ref" class="app-field-label block">
          {{ t('pipeline.fields.repositoryRef') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="pipeline-run-repository-ref"
          v-model="repositoryRef"
          :disabled="isBusy"
          :class="fieldError ? 'app-input-error' : ''"
          :aria-describedby="fieldError ? 'pipeline-run-repository-ref-error' : undefined"
          :aria-invalid="fieldError ? 'true' : undefined"
          @input="fieldError = ''"
        />
        <p
          v-if="fieldError"
          id="pipeline-run-repository-ref-error"
          class="app-field-error"
          role="alert"
        >
          {{ fieldError }}
        </p>
      </div>
      <p v-if="loadError" class="app-field-error" role="alert">{{ loadError }}</p>
      <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-disabled="loading || Boolean(loadError)"
        @cancel="close"
        @confirm="submit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { pipelineRunApi } from '@/api/pipeline_run/pipeline_run';
  import { repositoryApi } from '@/api/repository/repository';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import { useToast } from '@/composables/useToast';
  import { ensureProjectExecutionReady } from '@/router/projectReadiness';
  import { effectiveVariableValue } from '@/utils/variableDeclaration';
  import { displayVariableValue } from '../pipelineVariables';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      projectId: string | null;
      pipelineId: string;
      repositoryId?: string;
      busy?: boolean;
    }>(),
    {
      repositoryId: '',
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
    'update:busy': [busy: boolean];
    triggered: [runId: string];
  }>();

  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();
  const saving = ref(false);
  const loading = ref(false);
  const repositoryRef = ref('');
  const fieldError = ref('');
  const loadError = ref('');
  const submitError = ref('');

  let requestSeq = 0;
  let active = true;

  const isBusy = computed(() => props.busy || saving.value);

  function resetDialogState() {
    requestSeq += 1;
    loading.value = false;
    repositoryRef.value = '';
    fieldError.value = '';
    loadError.value = '';
    submitError.value = '';
  }

  async function loadRepositoryRef() {
    const projectId = props.projectId;
    const repositoryId = props.repositoryId;
    if (!projectId || !repositoryId) {
      return;
    }
    const seq = ++requestSeq;
    loading.value = true;
    loadError.value = '';
    try {
      const repository = await repositoryApi.get(projectId, repositoryId);
      if (
        !active ||
        !props.open ||
        seq !== requestSeq ||
        props.projectId !== projectId ||
        props.repositoryId !== repositoryId
      ) {
        return;
      }
      const refVar = repository.variables.find((variable) => variable.name === 'repository_ref');
      repositoryRef.value = displayVariableValue(effectiveVariableValue(refVar?.configuration));
    } catch (reason) {
      if (
        !active ||
        !props.open ||
        seq !== requestSeq ||
        props.projectId !== projectId ||
        props.repositoryId !== repositoryId
      ) {
        return;
      }
      loadError.value =
        reason instanceof Error ? reason.message : t('pipeline.runDialog.loadRefFailed');
    } finally {
      if (active && seq === requestSeq) {
        loading.value = false;
      }
    }
  }

  watch(
    () => [props.open, props.projectId, props.pipelineId, props.repositoryId] as const,
    ([open]) => {
      resetDialogState();
      if (open) {
        void loadRepositoryRef();
      }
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
    if (isBusy.value || loading.value || loadError.value) {
      return;
    }
    const refValue = repositoryRef.value.trim();
    fieldError.value = refValue ? '' : t('pipeline.validation.repositoryRefRequired');
    submitError.value = '';
    if (fieldError.value) {
      return;
    }
    const projectId = props.projectId;
    if (!projectId) {
      submitError.value = t('pipeline.selectProjectFirst');
      return;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      if (!(await ensureProjectExecutionReady(projectId, router, 'ci'))) {
        return;
      }
      const run = await pipelineRunApi.trigger(projectId, props.pipelineId, {
        repository_ref: refValue,
      });
      if (!active) {
        return;
      }
      emit('update:open', false);
      toast.success(t('pipeline.runDialog.triggered'));
      emit('triggered', run.id);
    } catch (reason) {
      if (active) {
        submitError.value =
          reason instanceof Error ? reason.message : t('pipeline.runDialog.triggerFailed');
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
    requestSeq += 1;
  });
</script>
