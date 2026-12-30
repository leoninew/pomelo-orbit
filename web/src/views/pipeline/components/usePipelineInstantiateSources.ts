import { computed, ref, type ComputedRef } from 'vue';
import { useI18n } from 'vue-i18n';
import { applicationApi } from '@/api/application/application';
import type { ComboboxOptionValue } from '@/components/ui/ComboboxSelect.vue';
import type { SelectOptionValue } from '@/components/ui/SelectControl.vue';
import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
import type { VersionResp } from '@/gen/proto/orbit/v1/application/version';
import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
import {
  dockerArtifactsFromPipeline,
  pipelineVersionForkStrategyOptions,
} from '../pipelineVariables';

export interface PipelineInstantiateFormState {
  name: string;
  description: string;
  applicationId: string;
  repositoryId: string;
  versionForkStrategy: string;
  fixedVersionId: string;
}

export interface PipelineInstantiateErrorState {
  name: string;
  repositoryId: string;
  versionForkStrategy: string;
  fixedVersionId: string;
}

interface UsePipelineInstantiateSourcesOptions {
  open: () => boolean;
  projectId: () => string | null;
  template: () => PipelineResp | undefined;
  isActive: () => boolean;
  form: PipelineInstantiateFormState;
  errors: PipelineInstantiateErrorState;
  resetArtifactBindings: () => void;
}

