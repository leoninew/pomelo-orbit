<template>
  <DetailInfoCard :title="t('application.componentDetail.sections.ulimits')">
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
            <th>{{ t('application.componentDetail.fields.name') }}</th>
            <th>{{ t('application.componentDetail.fields.soft') }}</th>
            <th>{{ t('application.componentDetail.fields.hard') }}</th>
            <th class="w-32">{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(row, index) in rows" :key="`ulimit-${index}`">
            <td class="min-w-52 text-foreground">{{ row.name }}</td>
            <td class="min-w-52 text-foreground">{{ row.soft }}</td>
            <td class="min-w-52 text-foreground">{{ row.hard }}</td>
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
          <label for="component-ulimit-name" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.name') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="component-ulimit-name"
            v-model="draft.name"
            :invalid="Boolean(errors.name)"
            :aria-invalid="errors.name ? 'true' : undefined"
            :aria-describedby="errors.name ? 'component-ulimit-name-error' : undefined"
            :placeholder="t('application.componentDetail.fields.name')"
            :options="ulimitNameValues"
            @update:model-value="errors.name = ''"
          />
          <p
            v-if="errors.name"
            id="component-ulimit-name-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.name) }}
          </p>
        </div>
        <div>
          <label for="component-ulimit-soft" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.soft') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-ulimit-soft"
            v-model="draft.soft"
            :class="errors.soft ? 'app-input-error' : ''"
            inputmode="numeric"
            type="text"
            :aria-invalid="errors.soft ? 'true' : undefined"
            :aria-describedby="errors.soft ? 'component-ulimit-soft-error' : undefined"
            @input="errors.soft = ''"
          />
          <p
            v-if="errors.soft"
            id="component-ulimit-soft-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.soft) }}
          </p>
        </div>
        <div>
          <label for="component-ulimit-hard" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.hard') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-ulimit-hard"
            v-model="draft.hard"
            :class="errors.hard ? 'app-input-error' : ''"
            inputmode="numeric"
            type="text"
            :aria-invalid="errors.hard ? 'true' : undefined"
            :aria-describedby="errors.hard ? 'component-ulimit-hard-error' : undefined"
            @input="errors.hard = ''"
          />
          <p
            v-if="errors.hard"
            id="component-ulimit-hard-error"
            class="app-field-error"
            role="alert"
          >
            {{ t(errors.hard) }}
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
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
  import {
    componentFormErrorMessage,
    componentFormFromResponse,
    componentUlimitsRequestFromForm,
    ulimitNameValues,
    validateUlimitRow,
    type UlimitFieldErrors,
    type UlimitRow,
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
  const draft = reactive<UlimitRow>({ name: '', soft: '', hard: '' });
  const errors = reactive<UlimitFieldErrors>({ name: '', soft: '', hard: '' });

  const isBusy = computed(() => saving.value || props.busy);
  const rows = computed(() => componentFormFromResponse(props.component).ulimits);
  const dialogTitle = computed(
    () =>
      `${editingIndex.value === null ? t('common.add') : t('common.edit')} ${t('application.componentDetail.sections.ulimits')}`
  );

  function resetErrors() {
    Object.assign(errors, { name: '', soft: '', hard: '' });
    submitError.value = '';
  }

  function openDialog(index?: number) {
    if (isBusy.value) {
      return;
    }
    editingIndex.value = index ?? null;
    Object.assign(
      draft,
      index === undefined ? { name: '', soft: '', hard: '' } : rows.value[index]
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

  async function persist(nextRows: UlimitRow[], onDialog: boolean) {
    const result = componentUlimitsRequestFromForm(nextRows);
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
          tmpfs: props.component.tmpfs.map((row) => ({ ...row })),
          ulimits: result.value,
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
    Object.assign(errors, validateUlimitRow(draft));
    if (errors.name || errors.soft || errors.hard) {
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
