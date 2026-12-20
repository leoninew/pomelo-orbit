<template>
  <AppDialog
    :open="open"
    :title="isEdit ? t('userManagement.edit') : t('userManagement.create')"
    :width-class="isEdit ? 'w-[min(600px,calc(100vw-32px))]' : undefined"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="handleSubmit">
      <div class="space-y-1.5">
        <label class="app-field-label block" :for="usernameId">
          {{ t('userManagement.username') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          :id="usernameId"
          v-model="form.username"
          type="text"
          :class="errors.username ? 'app-input-error' : ''"
          :maxlength="USER_USERNAME_MAX_LENGTH"
          required
          :disabled="busy"
          :aria-invalid="errors.username ? 'true' : undefined"
          :aria-describedby="errors.username ? usernameErrorId : undefined"
          @input="errors.username = ''"
        />
        <p v-if="errors.username" :id="usernameErrorId" class="app-field-error" role="alert">
          {{ errors.username }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label class="app-field-label block" :for="emailId">
          {{ t('userManagement.email') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          :id="emailId"
          v-model="form.email"
          type="email"
          :class="errors.email ? 'app-input-error' : ''"
          :maxlength="USER_EMAIL_MAX_LENGTH"
          required
          :disabled="busy"
          :aria-invalid="errors.email ? 'true' : undefined"
          :aria-describedby="errors.email ? emailErrorId : undefined"
          @input="errors.email = ''"
        />
        <p v-if="errors.email" :id="emailErrorId" class="app-field-error" role="alert">
          {{ errors.email }}
        </p>
      </div>

      <div v-if="isEdit" class="space-y-1.5">
        <label class="app-field-label block" :for="statusId">
          {{ t('common.status') }}
          <span class="text-destructive">*</span>
        </label>
        <SelectControl
          :id="statusId"
          v-model="form.status"
          :options="statusOptions"
          reset-value="enabled"
          :disabled="busy"
          :invalid="Boolean(errors.status)"
          :aria-describedby="errors.status ? statusErrorId : undefined"
          @update:model-value="errors.status = ''"
        />
        <p v-if="errors.status" :id="statusErrorId" class="app-field-error" role="alert">
          {{ errors.status }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label class="app-field-label block" :for="passwordId">
          {{ t('userManagement.password') }}
          <span v-if="!isEdit" class="text-destructive">*</span>
        </label>
        <AppInput
          :id="passwordId"
          v-model="form.password"
          type="password"
          autocomplete="new-password"
          :class="errors.password ? 'app-input-error' : ''"
          :minlength="USER_PASSWORD_MIN_LENGTH"
          :maxlength="USER_PASSWORD_MAX_LENGTH"
          :required="!isEdit"
          :disabled="busy"
          :aria-invalid="errors.password ? 'true' : undefined"
          :aria-describedby="passwordDescribedBy"
          @input="errors.password = ''"
        />
        <p v-if="errors.password" :id="passwordErrorId" class="app-field-error" role="alert">
          {{ errors.password }}
        </p>
        <p v-if="isEdit" :id="passwordHintId" class="app-field-hint">
          {{ t('common.emptyKeepUnchanged') }}
        </p>
      </div>

      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>

    <p v-if="submitError" class="app-field-error mt-3" role="alert">
      {{ submitError }}
    </p>

    <template #footer>
      <AppDialogActions :busy="busy" @cancel="handleOpenChange(false)" @confirm="handleSubmit" />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, reactive, useId, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import type { UserResp } from '@/gen/proto/orbit/v1/user/user';
  import {
    buildUserStatusOptions,
    emptyUserFormErrors,
    hasUserFormErrors,
    USER_EMAIL_MAX_LENGTH,
    USER_PASSWORD_MAX_LENGTH,
    USER_PASSWORD_MIN_LENGTH,
    USER_USERNAME_MAX_LENGTH,
    validateUserForm,
  } from '../userForm';

  export interface UserFormSubmitPayload {
    username: string;
    email: string;
    password?: string;
    status: string;
  }

  const props = defineProps<{
    open: boolean;
    user?: Pick<UserResp, 'id' | 'username' | 'email' | 'status'> | null;
    busy?: boolean;
    submitError?: string;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: UserFormSubmitPayload];
  }>();

  const { t } = useI18n();
  const baseId = useId();
  const usernameId = `${baseId}-username`;
  const usernameErrorId = `${baseId}-username-error`;
  const emailId = `${baseId}-email`;
  const emailErrorId = `${baseId}-email-error`;
  const statusId = `${baseId}-status`;
  const statusErrorId = `${baseId}-status-error`;
  const passwordId = `${baseId}-password`;
  const passwordErrorId = `${baseId}-password-error`;
  const passwordHintId = `${baseId}-password-hint`;

  const isEdit = computed(() => Boolean(props.user));
  const statusOptions = computed(() => buildUserStatusOptions(t));

  const form = reactive({
    username: '',
    email: '',
    password: '',
    status: 'enabled',
  });
  const errors = reactive(emptyUserFormErrors());

  const passwordDescribedBy = computed(() => {
    const ids: string[] = [];
    if (errors.password) {
      ids.push(passwordErrorId);
    }
    if (isEdit.value) {
      ids.push(passwordHintId);
    }
    return ids.length > 0 ? ids.join(' ') : undefined;
  });

  function resetForm() {
    if (props.user) {
      form.username = props.user.username;
      form.email = props.user.email;
      form.password = '';
      form.status = props.user.status;
    } else {
      form.username = '';
      form.email = '';
      form.password = '';
      form.status = 'enabled';
    }
    Object.assign(errors, emptyUserFormErrors());
  }

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && props.busy) {
      return;
    }
    emit('update:open', nextOpen);
  }

  function handleSubmit() {
    if (props.busy) {
      return;
    }
    const nextErrors = validateUserForm(form, {
      mode: isEdit.value ? 'edit' : 'create',
      t,
    });
    Object.assign(errors, nextErrors);
    if (hasUserFormErrors(errors)) {
      return;
    }
    emit('submit', {
      username: form.username.trim(),
      email: form.email.trim(),
      password: isEdit.value ? form.password || undefined : form.password,
      status: form.status,
    });
  }

  watch(
    () => props.open,
    (open) => {
      if (open) {
        resetForm();
      } else {
        Object.assign(errors, emptyUserFormErrors());
      }
    },
    { immediate: true }
  );
</script>
