<template>
  <AppDialog :open="isOpen" :title="t('service.create.title')" @update:open="handleOpenChange">
    <form novalidate @submit.prevent="handleCreateOk">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="space-y-4">
        <div class="space-y-1.5">
          <label class="app-field-label mb-1.5 block">
            {{ t('service.fields.application') }}
            <span class="text-destructive">*</span>
          </label>
          <ComboboxSelect
            :model-value="form.application_id"
            :options="applicationSelectOptions"
            :placeholder="t('service.create.selectApplication')"
            :invalid="Boolean(errors.application_id)"
            width-class="w-full"
            @update:model-value="handleApplicationChange"
          />
          <p v-if="errors.application_id" class="app-field-error" role="alert">
            {{ errors.application_id }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label for="create-service-code" class="app-field-label mb-1.5 block">
            {{ t('service.fields.code') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="create-service-code"
            v-model="form.code"
            type="text"
            maxlength="63"
            :class="errors.code ? 'app-input-error' : ''"
            :aria-invalid="errors.code ? 'true' : undefined"
            :aria-describedby="errors.code ? 'create-service-code-error' : undefined"
            @input="errors.code = ''"
          />
          <p v-if="errors.code" id="create-service-code-error" class="app-field-error" role="alert">
            {{ errors.code }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label mb-1.5 block">
            {{ t('service.fields.version') }}
            <span class="text-destructive">*</span>
          </label>
          <ComboboxSelect
            :model-value="form.version_id"
            :options="versionSelectOptions"
            :placeholder="t('service.create.selectVersion')"
            :disabled="!form.application_id"
            :invalid="Boolean(errors.version_id)"
            width-class="w-full"
            @update:model-value="
              form.version_id = String($event || '');
              errors.version_id = '';
            "
          />
          <p v-if="errors.version_id" class="app-field-error" role="alert">
            {{ errors.version_id }}
          </p>
        </div>
        <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>
      </div>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="t('common.create')"
        @cancel="close"
        @confirm="handleCreateOk"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { applicationApi } from '@/api/application/application';
  import { serviceApi } from '@/api/service/service';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import ComboboxSelect, { type ComboboxOptionValue } from '@/components/ui/ComboboxSelect.vue';
  import { useToast } from '@/composables/useToast';
  import { projectPath } from '@/router/projectScope';
  import type { ApplicationResp } from '@/gen/proto/orbit/v1/application/application';
  import type { VersionResp } from '@/gen/proto/orbit/v1/application/version';

  const serviceCodePattern = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

  const props = withDefaults(
    defineProps<{
      projectId: string | null;
      busy?: boolean;
    }>(),
    {
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:busy': [busy: boolean];
  }>();

  const { t } = useI18n();
  const router = useRouter();
  const toast = useToast();

  const isOpen = ref(false);
  const operating = ref(false);
  const applications = ref<ApplicationResp[]>([]);
  const versions = ref<VersionResp[]>([]);
  const submitError = ref('');
  const errors = reactive({
    application_id: '',
    version_id: '',
    code: '',
  });
  const form = reactive({
    application_id: '',
    version_id: '',
    code: '',
  });

  let openRequestSeq = 0;
  let versionRequestSeq = 0;

  const isBusy = computed(() => operating.value || props.busy);
  const applicationSelectOptions = computed(() =>
    applications.value.map((application) => ({ value: application.id, label: application.name }))
  );
  const versionSelectOptions = computed(() =>
    versions.value.map((version) => ({
      value: version.id,
      label: version.label,
      description: version.status,
    }))
  );

  function setOperating(value: boolean) {
    operating.value = value;
    emit('update:busy', value);
  }

  function resetErrors() {
    submitError.value = '';
    Object.assign(errors, {
      application_id: '',
      version_id: '',
      code: '',
    });
  }

  function resetState() {
    isOpen.value = false;
    applications.value = [];
    versions.value = [];
    Object.assign(form, {
      application_id: '',
      version_id: '',
      code: '',
    });
    resetErrors();
  }

  function close() {
    if (operating.value) {
      return;
    }
    openRequestSeq += 1;
    versionRequestSeq += 1;
    resetState();
  }

  function handleOpenChange(openValue: boolean) {
    if (!openValue) {
      close();
    }
  }

  async function open() {
    const projectId = props.projectId;
    if (!projectId || isBusy.value) {
      return;
    }
    const requestSeq = ++openRequestSeq;
    try {
      const page = await applicationApi.list(projectId, { per_page: 100 });
      if (requestSeq !== openRequestSeq || props.projectId !== projectId) {
        return;
      }
      versionRequestSeq += 1;
      applications.value = page.items;
      versions.value = [];
      Object.assign(form, {
        application_id: '',
        version_id: '',
        code: '',
      });
      resetErrors();
      isOpen.value = true;
    } catch (error) {
      if (requestSeq !== openRequestSeq || props.projectId !== projectId) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('service.toast.loadFailed'));
    }
  }

  async function handleApplicationChange(value: ComboboxOptionValue) {
    const projectId = props.projectId;
    if (!projectId) {
      return;
    }
    const applicationId = String(value || '');
    const requestSeq = ++versionRequestSeq;
    form.application_id = applicationId;
    form.version_id = '';
    errors.application_id = '';
    errors.version_id = '';
    submitError.value = '';
    const application = applications.value.find((item) => item.id === applicationId);
    form.code = application ? `${application.code}-default` : '';
    errors.code = '';
    versions.value = [];
    if (!applicationId) {
      return;
    }
    try {
      const page = await applicationApi.listVersions(projectId, applicationId, {
        per_page: 100,
      });
      if (
        requestSeq !== versionRequestSeq ||
        props.projectId !== projectId ||
        form.application_id !== applicationId
      ) {
        return;
      }
      versions.value = page.items;
      form.version_id = versions.value[0]?.id ?? '';
    } catch (error) {
      if (
        requestSeq !== versionRequestSeq ||
        props.projectId !== projectId ||
        form.application_id !== applicationId
      ) {
        return;
      }
      submitError.value = error instanceof Error ? error.message : t('service.toast.loadFailed');
    }
  }

  function applyCreateFailure(error: unknown) {
    const apiError = error as { code?: unknown; kind?: unknown; message?: unknown } | undefined;
    if (
      !apiError ||
      apiError.kind !== 'api' ||
      (apiError.code !== 'validation_failed' && apiError.code !== 'conflict') ||
      typeof apiError.message !== 'string' ||
      !/^Service code .+ is invalid$|^Service code already exists$/i.test(apiError.message)
    ) {
      return false;
    }
    errors.code = apiError.message;
    return true;
  }

  async function handleCreateOk() {
    if (isBusy.value) {
      return;
    }
    const projectId = props.projectId;
    if (!projectId) {
      submitError.value = t('application.toast.selectProjectRequired');
      return;
    }
    submitError.value = '';
    errors.application_id = form.application_id ? '' : t('service.create.applicationRequired');
    errors.version_id = form.version_id ? '' : t('service.create.versionRequired');
    const code = form.code.trim();
    errors.code = !code
      ? t('service.create.codeRequired')
      : serviceCodePattern.test(code)
        ? ''
        : t('service.create.codeInvalid');
    if (errors.application_id || errors.version_id || errors.code) {
      return;
    }
    setOperating(true);
    try {
      const created = await serviceApi.create(projectId, {
        application_id: form.application_id,
        version_id: form.version_id,
        code,
      });
      resetState();
      toast.success(t('service.create.saved'));
      await router.push(projectPath(projectId, `/service/${created.id}`));
    } catch (error) {
      if (applyCreateFailure(error)) {
        return;
      }
      submitError.value = error instanceof Error ? error.message : t('service.toast.deployFailed');
    } finally {
      setOperating(false);
    }
  }

  watch(
    () => props.projectId,
    () => {
      openRequestSeq += 1;
      versionRequestSeq += 1;
      resetState();
    }
  );

  onUnmounted(() => {
    openRequestSeq += 1;
    versionRequestSeq += 1;
  });

  defineExpose({
    open,
    close,
  });
</script>
