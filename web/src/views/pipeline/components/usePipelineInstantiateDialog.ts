import { computed, onUnmounted, reactive, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { pipelineApi } from '@/api/pipeline/pipeline';
import { useToast } from '@/composables/useToast';
import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
import { nowUnixTimestamp } from '@/utils/time';
import {
  usePipelineInstantiateSources,
  type PipelineInstantiateErrorState,
  type PipelineInstantiateFormState,
} from './usePipelineInstantiateSources';

export interface PipelineInstantiateDialogProps {
  open: boolean;
  projectId: string | null;
  template?: PipelineResp;
  busy?: boolean;
}

export interface PipelineInstantiateDialogEmit {
  (event: 'update:open', open: boolean): void;
  (event: 'update:busy', busy: boolean): void;
  (event: 'created', pipeline: PipelineResp): void;
}

export function usePipelineInstantiateDialog(
  props: PipelineInstantiateDialogProps,
  emit: PipelineInstantiateDialogEmit
) {
  const { t } = useI18n();
  const toast = useToast();
  const saving = ref(false);
  const submitError = ref('');

  const form = reactive<PipelineInstantiateFormState>({
    name: '',
    description: '',
    applicationId: '',
    repositoryId: '',
    versionForkStrategy: 'latest',
    fixedVersionId: '',
  });
  const errors = reactive<PipelineInstantiateErrorState>({
    name: '',
    repositoryId: '',
    versionForkStrategy: '',
    fixedVersionId: '',
  });
  const artifactBindings = reactive<Record<string, string>>({});
  const artifactBindingErrors = reactive<Record<string, string>>({});

  let active = true;

  function resetArtifactBindings() {
    for (const key of Object.keys(artifactBindings)) {
      delete artifactBindings[key];
    }
    for (const key of Object.keys(artifactBindingErrors)) {
      delete artifactBindingErrors[key];
    }
  }

  const sources = usePipelineInstantiateSources({
    open: () => props.open,
    projectId: () => props.projectId,
    template: () => props.template,
    isActive: () => active,
    form,
    errors,
    resetArtifactBindings,
  });

  const isBusy = computed(() => Boolean(props.busy) || saving.value);
  const selectedArtifactBindings = computed(() =>
    sources.dockerArtifacts.value
      .map((artifact) => ({
        stage_id: artifact.stageId,
        artifact_name: artifact.name,
        component_name: String(artifactBindings[artifact.key] || '').trim(),
      }))
      .filter((binding) => binding.component_name)
  );

  function resetDialogState() {
    sources.resetSources();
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

  function clearArtifactBindingError(key: string) {
    delete artifactBindingErrors[key];
  }

  watch(
    () => [props.open, props.template?.id, props.projectId] as const,
    ([open]) => {
      resetDialogState();
      if (open && props.template) {
        void sources.loadApplications();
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
      sources.applicationsLoading.value ||
      sources.versionsLoading.value ||
      sources.sourceVersionLoading.value
    ) {
      return;
    }
    for (const key of Object.keys(artifactBindingErrors)) {
      delete artifactBindingErrors[key];
    }
    const needsVersionBinding =
      sources.dockerArtifacts.value.length > 0 && Boolean(form.applicationId);
    const selectedComponents = new Map<string, string>();
    if (needsVersionBinding) {
      for (const artifact of sources.dockerArtifacts.value) {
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
    if (needsVersionBinding && !sources.sourceVersion.value) {
      for (const artifact of sources.dockerArtifacts.value) {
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
    sources.cancelPendingSources();
  });

  return {
    form,
    errors,
    artifactBindings,
    artifactBindingErrors,
    submitError,
    isBusy,
    applicationsLoading: sources.applicationsLoading,
    applicationsLoadError: sources.applicationsLoadError,
    versionsLoading: sources.versionsLoading,
    sourceVersionLoading: sources.sourceVersionLoading,
    sourceVersionError: sources.sourceVersionError,
    versionForkStrategyOptions: sources.versionForkStrategyOptions,
    dockerArtifacts: sources.dockerArtifacts,
    applicationOptions: sources.applicationOptions,
    versionOptions: sources.versionOptions,
    componentOptions: sources.componentOptions,
    changeApplication: sources.changeApplication,
    changeVersionForkStrategy: sources.changeVersionForkStrategy,
    changeFixedVersion: sources.changeFixedVersion,
    clearArtifactBindingError,
    close,
    handleOpenChange,
    submit,
  };
}
