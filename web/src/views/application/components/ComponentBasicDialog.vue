<template>
  <AppDialog
    :open="open"
    :title="
      vm.isEdit
        ? t('application.versionDetail.dialog.editComponent')
        : t('application.versionDetail.dialog.addComponent')
    "
    width-class="w-[min(640px,calc(100vw-32px))]"
    @update:open="vm.handleOpenChange"
  >
    <form novalidate @submit.prevent="vm.submit">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div>
          <label for="component-basic-name" class="app-field-label mb-1.5 block">
            {{ t('application.detail.fields.component') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-basic-name"
            v-model="vm.form.name"
            :class="vm.errors.name ? 'app-input-error' : ''"
            type="text"
            :placeholder="
              vm.isEdit ? undefined : t('application.detail.placeholders.componentName')
            "
            :aria-invalid="vm.errors.name ? 'true' : undefined"
            :aria-describedby="vm.errors.name ? 'component-basic-name-error' : undefined"
            @input="vm.errors.name = ''"
          />
          <p
            v-if="vm.errors.name"
            id="component-basic-name-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(vm.errors.name) }}
          </p>
        </div>

        <div class="sm:col-span-2">
          <label for="component-basic-registry" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.artifactRegistry') }}
          </label>
          <ArtifactRegistrySelect
            id="component-basic-registry"
            :model-value="vm.form.artifact_registry_id"
            :project-id="projectId"
            :selected-label="vm.selectedRegistryLabel"
            :disabled="vm.isBusy"
            default-unconfigured
            @update:model-value="vm.handleRegistryChange"
          />
        </div>

        <div v-if="vm.form.artifact_registry_id" class="sm:col-span-2">
          <label for="component-basic-artifact" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.registryArtifact') }}
            <span class="text-destructive">*</span>
          </label>
          <ComboboxSelect
            id="component-basic-artifact"
            :model-value="vm.form.artifact_id"
            :options="vm.artifactOptions"
            :placeholder="t('application.componentDetail.placeholders.selectRegistryArtifact')"
            :empty-text="
              vm.artifactLoadError || t('application.componentDetail.hints.registryArtifactsEmpty')
            "
            :loading="vm.artifactsLoading"
            :has-more="vm.artifactsHasMore"
            :filter-options="false"
            :invalid="Boolean(vm.artifactError)"
            :aria-invalid="vm.artifactError ? 'true' : undefined"
            :aria-describedby="vm.artifactError ? 'component-basic-artifact-error' : undefined"
            :disabled="vm.isBusy"
            @update:model-value="vm.handleArtifactSelect"
            @search="vm.handleArtifactSearch"
            @load-more="vm.loadMoreArtifacts"
          />
          <p
            v-if="vm.artifactError"
            id="component-basic-artifact-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(vm.artifactError) }}
          </p>
        </div>

        <div v-else class="sm:col-span-2">
          <label for="component-basic-image" class="app-field-label mb-1.5 block">
            {{ t('application.detail.fields.image') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-basic-image"
            v-model="vm.form.image"
            :class="vm.errors.image ? 'app-input-error' : ''"
            type="text"
            :placeholder="
              vm.isEdit ? undefined : t('application.detail.placeholders.componentImage')
            "
            :aria-invalid="vm.errors.image ? 'true' : undefined"
            :aria-describedby="vm.errors.image ? 'component-basic-image-error' : undefined"
            @input="vm.errors.image = ''"
          />
          <p
            v-if="vm.errors.image"
            id="component-basic-image-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(vm.errors.image) }}
          </p>
        </div>

        <div>
          <label for="component-basic-pull-policy" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.pullPolicy') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="component-basic-pull-policy"
            v-model="vm.form.pull_policy"
            :invalid="Boolean(vm.errors.pullPolicy)"
            :aria-invalid="vm.errors.pullPolicy ? 'true' : undefined"
            :aria-describedby="
              vm.errors.pullPolicy ? 'component-basic-pull-policy-error' : undefined
            "
            :placeholder="t('common.notSet')"
            :options="componentPullPolicyValues"
            @update:model-value="vm.errors.pullPolicy = ''"
          />
          <p
            v-if="vm.errors.pullPolicy"
            id="component-basic-pull-policy-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(vm.errors.pullPolicy) }}
          </p>
        </div>
        <div>
          <label for="component-basic-restart-policy" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.restartPolicy') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="component-basic-restart-policy"
            v-model="vm.form.restart_policy"
            :invalid="Boolean(vm.errors.restartPolicy)"
            :aria-invalid="vm.errors.restartPolicy ? 'true' : undefined"
            :aria-describedby="
              vm.errors.restartPolicy ? 'component-basic-restart-policy-error' : undefined
            "
            :options="componentRestartPolicyValues"
            @update:model-value="vm.errors.restartPolicy = ''"
          />
          <p
            v-if="vm.errors.restartPolicy"
            id="component-basic-restart-policy-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(vm.errors.restartPolicy) }}
          </p>
        </div>
        <div class="sm:col-span-2">
          <label for="component-basic-entrypoint" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.containerEntrypoint') }}
          </label>
          <AppTextarea
            id="component-basic-entrypoint"
            v-model="vm.form.entrypoint"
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
            v-model="vm.form.command"
            class="app-code-content"
            rows="3"
          />
        </div>
        <ComponentIdentityFields
          v-if="!vm.isEdit"
          v-model:user="vm.form.user"
          v-model:groups="vm.form.group_add"
          class="sm:col-span-2"
        />
      </div>
      <p v-if="vm.submitError" class="app-field-error mt-3" role="alert">
        {{ vm.submitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="vm.isBusy"
        :confirm-label="vm.isEdit ? t('common.save') : t('common.create')"
        @cancel="vm.close"
        @confirm="vm.submit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { reactive } from 'vue';
  import { useI18n } from 'vue-i18n';
  import ComponentIdentityFields from '@/components/application/ComponentIdentityFields.vue';
  import ArtifactRegistrySelect from '@/components/artifact_registry/ArtifactRegistrySelect.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import ComboboxSelect from '@/components/ui/ComboboxSelect.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
  import { componentPullPolicyValues, componentRestartPolicyValues } from '../componentForm';
  import { useComponentBasicDialog } from './useComponentBasicDialog';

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
  const vm = reactive(useComponentBasicDialog(props, emit));
</script>
