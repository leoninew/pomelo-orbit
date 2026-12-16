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
  import { computed, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import ComponentIdentityFields from '@/components/application/ComponentIdentityFields.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppTextarea from '@/components/ui/AppTextarea.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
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
  const form = reactive(emptyComponentForm());
  const errors = reactive<ComponentBasicFieldErrors>({
    name: '',
    image: '',
    pullPolicy: '',
    restartPolicy: '',
  });

  const isEdit = computed(() => Boolean(props.component));
  const isBusy = computed(() => saving.value || props.busy);

  function resetErrors() {
    Object.assign(errors, { name: '', image: '', pullPolicy: '', restartPolicy: '' });
    submitError.value = '';
  }

  watch(
    () => [props.open, props.component] as const,
    ([open, component]) => {
      resetErrors();
      if (open) {
        Object.assign(
          form,
          component ? componentFormFromResponse(component) : emptyComponentForm()
        );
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
    Object.assign(errors, validateComponentBasicFields(form));
    if (errors.name || errors.image || errors.pullPolicy || errors.restartPolicy) {
      return;
    }
    if (!props.projectId) {
      submitError.value = t('application.toast.selectProjectRequired');
      return;
    }
    if (props.component) {
      const result = componentBasicRequestFromForm(form);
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

    const result = componentCreateRequestFromForm(form);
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
