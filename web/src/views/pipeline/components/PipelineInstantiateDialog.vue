<template>
  <AppDialog
    :open="open"
    :title="t('pipeline.createAppPipelineTitle')"
    width-class="w-[min(760px,calc(100vw-32px))]"
    @update:open="vm.handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="vm.submit">
      <div class="space-y-1.5">
        <label for="pipeline-instantiate-name" class="app-field-label block">
          {{ t('common.name') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="pipeline-instantiate-name"
          v-model="vm.form.name"
          :disabled="vm.isBusy"
          :class="vm.errors.name ? 'app-input-error' : ''"
          :aria-invalid="vm.errors.name ? 'true' : undefined"
          :aria-describedby="vm.errors.name ? 'pipeline-instantiate-name-error' : undefined"
          @input="vm.errors.name = ''"
        />
        <p
          v-if="vm.errors.name"
          id="pipeline-instantiate-name-error"
          class="app-field-error"
          role="alert"
        >
          {{ vm.errors.name }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label for="pipeline-instantiate-description" class="app-field-label block">
          {{ t('pipeline.fields.description') }}
        </label>
        <AppInput
          id="pipeline-instantiate-description"
          v-model="vm.form.description"
          :disabled="vm.isBusy"
        />
      </div>
      <div class="space-y-1.5">
        <label class="app-field-label block">
          {{ t('pipeline.fields.repository') }}
          <span class="text-destructive">*</span>
        </label>
        <RepositorySelect
          v-model="vm.form.repositoryId"
          :project-id="projectId"
          :disabled="vm.isBusy"
          :invalid="Boolean(vm.errors.repositoryId)"
          :placeholder="t('pipeline.placeholders.selectRepository')"
          @update:model-value="vm.errors.repositoryId = ''"
        />
        <p v-if="vm.errors.repositoryId" class="app-field-error" role="alert">
          {{ vm.errors.repositoryId }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label class="app-field-label block">{{ t('pipeline.fields.application') }}</label>
        <ComboboxSelect
          v-model="vm.form.applicationId"
          :options="vm.applicationOptions"
          :disabled="vm.isBusy || vm.applicationsLoading"
          :placeholder="
            vm.applicationsLoading
              ? t('pipeline.placeholders.loadingApplications')
              : t('pipeline.fields.optional')
          "
          @update:model-value="vm.changeApplication"
        />
        <p v-if="vm.applicationsLoadError" class="app-field-error" role="alert">
          {{ vm.applicationsLoadError }}
        </p>
      </div>
      <template v-if="vm.dockerArtifacts.length && vm.form.applicationId">
        <div class="grid gap-4 sm:grid-cols-2">
          <div
            :class="['space-y-1.5', vm.form.versionForkStrategy === 'fixed' ? '' : 'sm:col-span-2']"
          >
            <label class="app-field-label block">
              {{ t('pipeline.fields.sourceVersionStrategy') }}
              <span class="text-destructive">*</span>
            </label>
            <SelectControl
              :model-value="vm.form.versionForkStrategy"
              :options="vm.versionForkStrategyOptions"
              :disabled="vm.isBusy"
              :invalid="Boolean(vm.errors.versionForkStrategy)"
              @update:model-value="vm.changeVersionForkStrategy"
            />
            <p v-if="vm.errors.versionForkStrategy" class="app-field-error" role="alert">
              {{ vm.errors.versionForkStrategy }}
            </p>
          </div>
          <div v-if="vm.form.versionForkStrategy === 'fixed'" class="space-y-1.5">
            <label class="app-field-label block">
              {{ t('pipeline.fields.sourceVersion') }}
              <span class="text-destructive">*</span>
            </label>
            <ComboboxSelect
              v-model="vm.form.fixedVersionId"
              :options="vm.versionOptions"
              :disabled="vm.isBusy || vm.versionsLoading"
              :invalid="Boolean(vm.errors.fixedVersionId)"
              :placeholder="
                vm.versionsLoading
                  ? t('pipeline.placeholders.loadingVersions')
                  : t('pipeline.placeholders.selectVersion')
              "
              @update:model-value="vm.changeFixedVersion"
            />
            <p v-if="vm.errors.fixedVersionId" class="app-field-error" role="alert">
              {{ vm.errors.fixedVersionId }}
            </p>
          </div>
        </div>
        <div class="space-y-4">
          <AppLoadingState v-if="vm.versionsLoading || vm.sourceVersionLoading" size="compact" />
          <p v-else-if="vm.sourceVersionError" class="app-field-error" role="alert">
            {{ vm.sourceVersionError }}
          </p>
          <div v-else class="space-y-4">
            <div v-for="artifact in vm.dockerArtifacts" :key="artifact.key" class="space-y-1.5">
              <label class="app-field-label block">
                {{
                  vm.dockerArtifacts.length === 1
                    ? t('pipeline.fields.component')
                    : t('pipeline.fields.componentForArtifact', { name: artifact.name })
                }}
                <span class="text-destructive">*</span>
              </label>
              <ComboboxSelect
                v-model="vm.artifactBindings[artifact.key]"
                :options="vm.componentOptions"
                :invalid="Boolean(vm.artifactBindingErrors[artifact.key])"
                :disabled="vm.isBusy || vm.componentOptions.length === 0"
                :placeholder="t('pipeline.placeholders.selectComponent')"
                @update:model-value="vm.clearArtifactBindingError(artifact.key)"
              />
              <p v-if="vm.artifactBindingErrors[artifact.key]" class="app-field-error" role="alert">
                {{ vm.artifactBindingErrors[artifact.key] }}
              </p>
            </div>
          </div>
        </div>
      </template>
      <p v-if="vm.submitError" class="app-field-error" role="alert">{{ vm.submitError }}</p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="vm.isBusy"
        :confirm-disabled="vm.applicationsLoading || vm.versionsLoading || vm.sourceVersionLoading"
        @cancel="vm.close"
        @confirm="vm.submit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { reactive } from 'vue';
  import { useI18n } from 'vue-i18n';
  import RepositorySelect from '@/components/repository/RepositorySelect.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppLoadingState from '@/components/ui/AppLoadingState.vue';
  import ComboboxSelect from '@/components/ui/ComboboxSelect.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import type { PipelineResp } from '@/gen/proto/orbit/v1/pipeline/pipeline';
  import { usePipelineInstantiateDialog } from './usePipelineInstantiateDialog';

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
  const vm = reactive(usePipelineInstantiateDialog(props, emit));
</script>
