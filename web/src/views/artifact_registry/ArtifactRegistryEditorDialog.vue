<template>
  <AppDialog
    :open="open"
    :title="editingId ? t('artifactRegistry.editTitle') : t('artifactRegistry.createTitle')"
    @update:open="handleOpenChange"
  >
    <form v-if="draft" :id="formId" class="space-y-4" novalidate @submit.prevent="saveRegistry">
      <div v-for="field in textFields" :key="field.key" class="space-y-1.5">
        <label :for="`${baseId}-${field.key}`" class="app-field-label block">
          {{ field.label }}
          <span v-if="field.required" class="text-destructive">*</span>
        </label>
        <AppInput
          :id="`${baseId}-${field.key}`"
          v-model="draft[field.key]"
          :placeholder="field.placeholder"
          :disabled="saving"
          :required="field.required"
          :class="formErrors[field.key] ? 'app-input-error' : ''"
          :aria-invalid="formErrors[field.key] ? 'true' : undefined"
          :aria-describedby="formErrors[field.key] ? `${baseId}-${field.key}-error` : undefined"
          @update:model-value="delete formErrors[field.key]"
        />
        <p
          v-if="formErrors[field.key]"
          :id="`${baseId}-${field.key}-error`"
          class="app-field-error"
          role="alert"
        >
          {{ formErrors[field.key] }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label :for="credentialId" class="app-field-label block">
          {{ t('artifactRegistry.fields.credential') }}
          <span class="text-destructive">*</span>
        </label>
        <SelectControl
          :id="credentialId"
          :model-value="draft.credential_id"
          :options="credentialOptions"
          :placeholder="credentialPlaceholder"
          :disabled="saving || credentialsLoading || !!credentialsError"
          :invalid="!!formErrors.credential_id"
          aria-required="true"
          :aria-invalid="formErrors.credential_id ? 'true' : undefined"
          :aria-describedby="credentialDescribedBy"
          @update:model-value="selectCredential"
        />
        <p
          v-if="formErrors.credential_id"
          :id="credentialErrorId"
          class="app-field-error"
          role="alert"
        >
          {{ formErrors.credential_id }}
        </p>
        <div v-if="credentialsError" class="flex flex-wrap items-center gap-2">
          <p :id="credentialsLoadErrorId" class="app-field-error" role="alert">
            {{ credentialsError }}
          </p>
          <button
            type="button"
            class="app-link text-sm"
            :disabled="saving || credentialsLoading"
            @click="loadCredentials"
          >
            {{ t('common.retry') }}
          </button>
        </div>
        <p v-else-if="!credentialsLoading && credentialOptions.length === 0" class="app-field-hint">
          {{ t('artifactRegistry.noCredentialsHint') }}
          <router-link
            v-if="projectId"
            :to="projectPath(projectId, '/repository-credential')"
            class="app-link"
          >
            {{ t('artifactRegistry.manageCredentials') }}
          </router-link>
        </p>
      </div>

      <p v-if="saveError" class="app-field-error" role="alert">{{ saveError }}</p>
      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>

    <template #footer>
      <AppDialogActions
        :busy="saving"
        :confirm-disabled="credentialsLoading || !!credentialsError"
        :confirm-label="editingId ? t('common.save') : t('common.create')"
        @cancel="handleOpenChange(false)"
        @confirm="saveRegistry"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, ref, useId, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
  import { credentialApi } from '@/api/credential/credential';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import SelectControl, { type SelectOption } from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import { projectPath } from '@/router/projectScope';
  import type {
    ArtifactRegistryCreateReq,
    ArtifactRegistryResp,
  } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
  import { isAbortError } from '@/utils/api-error';
  import {
    validateArtifactRegistryForm,
    type ArtifactRegistryFormErrors,
  } from './artifactRegistryForm';

  const props = defineProps<{
    open: boolean;
    projectId: string | null;
    registry?: ArtifactRegistryResp;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    saved: [registry: ArtifactRegistryResp, isEdit: boolean];
  }>();

  const { t } = useI18n();
  const toast = useToast();
  const baseId = useId();
  const formId = `${baseId}-form`;
  const credentialId = `${baseId}-credential`;
  const credentialErrorId = `${baseId}-credential-error`;
  const credentialsLoadErrorId = `${baseId}-credentials-load-error`;

  let active = true;
  let credentialsSeq = 0;
  let saveSeq = 0;
  let saveAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    credentialsSeq += 1;
    saveSeq += 1;
    saveAbort?.abort();
  });

  const textFields = computed(
    () =>
      [
        {
          key: 'name',
          label: t('artifactRegistry.fields.name'),
          placeholder: t('artifactRegistry.placeholders.name'),
          required: true,
        },
        {
          key: 'host',
          label: t('artifactRegistry.fields.host'),
          placeholder: t('artifactRegistry.placeholders.host'),
          required: true,
        },
        {
          key: 'namespace',
          label: t('artifactRegistry.fields.namespace'),
          placeholder: t('artifactRegistry.placeholders.namespace'),
          required: false,
        },
      ] as const
  );

  const draft = ref<ArtifactRegistryCreateReq>();
  const editingId = ref('');
  const formErrors = ref<ArtifactRegistryFormErrors>({});
  const credentialOptions = ref<SelectOption[]>([]);
  const credentialsLoading = ref(false);
  const credentialsError = ref('');
  const saving = ref(false);
  const saveError = ref('');

  const credentialPlaceholder = computed(() =>
    credentialsLoading.value
      ? t('artifactRegistry.loadingCredentials')
      : t('artifactRegistry.selectCredentialPlaceholder')
  );

  const credentialDescribedBy = computed(() => {
    const ids: string[] = [];
    if (formErrors.value.credential_id) {
      ids.push(credentialErrorId);
    }
    if (credentialsError.value) {
      ids.push(credentialsLoadErrorId);
    }
    return ids.length > 0 ? ids.join(' ') : undefined;
  });

  function resetEditorState() {
    credentialsSeq += 1;
    saveSeq += 1;
    saveAbort?.abort();
    saveAbort = undefined;
    draft.value = undefined;
    editingId.value = '';
    formErrors.value = {};
    saveError.value = '';
    credentialOptions.value = [];
    credentialsError.value = '';
    credentialsLoading.value = false;
    saving.value = false;
  }

  async function loadCredentials() {
    const currentProject = props.projectId;
    const currentDraft = draft.value;
    if (!currentProject || !currentDraft || !props.open) {
      return;
    }
    const seq = ++credentialsSeq;
    credentialOptions.value = [];
    credentialsError.value = '';
    credentialsLoading.value = true;
    try {
      const options: SelectOption[] = [];
      let page = 1;
      while (active && props.open && draft.value === currentDraft && seq === credentialsSeq) {
        const result = await credentialApi.list(currentProject, {
          page,
          per_page: 100,
          type: 'registry',
        });
        if (
          !active ||
          !props.open ||
          props.projectId !== currentProject ||
          draft.value !== currentDraft ||
          seq !== credentialsSeq
        ) {
          return;
        }
        for (const credential of result.items) {
          options.push({ value: credential.id, label: credential.name });
        }
        if (page >= result.pages) {
          break;
        }
        page += 1;
      }
      if (
        !active ||
        !props.open ||
        props.projectId !== currentProject ||
        draft.value !== currentDraft ||
        seq !== credentialsSeq
      ) {
        return;
      }
      const existingCredentialId = currentDraft.credential_id.trim();
      if (
        existingCredentialId &&
        !options.some((option) => option.value === existingCredentialId)
      ) {
        options.unshift({
          value: existingCredentialId,
          label: props.registry?.credential_name || t('artifactRegistry.deletedCredentialFallback'),
        });
      }
      credentialOptions.value = options;
    } catch (error) {
      if (
        active &&
        props.open &&
        props.projectId === currentProject &&
        draft.value === currentDraft &&
        seq === credentialsSeq
      ) {
        credentialsError.value =
          error instanceof Error ? error.message : t('artifactRegistry.loadCredentialsFailed');
      }
    } finally {
      if (active && seq === credentialsSeq) {
        credentialsLoading.value = false;
      }
    }
  }

  function initEditor() {
    const currentProject = props.projectId;
    if (!currentProject) {
      resetEditorState();
      return;
    }
    editingId.value = props.registry?.id ?? '';
    draft.value = props.registry
      ? {
          name: props.registry.name,
          host: props.registry.host,
          namespace: props.registry.namespace,
          credential_id: props.registry.credential_id,
        }
      : { name: '', host: '', namespace: '', credential_id: '' };
    formErrors.value = {};
    saveError.value = '';
    void loadCredentials();
  }

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && saving.value) {
      return;
    }
    emit('update:open', nextOpen);
  }

  function selectCredential(value: string | number) {
    if (!draft.value) {
      return;
    }
    draft.value.credential_id = String(value);
    delete formErrors.value.credential_id;
  }

  async function saveRegistry() {
    const currentProject = props.projectId;
    const currentDraft = draft.value;
    if (
      !currentProject ||
      !currentDraft ||
      saving.value ||
      credentialsLoading.value ||
      credentialsError.value
    ) {
      return;
    }
    saveError.value = '';
    const result = validateArtifactRegistryForm(currentDraft, t);
    formErrors.value = result.ok ? {} : result.errors;
    if (!result.ok) {
      return;
    }
    const id = editingId.value;
    const seq = ++saveSeq;
    saveAbort?.abort();
    const controller = new AbortController();
    saveAbort = controller;
    saving.value = true;
    try {
      const saved = id
        ? await artifactRegistryApi.update(currentProject, id, result.value, controller.signal)
        : await artifactRegistryApi.create(currentProject, result.value, controller.signal);
      if (
        !active ||
        !props.open ||
        props.projectId !== currentProject ||
        seq !== saveSeq ||
        draft.value !== currentDraft
      ) {
        return;
      }
      toast.success(id ? t('artifactRegistry.saved') : t('artifactRegistry.created'));
      emit('update:open', false);
      emit('saved', saved, Boolean(id));
    } catch (error) {
      if (
        active &&
        props.open &&
        props.projectId === currentProject &&
        seq === saveSeq &&
        draft.value === currentDraft &&
        !isAbortError(error)
      ) {
        saveError.value = error instanceof Error ? error.message : t('artifactRegistry.saveFailed');
      }
    } finally {
      if (saveAbort === controller) {
        saveAbort = undefined;
      }
      if (active && seq === saveSeq) {
        saving.value = false;
      }
    }
  }

  watch(
    () => [props.open, props.projectId, props.registry] as const,
    ([open]) => {
      if (open) {
        initEditor();
      } else {
        resetEditorState();
      }
    },
    { immediate: true }
  );
</script>
