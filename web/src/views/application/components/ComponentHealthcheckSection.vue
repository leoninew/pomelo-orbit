<template>
  <DetailInfoCard
    :title="t('application.componentDetail.sections.healthcheck')"
    :editable="editable"
    :disabled="busy"
    @edit="openDialog"
  >
    <p v-if="!component.healthcheck" class="pt-4 text-sm text-muted-foreground">
      {{ t('common.notSet') }}
    </p>
    <dl
      v-else
      class="app-detail-fields grid grid-cols-1 gap-x-8 gap-y-3 sm:grid-cols-2 lg:grid-cols-3"
    >
      <div>
        <dt>{{ t('application.componentDetail.fields.disabled') }}</dt>
        <dd>{{ component.healthcheck.disabled ? t('common.yes') : t('common.no') }}</dd>
      </div>
      <div>
        <dt>{{ t('application.componentDetail.fields.testMode') }}</dt>
        <dd>{{ component.healthcheck.test_mode || t('common.notSet') }}</dd>
      </div>
      <div>
        <dt>{{ t('application.componentDetail.fields.interval') }}</dt>
        <dd>{{ component.healthcheck.interval || t('common.notSet') }}</dd>
      </div>
      <div>
        <dt>{{ t('application.componentDetail.fields.timeout') }}</dt>
        <dd>{{ component.healthcheck.timeout || t('common.notSet') }}</dd>
      </div>
      <div>
        <dt>{{ t('application.componentDetail.fields.retries') }}</dt>
        <dd>
          {{
            component.healthcheck.retries === undefined
              ? t('common.notSet')
              : component.healthcheck.retries
          }}
        </dd>
      </div>
      <div>
        <dt>{{ t('application.componentDetail.fields.startPeriod') }}</dt>
        <dd>{{ component.healthcheck.start_period || t('common.notSet') }}</dd>
      </div>
      <div>
        <dt>{{ t('application.componentDetail.fields.startInterval') }}</dt>
        <dd>{{ component.healthcheck.start_interval || t('common.notSet') }}</dd>
      </div>
      <div class="sm:col-span-2 lg:col-span-3">
        <dt>{{ t('application.componentDetail.fields.test') }}</dt>
        <dd v-if="!component.healthcheck.test">{{ t('common.notSet') }}</dd>
        <dd v-else class="app-code-content break-all">{{ component.healthcheck.test }}</dd>
      </div>
    </dl>
  </DetailInfoCard>

  <AppDialog
    :open="dialogOpen"
    :title="t('application.componentDetail.sections.healthcheck')"
    width-class="w-[min(760px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form novalidate @submit.prevent="submit">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="flex flex-wrap items-center gap-6">
        <label class="flex items-center gap-2 text-sm text-foreground">
          <input
            v-model="form.healthcheck_enabled"
            class="app-checkbox"
            type="checkbox"
            @change="resetErrors"
          />
          {{ t('application.componentDetail.actions.enableHealthcheck') }}
        </label>
        <label
          v-if="form.healthcheck_enabled"
          class="flex items-center gap-2 text-sm text-foreground"
        >
          <input
            v-model="form.healthcheck_disabled"
            class="app-checkbox"
            type="checkbox"
            @change="resetErrors"
          />
          {{ t('application.componentDetail.fields.disabled') }}
        </label>
      </div>

      <template v-if="form.healthcheck_enabled">
        <div class="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
          <div>
            <label for="component-hc-test-mode" class="app-field-label mb-1.5 block">
              {{ t('application.componentDetail.fields.testMode') }}
              <span v-if="!form.healthcheck_disabled" class="text-destructive">*</span>
            </label>
            <SelectControl
              id="component-hc-test-mode"
              v-model="form.healthcheck_test_mode"
              :disabled="form.healthcheck_disabled"
              :invalid="Boolean(errors.test_mode)"
              :aria-invalid="errors.test_mode ? 'true' : undefined"
              :aria-describedby="errors.test_mode ? 'component-hc-test-mode-error' : undefined"
              :placeholder="t('application.componentDetail.fields.testMode')"
              :options="healthcheckTestModeValues"
              @update:model-value="errors.test_mode = ''"
            />
            <p
              v-if="errors.test_mode"
              id="component-hc-test-mode-error"
              class="app-field-error"
              role="alert"
            >
              {{ t(errors.test_mode) }}
            </p>
          </div>
          <div>
            <label for="component-hc-interval" class="app-field-label mb-1.5 block">
              {{ t('application.componentDetail.fields.interval') }}
            </label>
            <AppInput
              id="component-hc-interval"
              v-model="form.healthcheck_interval"
              :disabled="form.healthcheck_disabled"
              type="text"
            />
          </div>
          <div>
            <label for="component-hc-timeout" class="app-field-label mb-1.5 block">
              {{ t('application.componentDetail.fields.timeout') }}
            </label>
            <AppInput
              id="component-hc-timeout"
              v-model="form.healthcheck_timeout"
              :disabled="form.healthcheck_disabled"
              type="text"
            />
          </div>
          <div>
            <label for="component-hc-retries" class="app-field-label mb-1.5 block">
              {{ t('application.componentDetail.fields.retries') }}
            </label>
            <AppInput
              id="component-hc-retries"
              v-model="form.healthcheck_retries"
              :disabled="form.healthcheck_disabled"
              inputmode="numeric"
              type="text"
              :class="errors.retries ? 'app-input-error' : ''"
              :aria-invalid="errors.retries ? 'true' : undefined"
              :aria-describedby="errors.retries ? 'component-hc-retries-error' : undefined"
              @input="errors.retries = ''"
            />
            <p
              v-if="errors.retries"
              id="component-hc-retries-error"
              class="app-field-error"
              role="alert"
            >
              {{ t(errors.retries) }}
            </p>
          </div>
          <div>
            <label for="component-hc-start-period" class="app-field-label mb-1.5 block">
              {{ t('application.componentDetail.fields.startPeriod') }}
            </label>
            <AppInput
              id="component-hc-start-period"
              v-model="form.healthcheck_start_period"
              :disabled="form.healthcheck_disabled"
              type="text"
            />
          </div>
          <div>
            <label for="component-hc-start-interval" class="app-field-label mb-1.5 block">
              {{ t('application.componentDetail.fields.startInterval') }}
            </label>
            <AppInput
              id="component-hc-start-interval"
              v-model="form.healthcheck_start_interval"
              :disabled="form.healthcheck_disabled"
              type="text"
            />
          </div>
        </div>
        <div v-if="!form.healthcheck_disabled" class="mt-5 border-t border-border pt-5">
          <label for="component-hc-test" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.test') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-hc-test"
            v-model="form.healthcheck_test"
            class="app-code-content"
            :class="errors.test ? 'app-input-error' : ''"
            type="text"
            :aria-invalid="errors.test ? 'true' : undefined"
            :aria-describedby="errors.test ? 'component-hc-test-error' : undefined"
            @input="errors.test = ''"
          />
          <p v-if="errors.test" id="component-hc-test-error" class="app-field-error" role="alert">
            {{ t(errors.test) }}
          </p>
        </div>
      </template>

      <p v-if="submitError" class="app-field-error mt-4" role="alert">
        {{ submitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="t('common.save')"
        @cancel="closeDialog"
        @confirm="submit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
  import {
    componentFormErrorMessage,
    componentFormFromResponse,
    componentRuntimeRequestFromForm,
    emptyComponentForm,
    healthcheckTestModeValues,
    validateHealthcheckFields,
    type HealthcheckFieldErrors,
  } from '../componentForm';

  const props = defineProps<{
    component: VersionComponentResp;
    projectId: string | null;
    versionId: string;
    editable: boolean;
    busy: boolean;
  }>();

  const emit = defineEmits<{
    saved: [component: VersionComponentResp];
    'update:busy': [busy: boolean];
  }>();

  const { t } = useI18n();
  const toast = useToast();

  const dialogOpen = ref(false);
  const saving = ref(false);
  const submitError = ref('');
  const form = reactive(emptyComponentForm());
  const errors = reactive<HealthcheckFieldErrors>({ test_mode: '', test: '', retries: '' });

  const isBusy = computed(() => saving.value || props.busy);

  function resetErrors() {
    Object.assign(errors, { test_mode: '', test: '', retries: '' });
    submitError.value = '';
  }

  function openDialog() {
    if (isBusy.value) {
      return;
    }
    Object.assign(form, componentFormFromResponse(props.component));
    if (!props.component.healthcheck) {
      form.healthcheck_enabled = true;
    }
    resetErrors();
    dialogOpen.value = true;
  }

  function closeDialog() {
    if (saving.value) {
      return;
    }
    dialogOpen.value = false;
    resetErrors();
  }

  function handleOpenChange(open: boolean) {
    if (!open) {
      closeDialog();
    }
  }

  async function submit() {
    if (isBusy.value) {
      return;
    }
    submitError.value = '';
    if (form.healthcheck_enabled) {
      Object.assign(errors, validateHealthcheckFields(form));
      if (errors.test_mode || errors.test || errors.retries) {
        return;
      }
    }
    const result = componentRuntimeRequestFromForm(form);
    if (!result.valid) {
      submitError.value = componentFormErrorMessage(t, result.error);
      return;
    }
    if (!props.projectId) {
      submitError.value = t('application.toast.selectProjectRequired');
      return;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await applicationApi.updateVersionComponentRuntime(
        props.projectId,
        props.versionId,
        props.component.id,
        result.value
      );
      emit('saved', updated);
      dialogOpen.value = false;
      toast.success(t('application.toast.updateSuccess'));
    } catch (error) {
      submitError.value =
        error instanceof Error ? error.message : t('application.toast.updateFailed');
    } finally {
      saving.value = false;
      emit('update:busy', false);
    }
  }

  watch(
    () => [props.projectId, props.versionId, props.component.id] as const,
    () => {
      dialogOpen.value = false;
      resetErrors();
    }
  );
</script>
