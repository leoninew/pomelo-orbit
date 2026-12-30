<template>
  <DetailInfoCard :title="t('pipeline.sections.imagePush')">
    <div class="overflow-x-auto">
      <table class="app-data-table min-w-[920px]">
        <thead>
          <tr>
            <th>{{ t('pipeline.sections.stages') }}</th>
            <th>{{ t('pipeline.fields.artifactName') }}</th>
            <th>{{ t('pipeline.fields.registry') }}</th>
            <th>{{ t('pipeline.fields.targetImageName') }}</th>
            <th>{{ t('pipeline.fields.pushAddress') }}</th>
            <th class="w-32">{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="output in imageOutputs" :key="`${output.stage.id}:${output.artifact.name}`">
            <td>{{ output.stage.name }}</td>
            <td>{{ output.artifact.name }}</td>
            <td>
              <router-link
                v-if="output.artifact.registry_id && projectId"
                :to="projectPath(projectId, `/artifact-registry/${output.artifact.registry_id}`)"
                class="app-link"
              >
                {{ output.artifact.registry_name }}
              </router-link>
              <span v-else class="text-muted-foreground">
                {{ t('pipeline.fields.unconfigured') }}
              </span>
            </td>
            <td>
              <code v-if="output.artifact.image_name" class="break-all font-sans">
                {{ output.artifact.image_name }}
              </code>
              <span v-else class="text-muted-foreground">-</span>
            </td>
            <td>
              <code
                v-if="output.artifact.registry_host && output.artifact.image_name"
                class="break-all font-sans"
              >
                {{
                  archiveImageRef(
                    output.artifact.registry_host,
                    output.artifact.registry_namespace,
                    output.artifact.image_name,
                    archivePreviewTag
                  )
                }}
              </code>
              <span v-else class="text-muted-foreground">-</span>
            </td>
            <td class="app-table-actions">
              <div class="flex items-center gap-3">
                <button
                  type="button"
                  class="app-link"
                  :disabled="isBusy"
                  @click="openArchiveDialog(output)"
                >
                  {{ t('pipeline.actions.configure') }}
                </button>
                <button
                  v-if="output.artifact.registry_id"
                  type="button"
                  class="app-link-danger"
                  :disabled="isBusy"
                  @click="updateImagePush(output)"
                >
                  {{ t('pipeline.actions.clear') }}
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </DetailInfoCard>

  <AppDialog
    :open="archiveOpen"
    :title="t('pipeline.archive.configureTitle')"
    @update:open="handleOpenChange"
  >
    <form v-if="editingImageOutput" class="space-y-4" novalidate @submit.prevent="saveImagePush">
      <div class="space-y-1.5">
        <label for="archive-registry" class="app-field-label block">
          {{ t('pipeline.fields.registry') }}
          <span class="text-destructive">*</span>
        </label>
        <SelectControl
          id="archive-registry"
          v-model="archiveForm.registry_id"
          :options="registryOptions"
          :placeholder="
            registriesLoading
              ? t('pipeline.placeholders.loadingRegistries')
              : t('pipeline.placeholders.selectRegistry')
          "
          :disabled="isBusy || registriesLoading || Boolean(registryLoadError)"
          :invalid="Boolean(archiveErrors.registry_id)"
          :aria-invalid="Boolean(archiveErrors.registry_id)"
          :aria-describedby="archiveErrors.registry_id ? 'archive-registry-error' : undefined"
          @update:model-value="archiveErrors.registry_id = ''"
        />
        <p v-if="hasReadOnlyRegistries" class="app-field-hint">
          {{ t('pipeline.archive.readOnlyRegistriesHint') }}
        </p>
        <p
          v-if="archiveErrors.registry_id"
          id="archive-registry-error"
          class="app-field-error"
          role="alert"
        >
          {{ archiveErrors.registry_id }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label for="archive-image" class="app-field-label block">
          {{ t('pipeline.fields.targetImageName') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="archive-image"
          v-model="archiveForm.image_name"
          placeholder="orders-api"
          :disabled="isBusy"
          :class="{ 'app-input-error': archiveErrors.image_name }"
          :aria-invalid="Boolean(archiveErrors.image_name)"
          :aria-describedby="archiveErrors.image_name ? 'archive-image-error' : undefined"
          @update:model-value="archiveErrors.image_name = ''"
        />
        <p
          v-if="archiveErrors.image_name"
          id="archive-image-error"
          class="app-field-error"
          role="alert"
        >
          {{ archiveErrors.image_name }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label for="archive-preview" class="app-field-label block">
          {{ t('pipeline.fields.pushAddressPreview') }}
        </label>
        <AppInput
          id="archive-preview"
          :model-value="archivePreview"
          placeholder="-"
          readonly
          :clearable="false"
        />
      </div>
      <p v-if="registryLoadError" class="app-field-error" role="alert">{{ registryLoadError }}</p>
      <p v-if="archiveSubmitError" class="app-field-error" role="alert">
        {{ archiveSubmitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-disabled="registriesLoading || Boolean(registryLoadError)"
        :confirm-label="t('common.save')"
        @cancel="closeArchiveDialog"
        @confirm="saveImagePush"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { artifactRegistryApi } from '@/api/artifact_registry/artifactRegistry';
  import { pipelineApi } from '@/api/pipeline/pipeline';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { ArtifactRegistryResp } from '@/gen/proto/orbit/v1/artifact_registry/artifact_registry';
  import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
  import type {
    ArtifactArchiveBindingReq,
    ArtifactConfigResp,
    PipelineStageNodeResp,
  } from '@/gen/proto/orbit/v1/pipeline/pipeline_stage';
  import { archiveImageNameError, archiveImageRef, stageArchiveBindings } from '../archiveBindings';
  import { projectPath } from '@/router/projectScope';

  export interface PipelineImageOutput {
    stage: PipelineStageNodeResp;
    artifact: ArtifactConfigResp;
  }

  const props = withDefaults(
    defineProps<{
      projectId: string | null;
      pipelineId: string;
      imageOutputs: PipelineImageOutput[];
      busy?: boolean;
    }>(),
    {
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:busy': [busy: boolean];
    updated: [pipeline: PipelineResp];
  }>();

  const { t } = useI18n();
  const toast = useToast();
  const saving = ref(false);
  const archiveOpen = ref(false);
  const editingImageOutput = ref<PipelineImageOutput>();
  const archiveForm = reactive({ registry_id: '', image_name: '' });
  const archiveErrors = reactive({ registry_id: '', image_name: '' });
  const archivePreviewTag = '<runtime_datetime>';
  const archiveRegistries = ref<ArtifactRegistryResp[]>([]);
  const registriesLoading = ref(false);
  const registryLoadError = ref('');
  const archiveSubmitError = ref('');

  let archiveRegistryLoadId = 0;
  let active = true;

  const isBusy = computed(() => props.busy || saving.value);
  const hasReadOnlyRegistries = computed(() =>
    archiveRegistries.value.some((registry) => !registry.push_credential_id)
  );
  const registryOptions = computed(() =>
    archiveRegistries.value.map((registry) => {
      const prefix = registry.namespace ? `${registry.host}/${registry.namespace}` : registry.host;
      const canPush = Boolean(registry.push_credential_id);
      const label = canPush
        ? `${registry.name} (${prefix})`
        : `${registry.name} (${prefix}) — ${t('pipeline.archive.noPushCredential')}`;
      return { value: registry.id, label, disabled: !canPush };
    })
  );
  const archivePreview = computed(() => {
    const registry = archiveRegistries.value.find(({ id }) => id === archiveForm.registry_id);
    const imageName = archiveForm.image_name.trim();
    return registry && imageName
      ? archiveImageRef(registry.host, registry.namespace, imageName, archivePreviewTag)
      : '';
  });

  function resetArchiveDialog() {
    archiveRegistryLoadId += 1;
    archiveOpen.value = false;
    editingImageOutput.value = undefined;
    registriesLoading.value = false;
    registryLoadError.value = '';
    archiveSubmitError.value = '';
    archiveErrors.registry_id = '';
    archiveErrors.image_name = '';
  }

  function closeArchiveDialog() {
    if (isBusy.value) {
      return;
    }
    resetArchiveDialog();
  }

  function handleOpenChange(open: boolean) {
    if (!open) {
      closeArchiveDialog();
      return;
    }
    archiveOpen.value = true;
  }

  function openArchiveDialog(output: PipelineImageOutput) {
    if (isBusy.value) {
      return;
    }
    editingImageOutput.value = output;
    archiveForm.registry_id = output.artifact.registry_id ?? '';
    archiveForm.image_name = output.artifact.image_name ?? '';
    archiveErrors.registry_id = '';
    archiveErrors.image_name = '';
    archiveRegistries.value = [];
    registryLoadError.value = '';
    archiveSubmitError.value = '';
    archiveOpen.value = true;
    void loadArchiveRegistries();
  }

  async function loadArchiveRegistries() {
    const projectId = props.projectId;
    if (!projectId) {
      registryLoadError.value = t('pipeline.selectProjectFirst');
      return;
    }
    const requestId = ++archiveRegistryLoadId;
    registriesLoading.value = true;
    try {
      const registries: ArtifactRegistryResp[] = [];
      for (let page = 1; ; page += 1) {
        const result = await artifactRegistryApi.list(projectId, {
          page,
          per_page: 100,
          search: '',
        });
        if (
          !active ||
          !archiveOpen.value ||
          requestId !== archiveRegistryLoadId ||
          projectId !== props.projectId
        ) {
          return;
        }
        registries.push(...result.items);
        if (page >= result.pages) {
          break;
        }
      }
      archiveRegistries.value = registries;
    } catch (reason) {
      if (
        active &&
        archiveOpen.value &&
        requestId === archiveRegistryLoadId &&
        projectId === props.projectId
      ) {
        registryLoadError.value =
          reason instanceof Error ? reason.message : t('pipeline.archive.loadRegistriesFailed');
      }
    } finally {
      if (active && requestId === archiveRegistryLoadId) {
        registriesLoading.value = false;
      }
    }
  }

  async function saveImagePush() {
    const output = editingImageOutput.value;
    if (!output || registriesLoading.value || registryLoadError.value || isBusy.value) {
      return;
    }
    archiveSubmitError.value = '';
    const imageName = archiveForm.image_name.trim();
    const selectedRegistry = archiveRegistries.value.find(
      ({ id }) => id === archiveForm.registry_id
    );
    archiveErrors.registry_id = !archiveForm.registry_id
      ? t('pipeline.validation.registryRequired')
      : selectedRegistry && !selectedRegistry.push_credential_id
        ? t('pipeline.archive.pushCredentialRequired')
        : '';
    const imageNameErrorKey = archiveImageNameError(imageName);
    archiveErrors.image_name = imageNameErrorKey ? t(imageNameErrorKey) : '';
    if (archiveErrors.registry_id || archiveErrors.image_name) {
      return;
    }
    await updateImagePush(output, { registry_id: archiveForm.registry_id, image_name: imageName });
  }

  async function updateImagePush(
    output: PipelineImageOutput,
    binding?: Pick<ArtifactArchiveBindingReq, 'registry_id' | 'image_name'>
  ) {
    if (isBusy.value) {
      return;
    }
    const projectId = props.projectId;
    if (!projectId) {
      if (binding) {
        archiveSubmitError.value = t('pipeline.selectProjectFirst');
      } else {
        toast.error(t('pipeline.selectProjectFirst'));
      }
      return;
    }
    const { stage, artifact } = output;
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await pipelineApi.updateStage(projectId, props.pipelineId, stage.id, {
        archive_bindings: stageArchiveBindings(stage.artifacts, artifact.name, binding),
      });
      if (!active) {
        return;
      }
      resetArchiveDialog();
      emit('updated', updated);
      toast.success(binding ? t('pipeline.archive.saved') : t('pipeline.archive.cleared'));
    } catch (reason) {
      if (active) {
        const message =
          reason instanceof Error ? reason.message : t('pipeline.archive.updateFailed');
        if (binding) {
          archiveSubmitError.value = message;
        } else {
          toast.error(message);
        }
      }
    } finally {
      if (active) {
        saving.value = false;
        emit('update:busy', false);
      }
    }
  }

  watch(
    () => [props.projectId, props.pipelineId] as const,
    () => {
      resetArchiveDialog();
    }
  );

  onUnmounted(() => {
    active = false;
    archiveRegistryLoadId += 1;
  });
</script>
