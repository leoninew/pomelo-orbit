<template>
  <AppDialog
    :open="open"
    :title="t('project.environment.editTitle')"
    width-class="w-[min(600px,calc(100vw-32px))]"
    :busy="busy"
    @update:open="emit('update:open', $event)"
  >
    <form novalidate @submit.prevent="submit">
      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-1.5">
          <label class="app-field-label block" for="environment-base-platform">
            {{ t('project.environment.platform') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="environment-base-platform"
            :model-value="form.platform"
            :options="platformOptions"
            :disabled="busy"
            @update:model-value="updatePlatform"
          />
        </div>
        <div class="space-y-1.5 sm:col-span-2">
          <label class="app-field-label block" for="environment-base-workspace-root">
            {{ t('project.environment.workspaceRoot') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="environment-base-workspace-root"
            ref="workspaceRootInput"
            v-model="form.workspaceRoot"
            :class="errors.workspaceRoot ? 'app-input-error' : ''"
            :placeholder="workspacePlaceholder"
            :disabled="busy"
            :aria-invalid="errors.workspaceRoot ? 'true' : undefined"
            :aria-describedby="
              errors.workspaceRoot ? 'environment-base-workspace-error' : undefined
            "
            @input="errors.workspaceRoot = ''"
          />
          <p
            v-if="errors.workspaceRoot"
            id="environment-base-workspace-error"
            class="app-field-error"
            role="alert"
          >
            {{ errors.workspaceRoot }}
          </p>
        </div>
      </div>
      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>
    <p v-if="submitError" class="app-field-error mt-3" role="alert">{{ submitError }}</p>
    <template #footer>
      <AppDialogActions :busy="busy" @cancel="emit('update:open', false)" @confirm="submit" />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, nextTick, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import type {
    EnvironmentResp,
    ProjectEnvironmentUpdateReq,
  } from '@/gen/proto/orbit/v1/environment/environment';
  import {
    emptyEnvironmentBaseForm,
    emptyEnvironmentBaseFormErrors,
    environmentUpdateRequestFromBaseForm,
    hydrateEnvironmentBaseForm,
    validateEnvironmentBaseForm,
    type EnvironmentPlatform,
  } from '@/components/environment/environmentForm';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      environment?: EnvironmentResp;
      busy?: boolean;
      submitError?: string;
    }>(),
    {
      busy: false,
      submitError: '',
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
    submit: [payload: ProjectEnvironmentUpdateReq];
  }>();

  const { t } = useI18n();
  const form = reactive(emptyEnvironmentBaseForm());
  const errors = reactive(emptyEnvironmentBaseFormErrors());
  const workspaceRootInput = ref<{ focus: () => void }>();

  const platformOptions = computed(() => [
    { value: 'linux', label: t('project.environment.platforms.linux') },
    { value: 'windows', label: t('project.environment.platforms.windows') },
  ]);

  const workspacePlaceholder = computed(() =>
    form.platform === 'windows'
      ? t('project.environment.windowsWorkspacePlaceholder')
      : t('project.environment.linuxWorkspacePlaceholder')
  );

  function resetForm() {
    if (props.environment) {
      Object.assign(form, hydrateEnvironmentBaseForm(props.environment));
    } else {
      Object.assign(form, emptyEnvironmentBaseForm());
    }
    Object.assign(errors, emptyEnvironmentBaseFormErrors());
  }

  function updatePlatform(value: string | number) {
    form.platform = String(value) === 'windows' ? 'windows' : ('linux' as EnvironmentPlatform);
    errors.workspaceRoot = '';
  }

  async function submit() {
    if (props.busy) {
      return;
    }
    const nextErrors = validateEnvironmentBaseForm(form, {
      workspaceRoot: t('project.environment.validation.workspaceRoot'),
    });
    errors.workspaceRoot = nextErrors.workspaceRoot;
    if (errors.workspaceRoot) {
      await nextTick();
      workspaceRootInput.value?.focus();
      return;
    }
    emit('submit', environmentUpdateRequestFromBaseForm(form));
  }

  watch(
    () => props.open,
    (open) => {
      if (open) {
        resetForm();
      } else {
        Object.assign(errors, emptyEnvironmentBaseFormErrors());
      }
    },
    { immediate: true }
  );
</script>
