<template>
  <DetailInfoCard :title="t('application.componentDetail.sections.devices')">
    <template #actions>
      <button v-if="editable" class="app-button-primary" :disabled="busy" @click="openDialog()">
        <Plus class="size-4" />
        {{ t('common.add') }}
      </button>
    </template>
    <AppEmptyState v-if="rows.length === 0" size="compact" />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table min-w-[720px]">
        <thead>
          <tr>
            <th>{{ t('application.componentDetail.fields.driver') }}</th>
            <th>{{ t('application.componentDetail.fields.count') }}</th>
            <th>{{ t('application.componentDetail.fields.capabilities') }}</th>
            <th class="w-32">{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(row, index) in rows" :key="`device-${index}`">
            <td class="min-w-52 text-foreground">{{ row.driver }}</td>
            <td class="min-w-40 text-foreground">{{ row.count }}</td>
            <td class="min-w-60 break-all text-foreground">{{ row.capabilities.join(', ') }}</td>
            <td class="app-table-actions w-32">
              <div v-if="editable" class="flex items-center gap-3">
                <button class="app-link" :disabled="busy" @click="openDialog(index)">
                  {{ t('common.edit') }}
                </button>
                <button class="app-link-danger" :disabled="busy" @click="removeRow(index)">
                  {{ t('common.delete') }}
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </DetailInfoCard>

  <AppDialog
    :open="dialogOpen"
    :title="dialogTitle"
    width-class="w-[min(640px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form novalidate @submit.prevent="submit">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div>
          <label for="component-device-driver" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.driver') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-device-driver"
            v-model="draft.driver"
            :class="errors.driver ? 'app-input-error' : ''"
            type="text"
            :aria-invalid="errors.driver ? 'true' : undefined"
            :aria-describedby="errors.driver ? 'component-device-driver-error' : undefined"
            @input="errors.driver = ''"
          />
          <p
            v-if="errors.driver"
            id="component-device-driver-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.driver) }}
          </p>
        </div>
        <div>
          <label for="component-device-count" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.count') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-device-count"
            v-model="draft.count"
            :class="errors.count ? 'app-input-error' : ''"
            type="text"
            :aria-invalid="errors.count ? 'true' : undefined"
            :aria-describedby="errors.count ? 'component-device-count-error' : undefined"
            @input="errors.count = ''"
          />
          <p
            v-if="errors.count"
            id="component-device-count-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.count) }}
          </p>
        </div>
        <div class="sm:col-span-2">
          <label for="component-device-capabilities" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.capabilities') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-device-capabilities"
            v-model="draft.capabilities"
            :class="errors.capabilities ? 'app-input-error' : ''"
            type="text"
            :aria-invalid="errors.capabilities ? 'true' : undefined"
            :aria-describedby="
              errors.capabilities ? 'component-device-capabilities-error' : undefined
            "
            @input="errors.capabilities = ''"
          />
          <p
            v-if="errors.capabilities"
            id="component-device-capabilities-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.capabilities) }}
          </p>
        </div>
      </div>
      <p v-if="submitError" class="app-field-error mt-3" role="alert">{{ submitError }}</p>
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
  import { Plus } from '@lucide/vue';
  import { computed, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import { useToast } from '@/composables/useToast';
  import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
  import {
    componentDevicesRequestFromForm,
    componentFormErrorMessage,
    componentFormFromResponse,
    parseDeviceCapabilities,
    validateDeviceRow,
    type DeviceFieldErrors,
    type DeviceRow,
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
  const editingIndex = ref<number | null>(null);
  const saving = ref(false);
  const submitError = ref('');
  const draft = reactive({ driver: 'nvidia', count: 'all', capabilities: 'gpu' });
  const errors = reactive<DeviceFieldErrors>({ driver: '', count: '', capabilities: '' });

  const isBusy = computed(() => saving.value || props.busy);
  const rows = computed(() => componentFormFromResponse(props.component).devices);
  const dialogTitle = computed(
    () =>
      `${editingIndex.value === null ? t('common.add') : t('common.edit')} ${t('application.componentDetail.sections.devices')}`
  );

  function resetErrors() {
    Object.assign(errors, { driver: '', count: '', capabilities: '' });
    submitError.value = '';
  }

  function openDialog(index?: number) {
    if (isBusy.value) {
      return;
    }
    editingIndex.value = index ?? null;
    const device = index === undefined ? undefined : rows.value[index];
    Object.assign(
      draft,
      device === undefined
        ? { driver: 'nvidia', count: 'all', capabilities: 'gpu' }
        : {
            driver: device.driver,
            count: device.count,
            capabilities: device.capabilities.join(', '),
          }
    );
    resetErrors();
    dialogOpen.value = true;
  }

  function closeDialog() {
    if (saving.value) {
      return;
    }
    dialogOpen.value = false;
    editingIndex.value = null;
    resetErrors();
  }

  function handleOpenChange(open: boolean) {
    if (!open) {
      closeDialog();
    }
  }

  async function persist(nextRows: DeviceRow[], onDialog: boolean) {
    const result = componentDevicesRequestFromForm(nextRows);
    if (!result.valid) {
      const message = componentFormErrorMessage(t, result.error);
      if (onDialog) {
        submitError.value = message;
      } else {
        toast.error(message);
      }
      return false;
    }
    if (!props.projectId) {
      const message = t('application.toast.selectProjectRequired');
      if (onDialog) {
        submitError.value = message;
      } else {
        toast.error(message);
      }
      return false;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await applicationApi.updateVersionComponentDevices(
        props.projectId,
        props.versionId,
        props.component.id,
        result.value
      );
      emit('saved', updated);
      toast.success(t('application.toast.updateSuccess'));
      return true;
    } catch (error) {
      const message = error instanceof Error ? error.message : t('application.toast.updateFailed');
      if (onDialog) {
        submitError.value = message;
      } else {
        toast.error(message);
      }
      return false;
    } finally {
      saving.value = false;
      emit('update:busy', false);
    }
  }

  async function submit() {
    if (isBusy.value) {
      return;
    }
    submitError.value = '';
    Object.assign(errors, validateDeviceRow(draft.driver, draft.count, draft.capabilities));
    if (errors.driver || errors.count || errors.capabilities) {
      return;
    }
    const nextRows = rows.value.map((row) => ({ ...row, capabilities: [...row.capabilities] }));
    const record: DeviceRow = {
      driver: draft.driver,
      count: draft.count,
      capabilities: parseDeviceCapabilities(draft.capabilities),
    };
    if (editingIndex.value === null) {
      nextRows.push(record);
    } else if (nextRows[editingIndex.value]) {
      nextRows[editingIndex.value] = record;
    } else {
      return;
    }
    if (await persist(nextRows, true)) {
      dialogOpen.value = false;
      editingIndex.value = null;
    }
  }

  async function removeRow(index: number) {
    if (isBusy.value) {
      return;
    }
    await persist(
      rows.value.filter((_, rowIndex) => rowIndex !== index),
      false
    );
  }

  watch(
    () => [props.projectId, props.versionId, props.component.id] as const,
    () => {
      dialogOpen.value = false;
      editingIndex.value = null;
      resetErrors();
    }
  );
</script>
