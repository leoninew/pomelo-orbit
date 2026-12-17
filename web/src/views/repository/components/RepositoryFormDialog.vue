<template>
  <AppDialog
    :open="open"
    :title="isEdit ? t('repository.edit') : t('repository.create')"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="handleSubmit">
      <div class="space-y-1.5">
        <label :for="`${idPrefix}-name`" class="app-field-label block">
          {{ t('repository.name') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          :id="`${idPrefix}-name`"
          v-model="form.name"
          type="text"
          :placeholder="isEdit ? undefined : t('repository.placeholders.name')"
          :disabled="busy"
          :class="errors.name ? 'app-input-error' : ''"
          :aria-invalid="errors.name ? 'true' : undefined"
          :aria-describedby="errors.name ? `${idPrefix}-name-error` : undefined"
          @input="clearError('name')"
        />
        <p v-if="errors.name" :id="`${idPrefix}-name-error`" class="app-field-error" role="alert">
          {{ errors.name }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label :for="`${idPrefix}-code`" class="app-field-label block">
          {{ t('repository.repositoryCode') }}
          <span v-if="!isEdit" class="text-destructive">*</span>
        </label>
        <AppInput
          v-if="isEdit"
          :id="`${idPrefix}-code`"
          :model-value="repository?.code"
          type="text"
          disabled
        />
        <template v-else>
          <AppInput
            :id="`${idPrefix}-code`"
            v-model="form.code"
            type="text"
            :placeholder="t('repository.placeholders.code')"
            :disabled="busy"
            :class="errors.code ? 'app-input-error' : ''"
            :aria-invalid="errors.code ? 'true' : undefined"
            :aria-describedby="errors.code ? `${idPrefix}-code-error` : undefined"
            @input="clearError('code')"
          />
          <p v-if="errors.code" :id="`${idPrefix}-code-error`" class="app-field-error" role="alert">
            {{ errors.code }}
          </p>
        </template>
      </div>

      <div class="space-y-1.5">
        <label :for="`${idPrefix}-url`" class="app-field-label block">
          {{
            form.repository_type === 'local_directory'
              ? t('repository.localDirectory')
              : t('repository.repositoryUrl')
          }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          :id="`${idPrefix}-url`"
          v-model="form.repository_url"
          type="text"
          :placeholder="
            form.repository_type === 'local_directory'
              ? t('repository.placeholders.localDirectory')
              : t('repository.placeholders.repositoryUrl')
          "
          :disabled="busy"
          :class="errors.repository_url ? 'app-input-error' : ''"
          :aria-invalid="errors.repository_url ? 'true' : undefined"
          :aria-describedby="errors.repository_url ? `${idPrefix}-url-error` : undefined"
          @input="clearError('repository_url')"
        />
        <p
          v-if="errors.repository_url"
          :id="`${idPrefix}-url-error`"
          class="app-field-error"
          role="alert"
        >
          {{ errors.repository_url }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label :for="`${idPrefix}-type`" class="app-field-label block">
          {{ t('repository.repositoryType') }}
        </label>
        <SelectControl
          :id="`${idPrefix}-type`"
          :model-value="form.repository_type"
          :options="repositoryTypeOptions"
          reset-value="remote_git"
          :disabled="busy"
          @update:model-value="updateRepositoryType"
        />
      </div>

      <div class="space-y-1.5">
        <label :for="`${idPrefix}-default-branch`" class="app-field-label block">
          {{ t('repository.defaultBranch') }}
        </label>
        <AppInput
          :id="`${idPrefix}-default-branch`"
          v-model="form.default_branch"
          type="text"
          :placeholder="t('repository.placeholders.defaultBranch')"
          :disabled="busy"
        />
      </div>

      <div v-if="form.repository_type === 'remote_git'" class="space-y-1.5">
        <label :for="`${idPrefix}-credential`" class="app-field-label block">
          {{ t('repository.gitCredential') }}
        </label>
        <RepositoryCredentialSelect
          :id="`${idPrefix}-credential`"
          v-model="form.git_credential_id"
          :project-id="projectId"
          :selected-label="selectedCredentialLabel"
          :placeholder="t('repository.noCredential')"
          :disabled="busy"
        />
      </div>

      <p v-if="submitError" class="app-field-error" role="alert">
        {{ submitError }}
      </p>
      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>

    <template #footer>
      <AppDialogActions :busy="busy" @cancel="handleOpenChange(false)" @confirm="handleSubmit" />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, reactive, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import RepositoryCredentialSelect from '@/components/repository/RepositoryCredentialSelect.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import type { RepositoryResp } from '@/gen/proto/orbit/v1/repository/repository';
  import {
    DEFAULT_REPOSITORY_BRANCH,
    normalizeDefaultBranch,
    validateRepositoryForm,
    type RepositoryFormErrors,
    type RepositoryFormFields,
  } from '../repositoryForm';

  export interface RepositoryFormSubmitPayload {
    name: string;
    code: string;
    repository_type: 'remote_git' | 'local_directory';
    repository_url: string;
    git_credential_id: string;
    default_branch: string;
  }

  const props = defineProps<{
    open: boolean;
    repository?: RepositoryResp | null;
    projectId: string | null;
    busy?: boolean;
    fieldErrors?: RepositoryFormErrors;
    submitError?: string;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    submit: [payload: RepositoryFormSubmitPayload];
    'clear-submit-error': [];
  }>();

  const { t } = useI18n();
  const isEdit = computed(() => Boolean(props.repository));
  const idPrefix = computed(() => (isEdit.value ? 'edit-repository' : 'create-repository'));
  const repositoryTypeOptions = computed(() => [
    { value: 'remote_git', label: t('repository.remoteGit') },
    { value: 'local_directory', label: t('repository.localDirectory') },
  ]);

  const form = reactive<{
    name: string;
    code: string;
    repository_type: 'remote_git' | 'local_directory';
    repository_url: string;
    git_credential_id: string;
    default_branch: string;
  }>({
    name: '',
    code: '',
    repository_type: 'remote_git',
    repository_url: '',
    git_credential_id: '',
    default_branch: DEFAULT_REPOSITORY_BRANCH,
  });

  const errors = reactive<Record<RepositoryFormFields, string>>({
    name: '',
    code: '',
    repository_url: '',
  });

  const selectedCredentialLabel = computed(() => {
    const repo = props.repository;
    if (repo && repo.git_credential_id && form.git_credential_id === repo.git_credential_id) {
      return repo.git_credential_name || undefined;
    }
    return undefined;
  });

  function applyErrors(next?: RepositoryFormErrors) {
    Object.assign(errors, { name: '', code: '', repository_url: '' }, next ?? {});
  }

  function clearError(field: RepositoryFormFields) {
    errors[field] = '';
  }

  function hydrateForm() {
    const repo = props.repository;
    if (repo) {
      const repoType =
        repo.repository_type === 'local_directory' ? 'local_directory' : 'remote_git';
      Object.assign(form, {
        name: repo.name,
        code: repo.code,
        repository_type: repoType,
        repository_url: repo.repository_url,
        git_credential_id: repo.git_credential_id ?? '',
        default_branch: repo.default_branch || DEFAULT_REPOSITORY_BRANCH,
      });
    } else {
      Object.assign(form, {
        name: '',
        code: '',
        repository_type: 'remote_git',
        repository_url: '',
        git_credential_id: '',
        default_branch: DEFAULT_REPOSITORY_BRANCH,
      });
    }
    applyErrors({});
  }

  function updateRepositoryType(value: string | number) {
    if (value !== 'remote_git' && value !== 'local_directory') {
      return;
    }
    form.repository_type = value;
    clearError('repository_url');
    emit('clear-submit-error');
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
    emit('clear-submit-error');
    const nextErrors = validateRepositoryForm(form, { requireCode: !isEdit.value, t });
    applyErrors(nextErrors);
    if (Object.values(errors).some(Boolean)) {
      return;
    }
    emit('submit', {
      name: form.name.trim(),
      code: form.code.trim(),
      repository_type: form.repository_type,
      repository_url: form.repository_url.trim(),
      git_credential_id: form.repository_type === 'remote_git' ? form.git_credential_id : '',
      default_branch: normalizeDefaultBranch(form.default_branch),
    });
  }

  watch(
    () => props.open,
    (open) => {
      if (open) {
        hydrateForm();
      } else {
        applyErrors({});
      }
    },
    { immediate: true }
  );

  watch(
    () => props.fieldErrors,
    (next) => {
      if (next && Object.keys(next).length > 0) {
        applyErrors(next);
      }
    }
  );
</script>
