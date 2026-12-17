<template>
  <AppDialog
    :open="open"
    :title="isEdit ? t('project.editProject') : t('project.createProject')"
    :width-class="isEdit ? 'w-[min(600px,calc(100vw-32px))]' : 'w-[min(760px,calc(100vw-32px))]'"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="handleSubmit">
      <div class="space-y-1.5">
        <label class="app-field-label block" for="project-name">
          {{ t('project.name') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="project-name"
          v-model="form.name"
          type="text"
          :maxlength="PROJECT_NAME_MAX_LENGTH"
          required
          :disabled="busy"
          :class="errors.name ? 'app-input-error' : ''"
          :aria-invalid="errors.name ? 'true' : undefined"
          @input="errors.name = ''"
        />
        <p v-if="errors.name" class="app-field-error" role="alert">{{ errors.name }}</p>
      </div>
      <div class="space-y-1.5">
        <label class="app-field-label block" for="project-code">
          {{ t('project.code') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="project-code"
          v-model="form.code"
          type="text"
          :class="errors.code ? 'app-input-error' : ''"
          :placeholder="isEdit ? undefined : t('project.codeHint')"
          :readonly="isEdit"
          :disabled="busy"
          :aria-readonly="isEdit ? 'true' : undefined"
          :aria-invalid="errors.code ? 'true' : undefined"
          @input="errors.code = ''"
        />
        <p v-if="errors.code" class="app-field-error" role="alert">{{ errors.code }}</p>
      </div>
      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>
    <p v-if="submitError" class="app-field-error mt-3" role="alert">{{ submitError }}</p>
    <template #footer>
      <AppDialogActions :busy="busy" @cancel="handleOpenChange(false)" @confirm="handleSubmit" />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, reactive, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import type { ProjectResp } from '@/gen/proto/orbit/v1/project/project';
  import {
    PROJECT_NAME_MAX_LENGTH,
    validateProjectCode,
    validateProjectName,
  } from '../projectForm';

  const props = defineProps<{
    open: boolean;
    project?: ProjectResp | null;
    busy?: boolean;
    submitError?: string;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: { name: string; code: string }];
  }>();

  const { t } = useI18n();
  const isEdit = computed(() => Boolean(props.project));

  const form = reactive({
    name: '',
    code: '',
  });
  const errors = reactive({
    name: '',
    code: '',
  });

  function resetForm() {
    form.name = props.project?.name ?? '';
    form.code = props.project?.code ?? '';
    errors.name = '';
    errors.code = '';
  }

  watch(
    () => props.open,
    (open) => {
      if (open) {
        resetForm();
      } else {
        errors.name = '';
        errors.code = '';
      }
    },
    { immediate: true }
  );

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && props.busy) {
      return;
    }
    emit('update:open', nextOpen);
  }

  function validate(): boolean {
    errors.name = validateProjectName(form.name, t('project.nameRequired'));
    if (isEdit.value) {
      errors.code = '';
      return !errors.name;
    }
    errors.code = validateProjectCode(form.code, t('project.codeInvalid'));
    return !errors.name && !errors.code;
  }

  function handleSubmit() {
    if (props.busy) {
      return;
    }
    if (!validate()) {
      return;
    }
    emit('submit', {
      name: form.name.trim(),
      code: form.code.trim(),
    });
  }
</script>
