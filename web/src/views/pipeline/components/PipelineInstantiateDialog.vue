<template>
  <AppDialog
    :open="open"
    :title="t('pipeline.createAppPipelineTitle')"
    width-class="w-[min(760px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="submit">
      <div class="space-y-1.5">
        <label for="pipeline-instantiate-name" class="app-field-label block">
          {{ t('common.name') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="pipeline-instantiate-name"
          v-model="form.name"
          :disabled="isBusy"
          :class="errors.name ? 'app-input-error' : ''"
          :aria-invalid="errors.name ? 'true' : undefined"
          :aria-describedby="errors.name ? 'pipeline-instantiate-name-error' : undefined"
          @input="errors.name = ''"
        />
        <p
          v-if="errors.name"
          id="pipeline-instantiate-name-error"
          class="app-field-error"
          role="alert"
        >
          {{ errors.name }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label for="pipeline-instantiate-description" class="app-field-label block">
          {{ t('pipeline.fields.description') }}
        </label>
        <AppInput
          id="pipeline-instantiate-description"
          v-model="form.description"
          :disabled="isBusy"
        />
      </div>
      <div class="space-y-1.5">
        <label class="app-field-label block">
          {{ t('pipeline.fields.repository') }}
          <span class="text-destructive">*</span>
        </label>
        <RepositorySelect
          v-model="form.repositoryId"
          :project-id="projectId"
          :disabled="isBusy"
          :invalid="Boolean(errors.repositoryId)"
          :placeholder="t('pipeline.placeholders.selectRepository')"
          @update:model-value="errors.repositoryId = ''"
        />
        <p v-if="errors.repositoryId" class="app-field-error" role="alert">
          {{ errors.repositoryId }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label class="app-field-label block">{{ t('pipeline.fields.application') }}</label>
        <ComboboxSelect
          v-model="form.applicationId"
          :options="applicationOptions"
          :disabled="isBusy || applicationsLoading"
          :placeholder="
            applicationsLoading
              ? t('pipeline.placeholders.loadingApplications')
              : t('pipeline.fields.optional')
          "
          @update:model-value="changeApplication"
        />
        <p v-if="applicationsLoadError" class="app-field-error" role="alert">
          {{ applicationsLoadError }}
        </p>
      </div>
      <template v-if="dockerArtifacts.length && form.applicationId">
        <div class="grid gap-4 sm:grid-cols-2">
          <div
            :class="['space-y-1.5', form.versionForkStrategy === 'fixed' ? '' : 'sm:col-span-2']"
          >
            <label class="app-field-label block">
              {{ t('pipeline.fields.sourceVersionStrategy') }}
              <span class="text-destructive">*</span>
            </label>
            <SelectControl
              :model-value="form.versionForkStrategy"
              :options="versionForkStrategyOptions"
              :disabled="isBusy"
              :invalid="Boolean(errors.versionForkStrategy)"
              @update:model-value="changeVersionForkStrategy"
            />
            <p v-if="errors.versionForkStrategy" class="app-field-error" role="alert">
              {{ errors.versionForkStrategy }}
            </p>
          </div>
          <div v-if="form.versionForkStrategy === 'fixed'" class="space-y-1.5">
            <label class="app-field-label block">
              {{ t('pipeline.fields.sourceVersion') }}
              <span class="text-destructive">*</span>
            </label>
            <ComboboxSelect
              v-model="form.fixedVersionId"
              :options="versionOptions"
              :disabled="isBusy || versionsLoading"
              :invalid="Boolean(errors.fixedVersionId)"
              :placeholder="
                versionsLoading
                  ? t('pipeline.placeholders.loadingVersions')
                  : t('pipeline.placeholders.selectVersion')
              "
              @update:model-value="changeFixedVersion"
            />
            <p v-if="errors.fixedVersionId" class="app-field-error" role="alert">
              {{ errors.fixedVersionId }}
            </p>
          </div>
        </div>
        <div class="space-y-4">
          <AppLoadingState v-if="versionsLoading || sourceVersionLoading" size="compact" />
          <p v-else-if="sourceVersionError" class="app-field-error" role="alert">
            {{ sourceVersionError }}
          </p>
          <div v-else class="space-y-4">
            <div v-for="artifact in dockerArtifacts" :key="artifact.key" class="space-y-1.5">
              <label class="app-field-label block">
                {{
                  dockerArtifacts.length === 1
                    ? t('pipeline.fields.component')
                    : t('pipeline.fields.componentForArtifact', { name: artifact.name })
                }}
                <span class="text-destructive">*</span>
              </label>
              <ComboboxSelect
                v-model="artifactBindings[artifact.key]"
                :options="componentOptions"
                :invalid="Boolean(artifactBindingErrors[artifact.key])"
                :disabled="isBusy || componentOptions.length === 0"
                :placeholder="t('pipeline.placeholders.selectComponent')"
                @update:model-value="clearArtifactBindingError(artifact.key)"
              />
              <p v-if="artifactBindingErrors[artifact.key]" class="app-field-error" role="alert">
                {{ artifactBindingErrors[artifact.key] }}
              </p>
            </div>
          </div>
        </div>
      </template>
      <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-disabled="applicationsLoading || versionsLoading || sourceVersionLoading"
        @cancel="close"
        @confirm="submit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import { pipelineApi } from '@/api/pipeline/pipeline';
  import RepositorySelect from '@/components/repository/RepositorySelect.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import ComboboxSelect, { type ComboboxOptionValue } from '@/components/ui/ComboboxSelect.vue';
  import SelectControl, { type SelectOptionValue } from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
  import type { VersionResp } from '@/gen/proto/orbit/v1/application/version';
  import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
  import { nowUnixTimestamp } from '@/utils/time';
  import {
    dockerArtifactsFromPipeline,
    pipelineVersionForkStrategyOptions,
  } from '../pipelineVariables';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      projectId: string | null;
      template?: PipelineResp;
      busy?: boolean;
    }>(),
    {
      template: undefined,
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
    'update:busy': [busy: boolean];
    created: [pipeline: PipelineResp];
  }>();

  const { t } = useI18n();
  const toast = useToast();
  const saving = ref(false);
  const applicationsLoading = ref(false);
  const applicationsLoadError = ref('');
  const applications = ref<ApplicationResp[]>([]);
  const versionsLoading = ref(false);
  const versions = ref<VersionResp[]>([]);
  const sourceVersion = ref<VersionResp>();
  const sourceVersionLoading = ref(false);
  const sourceVersionError = ref('');
  const submitError = ref('');

  const form = reactive({
    name: '',
    description: '',
    applicationId: '',
    repositoryId: '',
    versionForkStrategy: 'latest',
    fixedVersionId: '',
  });
  const errors = reactive({
    name: '',
    repositoryId: '',
    versionForkStrategy: '',
    fixedVersionId: '',
  });
  const artifactBindings = reactive<Record<string, string>>({});
  const artifactBindingErrors = reactive<Record<string, string>>({});

  let optionsRequestSeq = 0;
  let versionsRequestSeq = 0;
  let sourceVersionRequestSeq = 0;
  let active = true;

  const isBusy = computed(() => props.busy || saving.value);
  const versionForkStrategyOptions = computed(() =>
    pipelineVersionForkStrategyOptions.map((option) => ({
      value: option.value,
      label: t(option.labelKey),
    }))
  );
  const dockerArtifacts = computed(() => dockerArtifactsFromPipeline(props.template));
  const applicationOptions = computed(() =>
    applications.value.map((application) => ({ value: application.id, label: application.name }))
  );
  const versionOptions = computed(() =>
    versions.value.map((version) => ({
      value: version.id,
      label: version.label,
      description: version.status,
    }))
  );
  const componentOptions = computed(() =>
    (sourceVersion.value?.components || []).map((component) => ({
      value: component.name,
      label: component.name,
    }))
  );
  const selectedArtifactBindings = computed(() =>
    dockerArtifacts.value
      .map((artifact) => ({
        stage_id: artifact.stageId,
        artifact_name: artifact.name,
        component_name: String(artifactBindings[artifact.key] || '').trim(),
      }))
      .filter((binding) => binding.component_name)
  );

  function resetArtifactBindings() {
    for (const key of Object.keys(artifactBindings)) {
      delete artifactBindings[key];
    }
    for (const key of Object.keys(artifactBindingErrors)) {
      delete artifactBindingErrors[key];
    }
  }

  function resetDialogState() {
    optionsRequestSeq += 1;
    versionsRequestSeq += 1;
    sourceVersionRequestSeq += 1;
    applicationsLoading.value = false;
    applicationsLoadError.value = '';
    applications.value = [];
    versionsLoading.value = false;
    versions.value = [];
    sourceVersion.value = undefined;
    sourceVersionLoading.value = false;
    sourceVersionError.value = '';
    submitError.value = '';
    Object.assign(form, {
      name: props.template ? `${props.template.name} ${nowUnixTimestamp()}` : '',
      description: '',
      applicationId: '',
      repositoryId: '',
      versionForkStrategy: 'latest',
      fixedVersionId: '',
    });
    Object.assign(errors, {
      name: '',
      repositoryId: '',
      versionForkStrategy: '',
      fixedVersionId: '',
    });
    resetArtifactBindings();
  }

  async function loadApplications() {
    const projectId = props.projectId;
    if (!projectId) {
      return;
    }
    const requestSeq = ++optionsRequestSeq;
    applicationsLoading.value = true;
    applicationsLoadError.value = '';
    try {
      const response = await applicationApi.list(projectId, { per_page: 100 });
      if (
        !active ||
        !props.open ||
        requestSeq !== optionsRequestSeq ||
        props.projectId !== projectId
      ) {
        return;
      }
      applications.value = response.items;
    } catch (reason) {
      if (
        !active ||
        !props.open ||
        requestSeq !== optionsRequestSeq ||
        props.projectId !== projectId
      ) {
        return;
      }
      applicationsLoadError.value =
        reason instanceof Error ? reason.message : t('pipeline.toast.loadApplicationsFailed');
    } finally {
      if (active && requestSeq === optionsRequestSeq) {
        applicationsLoading.value = false;
      }
    }
  }

  async function loadSourceVersion() {
    const requestSeq = ++sourceVersionRequestSeq;
    sourceVersion.value = undefined;
    sourceVersionError.value = '';
    if (!form.applicationId || dockerArtifacts.value.length === 0) {
      sourceVersionLoading.value = false;
      return;
    }
    if (versions.value.length === 0) {
      sourceVersionLoading.value = false;
      sourceVersionError.value = t('pipeline.validation.noAvailableVersion');
      return;
    }
    if (form.versionForkStrategy === 'fixed' && !form.fixedVersionId) {
      sourceVersionLoading.value = false;
      return;
    }
    const versionId =
      form.versionForkStrategy === 'fixed' ? form.fixedVersionId : versions.value[0]?.id;
    if (!versionId) {
      sourceVersionLoading.value = false;
      return;
    }
    const projectId = props.projectId;
    if (!projectId) {
      sourceVersionLoading.value = false;
      return;
    }
    sourceVersionLoading.value = true;
    try {
      const detail = await applicationApi.getVersion(projectId, versionId);
      if (
        !active ||
        !props.open ||
        requestSeq !== sourceVersionRequestSeq ||
        props.projectId !== projectId
      ) {
        return;
      }
      sourceVersion.value = detail;
    } catch (reason) {
      if (
        !active ||
        !props.open ||
        requestSeq !== sourceVersionRequestSeq ||
        props.projectId !== projectId
      ) {
        return;
      }
      sourceVersionError.value =
        reason instanceof Error ? reason.message : t('pipeline.toast.loadSourceVersionFailed');
    } finally {
      if (active && requestSeq === sourceVersionRequestSeq) {
        sourceVersionLoading.value = false;
      }
    }
  }

  async function changeApplication(value: ComboboxOptionValue) {
    const requestSeq = ++versionsRequestSeq;
    sourceVersionRequestSeq += 1;
    form.applicationId = String(value || '');
    errors.fixedVersionId = '';
    form.fixedVersionId = '';
    resetArtifactBindings();
    versions.value = [];
    versionsLoading.value = false;
    sourceVersion.value = undefined;
    sourceVersionLoading.value = false;
    sourceVersionError.value = '';
    if (!form.applicationId || dockerArtifacts.value.length === 0) {
      return;
    }
    const projectId = props.projectId;
    if (!projectId) {
      return;
    }
    versionsLoading.value = true;
    try {
      const response = await applicationApi.listVersions(projectId, form.applicationId, {
        per_page: 100,
      });
      if (
        !active ||
        !props.open ||
        requestSeq !== versionsRequestSeq ||
        props.projectId !== projectId
      ) {
        return;
      }
      versions.value = response.items;
      await loadSourceVersion();
    } catch (reason) {
      if (
        !active ||
        !props.open ||
        requestSeq !== versionsRequestSeq ||
        props.projectId !== projectId
      ) {
        return;
      }
      sourceVersionError.value =
        reason instanceof Error ? reason.message : t('pipeline.toast.loadVersionsFailed');
    } finally {
      if (active && requestSeq === versionsRequestSeq) {
        versionsLoading.value = false;
      }
    }
  }

  async function changeVersionForkStrategy(value: SelectOptionValue) {
    const normalized = String(value || '');
    form.versionForkStrategy = normalized === 'fixed' ? 'fixed' : 'latest';
    errors.versionForkStrategy = '';
    errors.fixedVersionId = '';
    form.fixedVersionId = '';
    resetArtifactBindings();
    await loadSourceVersion();
  }

  async function changeFixedVersion(value: ComboboxOptionValue) {
    form.fixedVersionId = String(value || '');
    errors.fixedVersionId = '';
    resetArtifactBindings();
    await loadSourceVersion();
  }

  function clearArtifactBindingError(key: string) {
    delete artifactBindingErrors[key];
  }

  watch(
    () => [props.open, props.template?.id, props.projectId] as const,
    ([open]) => {
      resetDialogState();
      if (open && props.template) {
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

  async function submit() {
    if (
      isBusy.value ||
      applicationsLoading.value ||
      versionsLoading.value ||
      sourceVersionLoading.value
    ) {
      return;
    }
    for (const key of Object.keys(artifactBindingErrors)) {
      delete artifactBindingErrors[key];
    }
    const needsVersionBinding = dockerArtifacts.value.length > 0 && Boolean(form.applicationId);
    const selectedComponents = new Map<string, string>();
    if (needsVersionBinding) {
      for (const artifact of dockerArtifacts.value) {
        const componentName = String(artifactBindings[artifact.key] || '').trim();
        if (!componentName) {
          artifactBindingErrors[artifact.key] = t('pipeline.validation.componentRequired');
          continue;
        }
        if (selectedComponents.has(componentName)) {
          artifactBindingErrors[artifact.key] = t('pipeline.validation.duplicateDockerComponent');
        } else {
          selectedComponents.set(componentName, artifact.key);
        }
      }
    }
    const bindings = needsVersionBinding ? selectedArtifactBindings.value : [];

    errors.name = form.name.trim() ? '' : t('pipeline.validation.pipelineNameRequired');
    errors.repositoryId = form.repositoryId ? '' : t('pipeline.validation.repositoryRequired');
    errors.versionForkStrategy =
      needsVersionBinding && !form.versionForkStrategy
        ? t('pipeline.validation.versionStrategyRequired')
        : '';
    errors.fixedVersionId =
      needsVersionBinding && form.versionForkStrategy === 'fixed' && !form.fixedVersionId
        ? t('pipeline.validation.fixedVersionRequired')
        : '';
    if (needsVersionBinding && !sourceVersion.value) {
      for (const artifact of dockerArtifacts.value) {
        artifactBindingErrors[artifact.key] = t('pipeline.validation.sourceVersionNotLoaded');
      }
    }
    submitError.value = '';
    const template = props.template;
    if (
      !template ||
      Object.values(errors).some(Boolean) ||
      Object.values(artifactBindingErrors).some(Boolean)
    ) {
      return;
    }
    const projectId = props.projectId;
    if (!projectId) {
      submitError.value = t('pipeline.selectProjectFirst');
      return;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const pipeline = await pipelineApi.instantiate(projectId, template.id, {
        name: form.name.trim(),
        description: form.description,
        application_id: form.applicationId || undefined,
        repository_id: form.repositoryId,
        version_fork_strategy: needsVersionBinding ? form.versionForkStrategy : undefined,
        fixed_version_id:
          needsVersionBinding && form.versionForkStrategy === 'fixed'
            ? form.fixedVersionId
            : undefined,
        artifact_bindings: bindings,
      });
      if (
        !active ||
        !props.open ||
        props.projectId !== projectId ||
        props.template?.id !== template.id
      ) {
        return;
      }
      emit('update:open', false);
      toast.success(t('pipeline.toast.appPipelineCreated'));
      emit('created', pipeline);
    } catch (reason) {
      if (
        active &&
        props.open &&
        props.projectId === projectId &&
        props.template?.id === template.id
      ) {
        submitError.value =
          reason instanceof Error ? reason.message : t('pipeline.toast.createAppPipelineFailed');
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
    optionsRequestSeq += 1;
    versionsRequestSeq += 1;
    sourceVersionRequestSeq += 1;
  });
</script>
