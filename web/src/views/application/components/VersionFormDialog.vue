<template>
  <AppDialog
    :open="open"
    :title="
      isEdit
        ? t('application.versionDetail.dialog.editBasic')
        : t('application.detail.dialog.createVersion')
    "
    :width-class="isEdit ? 'w-[min(480px,calc(100vw-32px))]' : 'w-[min(420px,calc(100vw-32px))]'"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="submit">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="space-y-1.5">
        <label for="version-form-label" class="app-field-label block">
          {{ t('application.detail.fields.versionLabel') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="version-form-label"
          v-model="form.label"
          type="text"
          :class="labelError ? 'app-input-error' : ''"
          :placeholder="t('application.detail.placeholders.versionLabel')"
          :aria-invalid="labelError ? 'true' : undefined"
          :aria-describedby="labelError ? 'version-form-label-error' : undefined"
          @input="labelError = ''"
        />
        <p v-if="labelError" id="version-form-label-error" class="app-field-error" role="alert">
          {{ labelError }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label for="version-form-note" class="app-field-label block">
          {{ t('application.detail.fields.note') }}
        </label>
        <AppInput
          id="version-form-note"
          v-model="form.note"
          type="text"
          :placeholder="t('application.detail.placeholders.note')"
        />
      </div>
      <p v-if="submitError" class="app-field-error" role="alert">
        {{ submitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="isEdit ? t('common.save') : t('common.create')"
        @cancel="close"
        @confirm="submit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import { useToast } from '@/composables/useToast';
  import type { VersionResp } from '@/gen/proto/orbit/v1/application/version';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      projectId: string | null;
      applicationId?: string;
      version?: VersionResp;
      busy?: boolean;
    }>(),
    {
      applicationId: '',
      version: undefined,
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
    'update:busy': [busy: boolean];
    created: [version: VersionResp];
    updated: [version: VersionResp];
  }>();

  const { t } = useI18n();
  const toast = useToast();

  const saving = ref(false);
  const labelError = ref('');
  const submitError = ref('');
  const form = reactive({
    label: '',
    note: '',
  });

  const isEdit = computed(() => Boolean(props.version));
  const isBusy = computed(() => saving.value || props.busy);

  watch(
    () => [props.open, props.version] as const,
    ([open, version]) => {
      labelError.value = '';
      submitError.value = '';
      if (open) {
        form.label = version?.label ?? '';
        form.note = version?.note ?? '';
      }
    },
    { immediate: true }
  );

  function close() {
    if (!saving.value) {
      emit('update:open', false);
    }
  }

  function handleOpenChange(openValue: boolean) {
    if (!openValue) {
      close();
    }
  }

  async function submit() {
    if (isBusy.value) {
      return;
    }
    submitError.value = '';
    const label = form.label.trim();
    const note = form.note.trim();
    labelError.value = label ? '' : t('application.validation.versionLabelRequired');
    if (labelError.value) {
      return;
    }
    if (!props.projectId) {
      submitError.value = t('application.toast.selectProjectRequired');
      return;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      if (props.version) {
        const updated = await applicationApi.updateVersion(props.projectId, props.version.id, {
          label,
          note,
        });
        emit('updated', updated);
        emit('update:open', false);
        toast.success(t('application.toast.updateSuccess'));
      } else {
        if (!props.applicationId) {
          return;
        }
        const created = await applicationApi.createVersion(props.projectId, props.applicationId, {
          application_id: props.applicationId,
          label,
          note: note || undefined,
          components: [],
        });
        emit('created', created);
        emit('update:open', false);
        toast.success(t('application.toast.createVersionSuccess'));
      }
    } catch (error) {
      submitError.value =
        error instanceof Error
          ? error.message
          : t(props.version ? 'application.toast.updateFailed' : 'application.toast.saveFailed');
    } finally {
      saving.value = false;
      emit('update:busy', false);
    }
  }
</script>