export function usePipelineInstantiateSources(options: UsePipelineInstantiateSourcesOptions) {
  const { t } = useI18n();

  const applicationsLoading = ref(false);
  const applicationsLoadError = ref('');
  const applications = ref<ApplicationResp[]>([]);
  const versionsLoading = ref(false);
  const versions = ref<VersionResp[]>([]);
  const sourceVersion = ref<VersionResp>();
  const sourceVersionLoading = ref(false);
  const sourceVersionError = ref('');

  let optionsRequestSeq = 0;
  let versionsRequestSeq = 0;
  let sourceVersionRequestSeq = 0;

  const versionForkStrategyOptions = computed(() =>
    pipelineVersionForkStrategyOptions.map((option) => ({
      value: option.value,
      label: t(option.labelKey),
    }))
  );
  const dockerArtifacts: ComputedRef<ReturnType<typeof dockerArtifactsFromPipeline>> = computed(
    () => dockerArtifactsFromPipeline(options.template())
  );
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

  function cancelPendingSources() {
    optionsRequestSeq += 1;
    versionsRequestSeq += 1;
    sourceVersionRequestSeq += 1;
  }

  function resetSources() {
    cancelPendingSources();
    applicationsLoading.value = false;
    applicationsLoadError.value = '';
    applications.value = [];
    versionsLoading.value = false;
    versions.value = [];
    sourceVersion.value = undefined;
    sourceVersionLoading.value = false;
    sourceVersionError.value = '';
  }

  async function loadApplications() {
    const projectId = options.projectId();
    if (!projectId) {
      return;
    }
    const requestSeq = ++optionsRequestSeq;
    applicationsLoading.value = true;
    applicationsLoadError.value = '';
    try {
      const response = await applicationApi.list(projectId, { per_page: 100 });
      if (
        !options.isActive() ||
        !options.open() ||
        requestSeq !== optionsRequestSeq ||
        options.projectId() !== projectId
      ) {
        return;
      }
      applications.value = response.items;
    } catch (reason) {
      if (
        !options.isActive() ||
        !options.open() ||
        requestSeq !== optionsRequestSeq ||
        options.projectId() !== projectId
      ) {
        return;
      }
      applicationsLoadError.value =
        reason instanceof Error ? reason.message : t('pipeline.toast.loadApplicationsFailed');
    } finally {
      if (options.isActive() && requestSeq === optionsRequestSeq) {
        applicationsLoading.value = false;
      }
    }
  }

  async function loadSourceVersion() {
    const requestSeq = ++sourceVersionRequestSeq;
    sourceVersion.value = undefined;
    sourceVersionError.value = '';
    if (!options.form.applicationId || dockerArtifacts.value.length === 0) {
      sourceVersionLoading.value = false;
      return;
    }
    if (versions.value.length === 0) {
      sourceVersionLoading.value = false;
      sourceVersionError.value = t('pipeline.validation.noAvailableVersion');
      return;
    }
    if (options.form.versionForkStrategy === 'fixed' && !options.form.fixedVersionId) {
      sourceVersionLoading.value = false;
      return;
    }
    const versionId =
      options.form.versionForkStrategy === 'fixed'
        ? options.form.fixedVersionId
        : versions.value[0]?.id;
    if (!versionId) {
      sourceVersionLoading.value = false;
      return;
    }
    const projectId = options.projectId();
    if (!projectId) {
      sourceVersionLoading.value = false;
      return;
    }
    sourceVersionLoading.value = true;
    try {
      const detail = await applicationApi.getVersion(projectId, versionId);
      if (
        !options.isActive() ||
        !options.open() ||
        requestSeq !== sourceVersionRequestSeq ||
        options.projectId() !== projectId
      ) {
        return;
      }
      sourceVersion.value = detail;
    } catch (reason) {
      if (
        !options.isActive() ||
        !options.open() ||
        requestSeq !== sourceVersionRequestSeq ||
        options.projectId() !== projectId
      ) {
        return;
      }
      sourceVersionError.value =
        reason instanceof Error ? reason.message : t('pipeline.toast.loadSourceVersionFailed');
    } finally {
      if (options.isActive() && requestSeq === sourceVersionRequestSeq) {
        sourceVersionLoading.value = false;
      }
    }
  }

  async function changeApplication(value: ComboboxOptionValue) {
    const requestSeq = ++versionsRequestSeq;
    sourceVersionRequestSeq += 1;
    options.form.applicationId = String(value || '');
    options.errors.fixedVersionId = '';
    options.form.fixedVersionId = '';
    options.resetArtifactBindings();
    versions.value = [];
    versionsLoading.value = false;
    sourceVersion.value = undefined;
    sourceVersionLoading.value = false;
    sourceVersionError.value = '';
    if (!options.form.applicationId || dockerArtifacts.value.length === 0) {
      return;
    }
    const projectId = options.projectId();
    if (!projectId) {
      return;
    }
    versionsLoading.value = true;
    try {
      const response = await applicationApi.listVersions(projectId, options.form.applicationId, {
        per_page: 100,
      });
      if (
        !options.isActive() ||
        !options.open() ||
        requestSeq !== versionsRequestSeq ||
        options.projectId() !== projectId
      ) {
        return;
      }
      versions.value = response.items;
      await loadSourceVersion();
    } catch (reason) {
      if (
        !options.isActive() ||
        !options.open() ||
        requestSeq !== versionsRequestSeq ||
        options.projectId() !== projectId
      ) {
        return;
      }
      sourceVersionError.value =
        reason instanceof Error ? reason.message : t('pipeline.toast.loadVersionsFailed');
    } finally {
      if (options.isActive() && requestSeq === versionsRequestSeq) {
        versionsLoading.value = false;
      }
    }
  }

  async function changeVersionForkStrategy(value: SelectOptionValue) {
    const normalized = String(value || '');
    options.form.versionForkStrategy = normalized === 'fixed' ? 'fixed' : 'latest';
    options.errors.versionForkStrategy = '';
    options.errors.fixedVersionId = '';
    options.form.fixedVersionId = '';
    options.resetArtifactBindings();
    await loadSourceVersion();
  }

  async function changeFixedVersion(value: ComboboxOptionValue) {
    options.form.fixedVersionId = String(value || '');
    options.errors.fixedVersionId = '';
    options.resetArtifactBindings();
    await loadSourceVersion();
  }

  return {
    applicationsLoading,
    applicationsLoadError,
    versionsLoading,
    sourceVersion,
    sourceVersionLoading,
    sourceVersionError,
    versionForkStrategyOptions,
    dockerArtifacts,
    applicationOptions,
    versionOptions,
    componentOptions,
    cancelPendingSources,
    resetSources,
    loadApplications,
    changeApplication,
    changeVersionForkStrategy,
    changeFixedVersion,
  };
}
