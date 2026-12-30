<template>
  <AppDialog :open="open" :title="t('pipeline.editPipelineTitle')" @update:open="handleOpenChange">
    <form class="space-y-4" novalidate @submit.prevent="save">
      <div class="space-y-1.5">
        <label for="pipeline-edit-name" class="app-field-label block">
          {{ t('common.name') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="pipeline-edit-name"
          v-model="form.name"
          :disabled="isBusy"
          :class="nameError ? 'app-input-error' : ''"
          :aria-invalid="nameError ? 'true' : undefined"
          :aria-describedby="nameError ? 'pipeline-edit-name-error' : undefined"
          @input="nameError = ''"
        />
        <p v-if="nameError" id="pipeline-edit-name-error" class="app-field-error" role="alert">
          {{ nameError }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label for="pipeline-edit-description" class="app-field-label block">
          {{ t('pipeline.fields.description') }}
        </label>
        <AppInput id="pipeline-edit-description" v-model="form.description" :disabled="isBusy" />
      </div>
      <div v-if="showApplicationField" class="space-y-1.5">
        <label class="app-field-label block">{{ t('pipeline.fields.application') }}</label>
        <ComboboxSelect
          v-model="form.applicationId"
          :options="applicationOptions"
          :disabled="isBusy || !canBindApplication || applicationsLoading"
          :placeholder="
            applicationsLoading
              ? t('pipeline.placeholders.loadingApplications')
              : canBindApplication
                ? t('pipeline.fields.optional')
                : t('pipeline.fields.unbound')
          "
        />
        <p v-if="applicationsLoadError" class="app-field-error" role="alert">
          {{ applicationsLoadError }}
        </p>
      </div>
      <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-disabled="applicationsLoading || Boolean(applicationsLoadError)"
        @cancel="close"
        @confirm="save"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import { pipelineApi } from '@/api/pipeline/pipeline';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import ComboboxSelect from '@/components/ui/ComboboxSelect.vue';
  import { useToast } from '@/composables/useToast';
  import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
  import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
  import { canPipelineBindApplication } from '../pipelineVariables';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      projectId: string | null;
      pipeline?: PipelineResp;
      busy?: boolean;
    }>(),
    {
      pipeline: undefined,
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
  const applicationsLoading = ref(false);
  const applications = ref<ApplicationResp[]>([]);
  const nameError = ref('');
  const applicationsLoadError = ref('');
  const submitError = ref('');
  const form = reactive({
    name: '',
    description: '',
    applicationId: '',
  });

  let loadRequestSeq = 0;
  let active = true;

  const isBusy = computed(() => props.busy || saving.value);
  const canBindApplication = computed(() => canPipelineBindApplication(props.pipeline));
  const showApplicationField = computed(() =>
    Boolean(
      props.pipeline?.kind === 'application' &&
      (props.pipeline.application_id || canBindApplication.value)
    )
  );
  const applicationOptions = computed(() => {
    const options = applications.value.map((application) => ({
      value: application.id,
      label: application.name,
    }));
    const currentId = props.pipeline?.application_id;
    const currentName = props.pipeline?.application_name;
    if (currentId && !options.some((option) => option.value === currentId)) {
      options.unshift({ value: currentId, label: currentName || currentId });
    }
    return options;
  });

  function resetDialogState() {
    loadRequestSeq += 1;
    applicationsLoading.value = false;
    applications.value = [];
    nameError.value = '';
    applicationsLoadError.value = '';
    submitError.value = '';
    form.name = props.pipeline?.name || '';
    form.description = props.pipeline?.description || '';
    form.applicationId = props.pipeline?.application_id || '';
  }

  async function loadApplications() {
    const projectId = props.projectId;
    if (!projectId || !canBindApplication.value) {
      return;
    }
    const requestSeq = ++loadRequestSeq;
    applicationsLoading.value = true;
    applicationsLoadError.value = '';
    try {
      const page = await applicationApi.list(projectId, { per_page: 100 });
      if (
        !active ||
        !props.open ||
        requestSeq !== loadRequestSeq ||
        props.projectId !== projectId
      ) {
        return;
      }
      applications.value = page.items;
    } catch (reason) {
      if (
        !active ||
        !props.open ||
        requestSeq !== loadRequestSeq ||
        props.projectId !== projectId
      ) {
        return;
      }
      applicationsLoadError.value =
        reason instanceof Error ? reason.message : t('pipeline.toast.loadApplicationsFailed');
    } finally {
      if (active && requestSeq === loadRequestSeq) {
        applicationsLoading.value = false;
      }
    }
  }

  watch(
    () => [props.open, props.pipeline?.id, props.projectId] as const,
    ([open]) => {
      resetDialogState();
      if (open && props.pipeline && canBindApplication.value) {
        void loadApplications();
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

  async function save() {
    if (isBusy.value || applicationsLoading.value || applicationsLoadError.value) {
      return;
    }
    const pipeline = props.pipeline;
    if (!pipeline) {
      return;
    }
    const trimmedName = form.name.trim();
    nameError.value = trimmedName ? '' : t('pipeline.validation.pipelineNameRequired');
    submitError.value = '';
    if (nameError.value) {
      return;
    }
    const projectId = props.projectId;
    if (!projectId) {
      submitError.value = t('pipeline.selectProjectFirst');
      return;
    }
    const payload: {
      name: string;
      description: string;
      application_id?: string;
    } = {
      name: trimmedName,
      description: form.description,
    };
    if (canBindApplication.value && form.applicationId) {
      payload.application_id = form.applicationId;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await pipelineApi.update(projectId, pipeline.id, payload);
      if (!active) {
        return;
      }
      emit('saved', updated);
      emit('update:open', false);
      toast.success(t('pipeline.toast.infoSaved'));
    } catch (reason) {
      if (active) {
        submitError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.saveFailed');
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
    loadRequestSeq += 1;
  });
</script>
