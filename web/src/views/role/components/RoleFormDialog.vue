<template>
  <AppDialog
    :open="open"
    :title="role ? t('roleManagement.edit') : t('roleManagement.create')"
    width-class="w-[min(600px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="handleSubmit">
      <div class="space-y-1.5">
        <label class="app-field-label block" :for="codeId">
          {{ t('roleManagement.code') }}
          <span class="text-destructive" aria-hidden="true">*</span>
        </label>
        <AppInput
          :id="codeId"
          v-model="form.code"
          type="text"
          :class="errors.code ? 'app-input-error' : ''"
          :maxlength="ROLE_CODE_MAX_LENGTH"
          pattern="[A-Za-z0-9_-]+"
          required
          :disabled="busy"
          :aria-invalid="errors.code ? 'true' : undefined"
          :aria-describedby="errors.code ? codeErrorId : undefined"
          @input="errors.code = ''"
        />
        <p v-if="errors.code" :id="codeErrorId" class="app-field-error" role="alert">
          {{ errors.code }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label class="app-field-label block" :for="nameId">
          {{ t('common.name') }}
          <span class="text-destructive" aria-hidden="true">*</span>
        </label>
        <AppInput
          :id="nameId"
          v-model="form.name"
          type="text"
          :class="errors.name ? 'app-input-error' : ''"
          :maxlength="ROLE_NAME_MAX_LENGTH"
          required
          :disabled="busy"
          :aria-invalid="errors.name ? 'true' : undefined"
          :aria-describedby="errors.name ? nameErrorId : undefined"
          @input="errors.name = ''"
        />
        <p v-if="errors.name" :id="nameErrorId" class="app-field-error" role="alert">
          {{ errors.name }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label class="app-field-label block" :for="descriptionId">
          {{ t('common.description') }}
        </label>
        <AppTextarea
          :id="descriptionId"
          v-model="form.description"
          :class="errors.description ? 'app-input-error' : ''"
          :maxlength="ROLE_DESCRIPTION_MAX_LENGTH"
          :disabled="busy"
          :aria-invalid="errors.description ? 'true' : undefined"
          :aria-describedby="errors.description ? descriptionErrorId : undefined"
          @input="errors.description = ''"
        />
        <p v-if="errors.description" :id="descriptionErrorId" class="app-field-error" role="alert">
          {{ errors.description }}
        </p>
      </div>

      <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>
      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>

    <template #footer>
      <AppDialogActions
        :busy="busy"
        :confirm-label="role ? t('common.save') : t('common.create')"
        @cancel="handleOpenChange(false)"
        @confirm="handleSubmit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { reactive, useId, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import type { RoleResp } from '@/gen/proto/orbit/v1/role/role';
  import {
    ROLE_CODE_MAX_LENGTH,
    ROLE_DESCRIPTION_MAX_LENGTH,
    ROLE_NAME_MAX_LENGTH,
    validateRoleForm,
    type RoleFormErrors,
    type RoleFormValue,
  } from '../roleForm';

  const props = defineProps<{
    open: boolean;
    role?: RoleResp | null;
    busy: boolean;
    submitError?: string;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [value: RoleFormValue];
  }>();

  const { t } = useI18n();
  const baseId = useId();
  const codeId = `${baseId}-code`;
  const codeErrorId = `${baseId}-code-error`;
  const nameId = `${baseId}-name`;
  const nameErrorId = `${baseId}-name-error`;
  const descriptionId = `${baseId}-description`;
  const descriptionErrorId = `${baseId}-description-error`;

  const form = reactive({ code: '', name: '', description: '' });
  const errors = reactive<RoleFormErrors>({ code: '', name: '', description: '' });

  function resetState(role?: RoleResp | null) {
    form.code = role?.code ?? '';
    form.name = role?.name ?? '';
    form.description = role?.description ?? '';
    Object.assign(errors, { code: '', name: '', description: '' });
  }

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && props.busy) {
      return;
    }
    if (!nextOpen) {
      resetState();
    }
    emit('update:open', nextOpen);
  }

  function handleSubmit() {
    if (props.busy) {
      return;
    }
    const result = validateRoleForm(form, t);
    Object.assign(errors, result.errors);
    if (!result.valid) {
      return;
    }
    emit('submit', result.value);
  }

  watch(
    () => [props.open, props.role?.id] as const,
    ([open]) => {
      if (open) {
        resetState(props.role);
      } else {
        resetState();
      }
    },
    { immediate: true }
  );
</script>
