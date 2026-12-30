<template>
  <AppDialog
    :open="open"
    :title="
      isEdit
        ? t('application.versionDetail.dialog.editComponent')
        : t('application.versionDetail.dialog.addComponent')
    "
    width-class="w-[min(640px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form novalidate @submit.prevent="submit">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div>
          <label for="component-basic-name" class="app-field-label mb-1.5 block">
            {{ t('application.detail.fields.component') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-basic-name"
            v-model="form.name"
            :class="errors.name ? 'app-input-error' : ''"
            type="text"
            :placeholder="isEdit ? undefined : t('application.detail.placeholders.componentName')"
            :aria-invalid="errors.name ? 'true' : undefined"
            :aria-describedby="errors.name ? 'component-basic-name-error' : undefined"
            @input="errors.name = ''"
          />
          <p
            v-if="errors.name"
            id="component-basic-name-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.name) }}
          </p>
        </div>

        <div class="sm:col-span-2">
          <span class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.imageSource') }}
          </span>
          <AppSegmentedControl
            :model-value="imageSourceMode"
            :items="imageSourceOptions"
            :aria-label="t('application.componentDetail.fields.imageSource')"
            @update:model-value="handleImageSourceChange"
          />
        </div>

        <template v-if="imageSourceMode === 'registry'">
          <div class="sm:col-span-2">
            <label for="component-basic-registry" class="app-field-label mb-1.5 block">
              {{ t('application.componentDetail.fields.artifactRegistry') }}
              <span class="text-destructive">*</span>
            </label>
            <ArtifactRegistrySelect
              id="component-basic-registry"
              :model-value="form.artifact_registry_id"
              :project-id="projectId"
              :selected-label="selectedRegistryLabel"
              :placeholder="t('application.componentDetail.placeholders.selectArtifactRegistry')"
              :invalid="Boolean(registryError)"
              :aria-invalid="registryError ? 'true' : undefined"
              :aria-describedby="registryError ? 'component-basic-registry-error' : undefined"
              :disabled="isBusy"
              @update:model-value="handleRegistryChange"
            />
            <p
              v-if="registryError"
              id="component-basic-registry-error"
              class="app-field-error"
              role="alert"
            >
              {{ t(registryError) }}
            </p>
          </div>

          <div class="sm:col-span-2">
            <label for="component-basic-artifact" class="app-field-label mb-1.5 block">
              {{ t('application.componentDetail.fields.registryArtifact') }}
              <span class="text-destructive">*</span>
            </label>
            <ComboboxSelect
              id="component-basic-artifact"
              :model-value="form.artifact_id"
              :options="artifactOptions"
              :placeholder="t('application.componentDetail.placeholders.selectRegistryArtifact')"
              :empty-text="
                artifactLoadError || t('application.componentDetail.hints.registryArtifactsEmpty')
              "
              :loading="artifactsLoading"
              :has-more="artifactsHasMore"
              :filter-options="false"
              :invalid="Boolean(artifactError)"
              :aria-invalid="artifactError ? 'true' : undefined"
              :aria-describedby="artifactError ? 'component-basic-artifact-error' : undefined"
              :disabled="isBusy || !form.artifact_registry_id"
              @update:model-value="handleArtifactSelect"
              @search="handleArtifactSearch"
              @load-more="loadMoreArtifacts"
            />
            <p
              v-if="artifactError"
              id="component-basic-artifact-error"
              class="app-field-error"
              role="alert"
            >
              {{ t(artifactError) }}
            </p>
          </div>
        </template>

        <div v-else class="sm:col-span-2">
          <label for="component-basic-image" class="app-field-label mb-1.5 block">
            {{ t('application.detail.fields.image') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-basic-image"
            v-model="form.image"
            :class="errors.image ? 'app-input-error' : ''"
            type="text"
            :placeholder="isEdit ? undefined : t('application.detail.placeholders.componentImage')"
            :aria-invalid="errors.image ? 'true' : undefined"
            :aria-describedby="errors.image ? 'component-basic-image-error' : undefined"
            @input="errors.image = ''"
          />
          <p
            v-if="errors.image"
            id="component-basic-image-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.image) }}
          </p>
        </div>

        <div>
          <label for="component-basic-pull-policy" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.pullPolicy') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="component-basic-pull-policy"
            v-model="form.pull_policy"
            :invalid="Boolean(errors.pullPolicy)"
            :aria-invalid="errors.pullPolicy ? 'true' : undefined"
            :aria-describedby="errors.pullPolicy ? 'component-basic-pull-policy-error' : undefined"
            :placeholder="t('common.notSet')"
            :options="componentPullPolicyValues"
            @update:model-value="errors.pullPolicy = ''"
          />
          <p
            v-if="errors.pullPolicy"
            id="component-basic-pull-policy-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.pullPolicy) }}
          </p>
        </div>
        <div>
          <label for="component-basic-restart-policy" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.restartPolicy') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="component-basic-restart-policy"
            v-model="form.restart_policy"
            :invalid="Boolean(errors.restartPolicy)"
            :aria-invalid="errors.restartPolicy ? 'true' : undefined"
            :aria-describedby="
              errors.restartPolicy ? 'component-basic-restart-policy-error' : undefined
            "
            :options="componentRestartPolicyValues"
            @update:model-value="errors.restartPolicy = ''"
          />
          <p
            v-if="errors.restartPolicy"
            id="component-basic-restart-policy-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.restartPolicy) }}
          </p>
        </div>
        <div class="sm:col-span-2">
          <label for="component-basic-entrypoint" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.containerEntrypoint') }}
          </label>
          <AppTextarea
            id="component-basic-entrypoint"
            v-model="form.entrypoint"
            class="app-code-content"
            rows="3"
          />
        </div>
        <div class="sm:col-span-2">
          <label for="component-basic-command" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.command') }}
          </label>
          <AppTextarea
            id="component-basic-command"
            v-model="form.command"
            class="app-code-content"
            rows="3"
          />
        </div>
        <ComponentIdentityFields
          v-if="!isEdit"
          v-model:user="form.user"
          v-model:groups="form.group_add"
          class="sm:col-span-2"
        />
      </div>
      <p v-if="submitError" class="app-field-error mt-3" role="alert">
        {{ submitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="isEdit ? t('common.save') : t('common.create')"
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
  import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
  import ComponentIdentityFields from '@/components/application/ComponentIdentityFields.vue';
  import ArtifactRegistrySelect from '@/components/artifact_registry/ArtifactRegistrySelect.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppSegmentedControl from '@/components/ui/AppSegmentedControl.vue';
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import ComboboxSelect, {
    type ComboboxOption,
    type ComboboxOptionValue,
  } from '@/components/ui/ComboboxSelect.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
  import type { ArtifactResp } from '@/gen/proto/orbit/v1/pipeline_run/artifact';
  import {
    componentBasicRequestFromForm,
    componentCreateRequestFromForm,
    componentFormErrorMessage,
    componentFormFromResponse,
    componentPullPolicyValues,
    componentRestartPolicyValues,
    emptyComponentForm,
    validateComponentBasicFields,
    type ComponentBasicFieldErrors,
  } from '../componentForm';

  type ImageSourceMode = 'custom' | 'registry';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      projectId: string | null;
      versionId: string;
      component?: VersionComponentResp;
      busy?: boolean;
    }>(),
    {
      component: undefined,
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
    'update:busy': [busy: boolean];
    saved: [component: VersionComponentResp];
  }>();

  const { t } = useI18n();
  const toast = useToast();

  const saving = ref(false);
  const submitError = ref('');
  const imageSourceMode = ref<ImageSourceMode>('custom');
  const form = reactive(emptyComponentForm());
  const errors = reactive<ComponentBasicFieldErrors>({
    name: '',
    image: '',
    pullPolicy: '',
    restartPolicy: '',
  });
  const registryError = ref('');
  const artifactError = ref('');

  const registryArtifacts = ref<ArtifactResp[]>([]);
  const artifactsLoading = ref(false);
  const artifactLoadError = ref('');
  const artifactSearchTerm = ref('');
  const artifactPage = ref(1);
  const artifactTotalPages = ref(1);
  const selectedArtifactImageRef = ref('');
  const selectedArtifactOption = ref<ComboboxOption>();

  let active = true;
  let artifactSeq = 0;
  let artifactAbort: AbortController | undefined;

  onUnmounted(() => {
    active = false;
    artifactSeq += 1;
    artifactAbort?.abort();
  });

  const isEdit = computed(() => Boolean(props.component));
  const isBusy = computed(() => saving.value || props.busy);

  const imageSourceOptions = computed(() => [
    { value: 'custom', label: t('application.componentDetail.imageSources.custom') },
    { value: 'registry', label: t('application.componentDetail.imageSources.registry') },
  ]);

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

  const artifactsHasMore = computed(() => artifactPage.value < artifactTotalPages.value);

  function toArtifactOption(artifact: ArtifactResp): ComboboxOption {
    const label = artifact.image_name
      ? `${artifact.image_name}:${artifact.tag || 'latest'}`
      : artifact.image_ref;
    const commit = artifact.source_commit_sha ? artifact.source_commit_sha.slice(0, 8) : '';
    return {
      value: artifact.id,
      label,
      description: commit || undefined,
    };
  }

  const artifactOptions = computed<ComboboxOption[]>(() => {
    const mapped = registryArtifacts.value.map(toArtifactOption);
    const current = selectedArtifactOption.value;
    if (current && !mapped.some((item) => item.value === current.value)) {
      return [current, ...mapped];
    }
    return mapped;
  });

  function clearRegistryArtifacts() {
    artifactSeq += 1;
    artifactAbort?.abort();
    artifactAbort = undefined;
    registryArtifacts.value = [];
    artifactsLoading.value = false;
    artifactLoadError.value = '';
    artifactSearchTerm.value = '';
    artifactPage.value = 1;
    artifactTotalPages.value = 1;
  }

  async function loadRegistryArtifacts(registryId: string, page: number, append: boolean) {
    const projectId = props.projectId;
    if (!projectId || !registryId) {
      return;
    }
    const seq = ++artifactSeq;
    artifactAbort?.abort();
    const controller = new AbortController();
    artifactAbort = controller;
    artifactsLoading.value = true;
    artifactLoadError.value = '';
    try {
      const resp = await artifactRegistryApi.listArtifacts(
        projectId,
        registryId,
        {
          page,
          per_page: 20,
          search: artifactSearchTerm.value.trim() || undefined,
        },
        controller.signal
      );
      if (
        !active ||
        seq !== artifactSeq ||
        props.projectId !== projectId ||
        form.artifact_registry_id !== registryId
      ) {
        return;
      }
      registryArtifacts.value = append ? [...registryArtifacts.value, ...resp.items] : resp.items;
      artifactPage.value = resp.page;
      artifactTotalPages.value = Math.max(1, resp.pages);
    } catch (error) {
      if (
        !active ||
        seq !== artifactSeq ||
        props.projectId !== projectId ||
        form.artifact_registry_id !== registryId
      ) {
        return;
      }
      artifactLoadError.value =
        error instanceof Error
          ? error.message
          : t('application.componentDetail.hints.registryArtifactsLoadFailed');
    } finally {
      if (artifactAbort === controller) {
        artifactAbort = undefined;
      }
      if (active && seq === artifactSeq) {
        artifactsLoading.value = false;
      }
    }
  }

  function clearImageValidationErrors() {
    errors.image = '';
    registryError.value = '';
    artifactError.value = '';
  }

  function handleImageSourceChange(nextModeValue: string) {
    const nextMode = nextModeValue as ImageSourceMode;
    if (imageSourceMode.value === nextMode) {
      return;
    }
    clearImageValidationErrors();
    imageSourceMode.value = nextMode;
    if (nextMode === 'registry') {
      form.artifact_id = '';
      form.image = '';
      selectedArtifactImageRef.value = '';
      selectedArtifactOption.value = undefined;
      return;
    }
    form.artifact_registry_id = '';
    form.artifact_id = '';
    selectedArtifactImageRef.value = '';
    selectedArtifactOption.value = undefined;
    clearRegistryArtifacts();
  }

  function handleRegistryChange(nextRegistryId: string) {
    if (form.artifact_registry_id === nextRegistryId) {
      return;
    }
    form.artifact_registry_id = nextRegistryId;
    form.artifact_id = '';
    form.image = '';
    selectedArtifactImageRef.value = '';
    selectedArtifactOption.value = undefined;
    registryError.value = '';
    artifactError.value = '';
    clearRegistryArtifacts();
    if (nextRegistryId) {
      void loadRegistryArtifacts(nextRegistryId, 1, false);
    }
  }

  function handleArtifactSearch(term: string) {
    artifactSearchTerm.value = term;
    if (form.artifact_registry_id) {
      void loadRegistryArtifacts(form.artifact_registry_id, 1, false);
    }
  }

  function loadMoreArtifacts() {
    if (
      !form.artifact_registry_id ||
      artifactsLoading.value ||
      artifactPage.value >= artifactTotalPages.value
    ) {
      return;
    }
    void loadRegistryArtifacts(form.artifact_registry_id, artifactPage.value + 1, true);
  }

  function handleArtifactSelect(value: ComboboxOptionValue) {
    const id = String(value ?? '');
    artifactError.value = '';
    if (!id) {
      form.artifact_id = '';
      form.image = '';
      selectedArtifactImageRef.value = '';
      selectedArtifactOption.value = undefined;
      return;
    }
    const found = registryArtifacts.value.find((item) => item.id === id);
    form.artifact_id = id;
    if (found) {
      form.image = found.image_ref;
      selectedArtifactImageRef.value = found.image_ref;
      selectedArtifactOption.value = toArtifactOption(found);
    }
  }

  function resetErrors() {
    Object.assign(errors, { name: '', image: '', pullPolicy: '', restartPolicy: '' });
    registryError.value = '';
    artifactError.value = '';
    submitError.value = '';
  }

  watch(
    () => [props.open, props.component] as const,
    ([open, component]) => {
      resetErrors();
      clearRegistryArtifacts();
      selectedArtifactImageRef.value = '';
      selectedArtifactOption.value = undefined;
      if (open) {
        Object.assign(
          form,
          component ? componentFormFromResponse(component) : emptyComponentForm()
        );
        imageSourceMode.value = component?.artifact_registry_id ? 'registry' : 'custom';
        if (component?.artifact_registry_id) {
          if (component.artifact_id) {
            selectedArtifactImageRef.value = component.artifact_image_ref || component.image;
            selectedArtifactOption.value = {
              value: component.artifact_id,
              label: component.artifact_image_ref || component.artifact_name || component.image,
              description: component.artifact_source_commit_sha
                ? component.artifact_source_commit_sha.slice(0, 8)
                : undefined,
            };
          }
          void loadRegistryArtifacts(component.artifact_registry_id, 1, false);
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
    registryError.value = '';
    artifactError.value = '';

    const isRegistryMode = imageSourceMode.value === 'registry';
    const baseErrors = validateComponentBasicFields(form);
    if (isRegistryMode) {
      Object.assign(errors, { ...baseErrors, image: '' });
      if (!form.artifact_registry_id.trim()) {
        registryError.value = 'application.componentDetail.validation.artifactRegistryRequired';
      }
      if (!form.artifact_id.trim()) {
        artifactError.value = 'application.componentDetail.validation.artifactRequired';
      }
      if (
        errors.name ||
        errors.pullPolicy ||
        errors.restartPolicy ||
        registryError.value ||
        artifactError.value
      ) {
        return;
      }
      if (!form.image.trim() && selectedArtifactImageRef.value) {
        form.image = selectedArtifactImageRef.value;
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

    const requestForm = isRegistryMode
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
</script>
