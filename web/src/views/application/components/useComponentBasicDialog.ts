import { computed, onUnmounted, reactive, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { applicationApi } from '@/api/application/application';
import type { ComboboxOptionValue } from '@/components/ui/ComboboxSelect.vue';
import { useToast } from '@/composables/useToast';
import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
import {
  componentBasicRequestFromForm,
  componentCreateRequestFromForm,
  componentFormErrorMessage,
  componentFormFromResponse,
  emptyComponentForm,
  validateComponentBasicFields,
  type ComponentBasicFieldErrors,
} from '../componentForm';
import { useComponentRegistryArtifacts } from './useComponentRegistryArtifacts';

export interface ComponentBasicDialogProps {
  open: boolean;
  projectId: string | null;
  versionId: string;
  component?: VersionComponentResp;
  busy?: boolean;
}

export interface ComponentBasicDialogEmit {
  (event: 'update:open', open: boolean): void;
  (event: 'update:busy', busy: boolean): void;
  (event: 'saved', component: VersionComponentResp): void;
}

export function useComponentBasicDialog(
  props: ComponentBasicDialogProps,
  emit: ComponentBasicDialogEmit
) {
  const { t } = useI18n();
  const toast = useToast();

  const saving = ref(false);
  const submitError = ref('');
  const form = reactive(emptyComponentForm());
  const errors = reactive<ComponentBasicFieldErrors>({
    name: '',
    image: '',
    pullPolicy: '',
    restartPolicy: '',
  });
  const artifactError = ref('');

  let active = true;

  const artifacts = useComponentRegistryArtifacts({
    projectId: () => props.projectId,
    registryId: () => form.artifact_registry_id,
    isActive: () => active,
  });

  onUnmounted(() => {
    active = false;
    artifacts.cancelPendingArtifacts();
  });

  const isEdit = computed(() => Boolean(props.component));
  const isBusy = computed(() => saving.value || Boolean(props.busy));

  const selectedRegistryLabel = computed(() => {
    if (
      props.component &&
      props.component.artifact_registry_id &&
      form.artifact_registry_id === props.component.artifact_registry_id
    ) {
      return props.component.artifact_registry_name || undefined;
    }
    return undefined;
  });

  function handleRegistryChange(nextRegistryId: string) {
    if (form.artifact_registry_id === nextRegistryId) {
      return;
    }
    form.artifact_registry_id = nextRegistryId;
    form.artifact_id = '';
    form.image = '';
    artifacts.clearSelectedArtifact();
    errors.image = '';
    artifactError.value = '';
    artifacts.clearRegistryArtifacts();
    if (nextRegistryId) {
      void artifacts.loadRegistryArtifacts(nextRegistryId, 1, false);
    }
  }

  function handleArtifactSelect(value: ComboboxOptionValue) {
    const id = String(value ?? '');
    artifactError.value = '';
    if (!id) {
      form.artifact_id = '';
      form.image = '';
      artifacts.clearSelectedArtifact();
      return;
    }
    form.artifact_id = id;
    const selectedImageRef = artifacts.selectArtifactById(id);
    if (selectedImageRef !== undefined) {
      form.image = selectedImageRef;
    }
  }

  function resetErrors() {
    Object.assign(errors, { name: '', image: '', pullPolicy: '', restartPolicy: '' });
    artifactError.value = '';
    submitError.value = '';
  }

  watch(
    () => [props.open, props.component] as const,
    ([open, component]) => {
      resetErrors();
      artifacts.clearRegistryArtifacts();
      artifacts.clearSelectedArtifact();
      if (open) {
        Object.assign(
          form,
          component ? componentFormFromResponse(component) : emptyComponentForm()
        );
        if (component?.artifact_registry_id) {
          artifacts.hydrateSelectedArtifact(component);
          void artifacts.loadRegistryArtifacts(component.artifact_registry_id, 1, false);
        }
      }
    },
    { immediate: true }
  );

  function close() {
    if (!saving.value) {
      emit('update:open', false);
    }
  }

  function handleOpenChange(openValue: boolean) {
    if (!openValue) {
      close();
    }
  }

  async function submit() {
    if (isBusy.value || !props.versionId) {
      return;
    }
    submitError.value = '';
    artifactError.value = '';

    const hasRegistry = Boolean(form.artifact_registry_id.trim());
    const baseErrors = validateComponentBasicFields(form);
    if (hasRegistry) {
      Object.assign(errors, { ...baseErrors, image: '' });
      if (!form.artifact_id.trim()) {
        artifactError.value = 'application.componentDetail.validation.artifactRequired';
      }
      if (errors.name || errors.pullPolicy || errors.restartPolicy || artifactError.value) {
        return;
      }
      if (!form.image.trim() && artifacts.selectedArtifactImageRef.value) {
        form.image = artifacts.selectedArtifactImageRef.value;
      }
    } else {
      Object.assign(errors, baseErrors);
      if (errors.name || errors.image || errors.pullPolicy || errors.restartPolicy) {
        return;
      }
    }

    if (!props.projectId) {
      submitError.value = t('application.toast.selectProjectRequired');
      return;
    }

    const requestForm = hasRegistry
      ? form
      : {
          ...form,
          artifact_registry_id: '',
          artifact_id:
            props.component &&
            !props.component.artifact_registry_id &&
            props.component.artifact_id &&
            form.artifact_id === props.component.artifact_id &&
            form.image.trim() === props.component.image.trim()
              ? props.component.artifact_id
              : '',
        };

    if (props.component) {
      const result = componentBasicRequestFromForm(requestForm);
      if (!result.valid) {
        submitError.value = componentFormErrorMessage(t, result.error);
        return;
      }
      saving.value = true;
      emit('update:busy', true);
      try {
        const updated = await applicationApi.updateVersionComponentBasic(
          props.projectId,
          props.versionId,
          props.component.id,
          result.value
        );
        emit('saved', updated);
        emit('update:open', false);
        toast.success(t('application.toast.updateSuccess'));
      } catch (error) {
        submitError.value =
          error instanceof Error ? error.message : t('application.toast.updateFailed');
      } finally {
        saving.value = false;
        emit('update:busy', false);
      }
      return;
    }

    const result = componentCreateRequestFromForm(requestForm);
    if (!result.valid) {
      submitError.value = componentFormErrorMessage(t, result.error);
      return;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const created = await applicationApi.createVersionComponent(
        props.projectId,
        props.versionId,
        result.value
      );
      emit('saved', created);
      emit('update:open', false);
      toast.success(t('application.toast.updateSuccess'));
    } catch (error) {
      submitError.value =
        error instanceof Error ? error.message : t('application.toast.updateFailed');
    } finally {
      saving.value = false;
      emit('update:busy', false);
    }
  }

  return {
    submitError,
    form,
    errors,
    artifactError,
    isEdit,
    isBusy,
    selectedRegistryLabel,
    artifactsLoading: artifacts.artifactsLoading,
    artifactLoadError: artifacts.artifactLoadError,
    artifactsHasMore: artifacts.artifactsHasMore,
    artifactOptions: artifacts.artifactOptions,
    handleRegistryChange,
    handleArtifactSearch: artifacts.handleArtifactSearch,
    loadMoreArtifacts: artifacts.loadMoreArtifacts,
    handleArtifactSelect,
    close,
    handleOpenChange,
    submit,
  };
}
