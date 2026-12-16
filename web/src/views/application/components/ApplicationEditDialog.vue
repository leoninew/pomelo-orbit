<template>
  <AppDialog
    :open="open"
    :title="t('application.detail.dialog.editApplication')"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="submit">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="space-y-1.5">
        <label for="application-edit-name" class="app-field-label block">
          {{ t('common.name') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="application-edit-name"
          v-model="form.name"
          type="text"
          :class="nameError ? 'app-input-error' : ''"
          :aria-invalid="nameError ? 'true' : undefined"
          :aria-describedby="nameError ? 'application-edit-name-error' : undefined"
          @input="nameError = ''"
        />
        <p v-if="nameError" id="application-edit-name-error" class="app-field-error" role="alert">
          {{ nameError }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label for="application-edit-code" class="app-field-label block">
          {{ t('application.code') }}
        </label>
        <AppInput id="application-edit-code" :model-value="form.code" type="text" disabled />
      </div>
      <p v-if="submitError" class="app-field-error" role="alert">
        {{ submitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="t('common.save')"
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
  import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      application: ApplicationResp | undefined;
      projectId: string | null;
      busy?: boolean;
    }>(),
    {
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
    'update:busy': [busy: boolean];
    saved: [application: ApplicationResp];
  }>();

  const { t } = useI18n();
  const toast = useToast();

  const saving = ref(false);
  const nameError = ref('');
  const submitError = ref('');
  const form = reactive({
    name: '',
    code: '',
  });

  const isBusy = computed(() => saving.value || props.busy);

  watch(
    () => [props.open, props.application] as const,
    ([open, application]) => {
      nameError.value = '';
      submitError.value = '';
      if (open && application) {
        form.name = application.name;
        form.code = application.code;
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
    const target = props.application;
    if (!target || isBusy.value) {
      return;
    }
    submitError.value = '';
    const trimmedName = form.name.trim();
    nameError.value = trimmedName ? '' : t('application.validation.nameRequired');
    if (nameError.value) {
      return;
    }
    if (!props.projectId) {
      submitError.value = t('application.toast.selectProjectRequired');
      return;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await applicationApi.update(props.projectId, target.id, {
        name: trimmedName,
      });
      emit('saved', updated);
      emit('update:open', false);
      toast.success(t('application.toast.updateSuccess'));
    } catch (error) {
      submitError.value =
        error instanceof Error ? error.message : t('application.toast.updateFailed');
    } finally {
      saving.value = false;
      emit('update:busy', false);
    }
  }
</script>
