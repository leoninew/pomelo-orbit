<template>
  <AppDialog
    :open="open"
    :title="t('credential.importTitle')"
    width-class="w-[min(600px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="handleSubmit">
      <div class="space-y-1.5">
        <label :for="nameId" class="app-field-label block">
          {{ t('credential.fields.name') }}
          <span class="text-destructive" aria-hidden="true">*</span>
        </label>
        <AppInput
          :id="nameId"
          v-model="form.name"
          type="text"
          maxlength="255"
          :disabled="busy"
          :placeholder="t('credential.placeholders.name')"
          :class="errors.name ? 'app-input-error' : ''"
          :aria-invalid="errors.name ? 'true' : undefined"
          :aria-describedby="errors.name ? nameErrorId : undefined"
          @input="errors.name = ''"
        />
        <p v-if="errors.name" :id="nameErrorId" class="app-field-error" role="alert">
          {{ errors.name }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label :for="typeId" class="app-field-label block">
          {{ t('credential.fields.type') }}
          <span class="text-destructive" aria-hidden="true">*</span>
        </label>
        <SelectControl
          :id="typeId"
          :model-value="form.type"
          :options="typeOptions"
          :disabled="busy"
          :invalid="!!errors.type"
          :aria-invalid="errors.type ? 'true' : undefined"
          :aria-describedby="errors.type ? typeErrorId : undefined"
          :placeholder="t('credential.placeholders.type')"
          @update:model-value="setImportType($event as CredentialType | '')"
        />
        <p v-if="errors.type" :id="typeErrorId" class="app-field-error" role="alert">
          {{ errors.type }}
        </p>
      </div>

      <div v-if="form.type === 'git'" class="space-y-1.5">
        <label :for="subtypeId" class="app-field-label block">
          {{ t('credential.fields.subtype') }}
          <span class="text-destructive" aria-hidden="true">*</span>
        </label>
        <SelectControl
          :id="subtypeId"
          v-model="form.subtype"
          :options="subtypeOptions"
          :disabled="busy"
          :invalid="!!errors.subtype"
          :aria-invalid="errors.subtype ? 'true' : undefined"
          :aria-describedby="errors.subtype ? subtypeErrorId : undefined"
          :placeholder="t('credential.placeholders.subtype')"
          @update:model-value="clearSubtypeErrors"
        />
        <p v-if="errors.subtype" :id="subtypeErrorId" class="app-field-error" role="alert">
          {{ errors.subtype }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label :for="dataId" class="app-field-label block">
          {{ t('credential.fields.data') }}
          <span class="text-destructive" aria-hidden="true">*</span>
        </label>
        <AppTextarea
          :id="dataId"
          v-model="form.data"
          rows="8"
          autocomplete="off"
          spellcheck="false"
          :disabled="busy"
          :placeholder="credentialDataPlaceholder(form.type, form.subtype, t)"
          :class="['app-code-content', errors.data ? 'app-input-error' : '']"
          :aria-invalid="errors.data ? 'true' : undefined"
          :aria-describedby="errors.data ? dataErrorId : undefined"
          @input="errors.data = ''"
        />
        <p v-if="errors.data" :id="dataErrorId" class="app-field-error" role="alert">
          {{ errors.data }}
        </p>
        <p v-if="dataHint" class="app-field-hint">{{ dataHint }}</p>
      </div>

      <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>
      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>

    <template #footer>
      <AppDialogActions
        :busy="busy"
        :confirm-label="t('common.import')"
        @cancel="handleOpenChange(false)"
        @confirm="handleSubmit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, reactive, useId, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import type { CredentialImportReq } from '@/gen/proto/orbit/v1/credential/credential';
  import {
    credentialDataPlaceholder,
    defaultCredentialSubtype,
    getCredentialTypeOptions,
    getGitCredentialSubtypeOptions,
    normalizeCredentialSubtype,
    validateCredentialForm,
    type CredentialFormErrors,
    type CredentialType,
  } from '../credentialForm';

  const props = defineProps<{
    open: boolean;
    initialData?: CredentialImportReq;
    busy: boolean;
    submitError?: string;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: CredentialImportReq];
  }>();

  const { t } = useI18n();
  const baseId = useId();
  const nameId = `${baseId}-name`;
  const nameErrorId = `${baseId}-name-error`;
  const typeId = `${baseId}-type`;
  const typeErrorId = `${baseId}-type-error`;
  const subtypeId = `${baseId}-subtype`;
  const subtypeErrorId = `${baseId}-subtype-error`;
  const dataId = `${baseId}-data`;
  const dataErrorId = `${baseId}-data-error`;

  const typeOptions = computed(() => getCredentialTypeOptions(t));
  const subtypeOptions = computed(() => getGitCredentialSubtypeOptions(t));

  const form = reactive<CredentialImportReq>({
    version: '',
    name: '',
    type: '',
    subtype: '',
    data: '',
  });
  const errors = reactive<CredentialFormErrors>({
    name: '',
    type: '',
    subtype: '',
    data: '',
  });

  const dataHint = computed(() => {
    if (form.type === 'registry') {
      return t('credential.registryDataHint');
    }
    if (form.type === 'git' && (form.subtype === 'gitee_token' || form.subtype === 'gitea_token')) {
      return t('credential.usernameTokenHint');
    }
    return '';
  });

  function clearErrors() {
    Object.assign(errors, { name: '', type: '', subtype: '', data: '' });
  }

  function clearForm() {
    Object.assign(form, { version: '', name: '', type: '', subtype: '', data: '' });
    clearErrors();
  }

  function setImportType(type: CredentialType | '') {
    form.type = type;
    form.subtype = defaultCredentialSubtype(type);
    errors.type = '';
    clearSubtypeErrors();
  }

  function clearSubtypeErrors() {
    errors.subtype = '';
    errors.data = '';
  }

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && props.busy) {
      return;
    }
    if (!nextOpen) {
      clearForm();
    }
    emit('update:open', nextOpen);
  }

  function handleSubmit() {
    if (props.busy) {
      return;
    }
    const result = validateCredentialForm(form, { isEdit: false }, t);
    Object.assign(errors, result.errors);
    if (!result.valid) {
      return;
    }
    emit('submit', {
      version: form.version,
      name: form.name.trim(),
      type: form.type,
      subtype: normalizeCredentialSubtype(form.type, form.subtype),
      data: form.data,
    });
  }

  watch(
    () => [props.open, props.initialData] as const,
    ([open, initialData]) => {
      if (open && initialData) {
        Object.assign(form, {
          version: initialData.version,
          name: initialData.name,
          type: initialData.type,
          subtype: initialData.subtype,
          data: initialData.data,
        });
        clearErrors();
      } else {
        clearForm();
      }
    },
    { immediate: true }
  );

  onBeforeUnmount(() => {
    clearForm();
  });
</script>
