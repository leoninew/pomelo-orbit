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
        <label :for="pushCredentialId" class="app-field-label block">
          {{ t('artifactRegistry.fields.pushCredential') }}
        </label>
        <SelectControl
          :id="pushCredentialId"
          :model-value="draft.push_credential_id"
          :options="pushCredentialOptions"
          :placeholder="pushCredentialPlaceholder"
          :disabled="saving || credentialsLoading || !!credentialsError"
          :aria-describedby="credentialsDescribedBy"
          @update:model-value="selectPushCredential"
        />
        <p class="app-field-hint">{{ t('artifactRegistry.pushCredentialHint') }}</p>
      </div>

      <div class="space-y-1.5">
        <label :for="pullCredentialId" class="app-field-label block">
          {{ t('artifactRegistry.fields.pullCredential') }}
        </label>
        <SelectControl
          :id="pullCredentialId"
          :model-value="draft.pull_credential_id"
          :options="pullCredentialOptions"
          :placeholder="pullCredentialPlaceholder"
          :disabled="saving || credentialsLoading || !!credentialsError"
          :aria-describedby="credentialsDescribedBy"
          @update:model-value="selectPullCredential"
        />
        <p class="app-field-hint">{{ t('artifactRegistry.pullCredentialHint') }}</p>
      </div>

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
      <p
        v-else-if="!credentialsLoading && baseCredentialOptions.length === 0"
        class="app-field-hint"
      >
        {{ t('artifactRegistry.noCredentialsHint') }}
        <router-link
          v-if="projectId"
          :to="projectPath(projectId, '/repository-credential')"
          class="app-link"
        >
          {{ t('artifactRegistry.manageCredentials') }}
        </router-link>
      </p>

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
  import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
  import { isAbortError } from '@/utils/api-error';
  import {
    toArtifactRegistryCreateReq,
    toArtifactRegistryUpdateReq,
    validateArtifactRegistryForm,
    type ArtifactRegistryFormErrors,
    type ArtifactRegistryFormValue,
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
  const pushCredentialId = `${baseId}-push-credential`;
  const pullCredentialId = `${baseId}-pull-credential`;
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

  const draft = ref<ArtifactRegistryFormValue>();
  const editingId = ref('');
  const formErrors = ref<ArtifactRegistryFormErrors>({});
  const baseCredentialOptions = ref<SelectOption[]>([]);
  const credentialsLoading = ref(false);
  const credentialsError = ref('');
  const saving = ref(false);
  const saveError = ref('');

  function withExistingFallback(
    options: SelectOption[],
    existingId: string | undefined,
    existingName: string | undefined
  ): SelectOption[] {
    const trimmed = existingId?.trim() ?? '';
    if (!trimmed || options.some((option) => option.value === trimmed)) {
      return options;
    }
    return [
      {
        value: trimmed,
        label: existingName || t('artifactRegistry.deletedCredentialFallback'),
      },
      ...options,
    ];
  }

  const pushCredentialOptions = computed(() =>
    withExistingFallback(
      baseCredentialOptions.value,
      props.registry?.push_credential_id,
      props.registry?.push_credential_name
    )
  );

  const pullCredentialOptions = computed(() =>
    withExistingFallback(
      baseCredentialOptions.value,
      props.registry?.pull_credential_id,
      props.registry?.pull_credential_name
    )
  );

  const pushCredentialPlaceholder = computed(() =>
    credentialsLoading.value
      ? t('artifactRegistry.loadingCredentials')
      : t('artifactRegistry.selectPushCredentialPlaceholder')
  );

  const pullCredentialPlaceholder = computed(() =>
    credentialsLoading.value
      ? t('artifactRegistry.loadingCredentials')
      : t('artifactRegistry.selectPullCredentialPlaceholder')
  );

  const credentialsDescribedBy = computed(() =>
    credentialsError.value ? credentialsLoadErrorId : undefined
  );

  function resetEditorState() {
    credentialsSeq += 1;
    saveSeq += 1;
    saveAbort?.abort();
    saveAbort = undefined;
    draft.value = undefined;
    editingId.value = '';
    formErrors.value = {};
    saveError.value = '';
    baseCredentialOptions.value = [];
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
    baseCredentialOptions.value = [];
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
      baseCredentialOptions.value = options;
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
          push_credential_id: props.registry.push_credential_id ?? '',
          pull_credential_id: props.registry.pull_credential_id ?? '',
        }
      : {
          name: '',
          host: '',
          namespace: '',
          push_credential_id: '',
          pull_credential_id: '',
        };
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

  function selectPushCredential(value: string | number) {
    if (!draft.value) {
      return;
    }
    draft.value.push_credential_id = String(value);
  }

  function selectPullCredential(value: string | number) {
    if (!draft.value) {
      return;
    }
    draft.value.pull_credential_id = String(value);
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
        ? await artifactRegistryApi.update(
            currentProject,
            id,
            toArtifactRegistryUpdateReq(result.value),
            controller.signal
          )
        : await artifactRegistryApi.create(
            currentProject,
            toArtifactRegistryCreateReq(result.value),
            controller.signal
          );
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
