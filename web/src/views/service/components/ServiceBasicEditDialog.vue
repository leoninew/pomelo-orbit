<template>
  <AppDialog
    v-if="service"
    :open="isOpen"
    :title="t('service.detail.dialog.editBasic')"
    width-class="w-[min(640px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form novalidate @submit.prevent="saveBasicInfo">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="space-y-4">
        <div class="space-y-1.5">
          <label class="app-field-label mb-1.5 block">
            {{ t('service.fields.application') }}
          </label>
          <AppInput :model-value="service.application_name" type="text" disabled />
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label mb-1.5 block">
            {{ t('service.fields.code') }}
          </label>
          <AppInput :model-value="service.code" type="text" disabled />
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label mb-1.5 block">
            {{ t('service.fields.version') }}
            <span class="text-destructive">*</span>
          </label>
          <ComboboxSelect
            :model-value="versionId"
            :options="versionSelectOptions"
            :placeholder="t('service.create.selectVersion')"
            :invalid="Boolean(versionError)"
            width-class="w-full"
            @update:model-value="handleVersionChange"
          />
          <p v-if="versionError" class="app-field-error" role="alert">
            {{ versionError }}
          </p>
        </div>
      </div>
      <p v-if="submitError" class="app-field-error mt-3" role="alert">
        {{ submitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="t('common.save')"
        @cancel="close"
        @confirm="saveBasicInfo"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import { serviceApi } from '@/api/service/service';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import ComboboxSelect, { type ComboboxOptionValue } from '@/components/ui/ComboboxSelect.vue';
  import { useToast } from '@/composables/useToast';
  import type { VersionResp } from '@/gen/proto/orbit/v1/application/version';
  import type { ServiceResp } from '@/gen/proto/orbit/v1/service/service';

  const props = withDefaults(
    defineProps<{
      service: ServiceResp | undefined;
      projectId: string | null;
      busy?: boolean;
    }>(),
    {
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:busy': [busy: boolean];
    saved: [service: ServiceResp];
  }>();

  const { t } = useI18n();
  const toast = useToast();

  const isOpen = ref(false);
  const operating = ref(false);
  const versions = ref<VersionResp[]>([]);
  const versionId = ref('');
  const versionError = ref('');
  const submitError = ref('');

  let openRequestSeq = 0;

  const isBusy = computed(() => operating.value || props.busy);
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

  function resetState() {
    isOpen.value = false;
    versions.value = [];
    versionId.value = '';
    versionError.value = '';
    submitError.value = '';
  }

  function close() {
    if (operating.value) {
      return;
    }
    openRequestSeq += 1;
    resetState();
  }

  function handleOpenChange(openValue: boolean) {
    if (!openValue) {
      close();
    }
  }

  function handleVersionChange(value: ComboboxOptionValue) {
    versionId.value = String(value || '');
    versionError.value = '';
  }

  async function open() {
    const current = props.service;
    const projectId = props.projectId;
    if (!current || !projectId || isBusy.value) {
      return;
    }
    const requestSeq = ++openRequestSeq;
    versionId.value = current.version_id;
    versionError.value = '';
    submitError.value = '';
    try {
      const page = await applicationApi.listVersions(projectId, current.application_id, {
        per_page: 100,
      });
      if (
        requestSeq !== openRequestSeq ||
        props.projectId !== projectId ||
        props.service?.id !== current.id
      ) {
        return;
      }
      versions.value = page.items;
      isOpen.value = true;
    } catch (error) {
      if (requestSeq !== openRequestSeq || props.projectId !== projectId) {
        return;
      }
      toast.error(error instanceof Error ? error.message : t('service.toast.loadFailed'));
    }
  }

  async function saveBasicInfo() {
    const current = props.service;
    const projectId = props.projectId;
    if (!current || !projectId || isBusy.value) {
      return;
    }
    submitError.value = '';
    versionError.value = versionId.value ? '' : t('service.create.versionRequired');
    if (versionError.value) {
      return;
    }
    setOperating(true);
    try {
      const updated = await serviceApi.updateBasic(projectId, current.id, {
        version_id: versionId.value,
      });
      emit('saved', updated);
      resetState();
      toast.success(t('service.detail.saved'));
    } catch (error) {
      submitError.value = error instanceof Error ? error.message : t('service.detail.saveFailed');
    } finally {
      setOperating(false);
    }
  }

  watch(
    () => [props.projectId, props.service?.id] as const,
    () => {
      openRequestSeq += 1;
      resetState();
    }
  );

  onUnmounted(() => {
    openRequestSeq += 1;
  });

  defineExpose({
    open,
    close,
  });
</script>
