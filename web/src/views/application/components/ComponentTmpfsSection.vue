<template>
  <DetailInfoCard :title="t('application.componentDetail.sections.tmpfs')">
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
            <th>{{ t('application.componentDetail.fields.target') }}</th>
            <th>{{ t('application.componentDetail.fields.sizeBytes') }}</th>
            <th>{{ t('application.componentDetail.fields.mode') }}</th>
            <th class="w-32">{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(row, index) in rows" :key="`tmpfs-${index}`">
            <td class="min-w-60 break-all text-foreground">{{ row.target }}</td>
            <td class="min-w-52 text-foreground">{{ row.size_bytes }}</td>
            <td class="min-w-40 text-foreground">{{ row.mode }}</td>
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
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-3">
        <div>
          <label for="component-tmpfs-target" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.target') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-tmpfs-target"
            v-model="draft.target"
            :class="errors.target ? 'app-input-error' : ''"
            type="text"
            :aria-invalid="errors.target ? 'true' : undefined"
            :aria-describedby="errors.target ? 'component-tmpfs-target-error' : undefined"
            @input="errors.target = ''"
          />
          <p
            v-if="errors.target"
            id="component-tmpfs-target-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.target) }}
          </p>
        </div>
        <div>
          <label for="component-tmpfs-size" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.sizeBytes') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-tmpfs-size"
            v-model="draft.size_bytes"
            :class="errors.size_bytes ? 'app-input-error' : ''"
            inputmode="numeric"
            type="text"
            :aria-invalid="errors.size_bytes ? 'true' : undefined"
            :aria-describedby="errors.size_bytes ? 'component-tmpfs-size-error' : undefined"
            @input="errors.size_bytes = ''"
          />
          <p
            v-if="errors.size_bytes"
            id="component-tmpfs-size-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.size_bytes) }}
          </p>
        </div>
        <div>
          <label for="component-tmpfs-mode" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.mode') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-tmpfs-mode"
            v-model="draft.mode"
            :class="errors.mode ? 'app-input-error' : ''"
            type="text"
            :aria-invalid="errors.mode ? 'true' : undefined"
            :aria-describedby="errors.mode ? 'component-tmpfs-mode-error' : undefined"
            @input="errors.mode = ''"
          />
          <p
            v-if="errors.mode"
            id="component-tmpfs-mode-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.mode) }}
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
    componentFormErrorMessage,
    componentFormFromResponse,
    componentTmpfsRequestFromForm,
    validateTmpfsRow,
    type TmpfsFieldErrors,
    type TmpfsRow,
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
  const draft = reactive<TmpfsRow>({ target: '', size_bytes: '', mode: '' });
  const errors = reactive<TmpfsFieldErrors>({ target: '', size_bytes: '', mode: '' });

  const isBusy = computed(() => saving.value || props.busy);
  const rows = computed(() => componentFormFromResponse(props.component).tmpfs);
  const dialogTitle = computed(
    () =>
      `${editingIndex.value === null ? t('common.add') : t('common.edit')} ${t('application.componentDetail.sections.tmpfs')}`
  );

  function resetErrors() {
    Object.assign(errors, { target: '', size_bytes: '', mode: '' });
    submitError.value = '';
  }

  function openDialog(index?: number) {
    if (isBusy.value) {
      return;
    }
    editingIndex.value = index ?? null;
    Object.assign(
      draft,
      index === undefined ? { target: '', size_bytes: '', mode: '' } : rows.value[index]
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

  async function persist(nextRows: TmpfsRow[], onDialog: boolean) {
    const result = componentTmpfsRequestFromForm(nextRows);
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
      const updated = await applicationApi.updateVersionComponentAdvanced(
        props.projectId,
        props.versionId,
        props.component.id,
        {
          resources: props.component.resources,
          tmpfs: result.value,
          ulimits: props.component.ulimits.map((row) => ({ ...row })),
        }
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
    Object.assign(errors, validateTmpfsRow(draft));
    if (errors.target || errors.size_bytes || errors.mode) {
      return;
    }
    const nextRows = rows.value.map((row) => ({ ...row }));
    if (editingIndex.value === null) {
      nextRows.push({ ...draft });
    } else if (nextRows[editingIndex.value]) {
      nextRows[editingIndex.value] = { ...draft };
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
