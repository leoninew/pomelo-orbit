<template>
  <DetailInfoCard :title="t('application.componentDetail.fields.dependency')">
    <template #actions>
      <button v-if="editable" class="app-button-primary" :disabled="busy" @click="openDialog()">
        <Plus class="size-4" />
        {{ t('common.add') }}
      </button>
    </template>
    <AppEmptyState v-if="rows.length === 0" size="compact" />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table min-w-[560px]">
        <thead>
          <tr>
            <th>{{ t('application.componentDetail.fields.dependency') }}</th>
            <th>{{ t('application.componentDetail.fields.condition') }}</th>
            <th class="w-32">{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(row, index) in rows" :key="`dependency-${index}`">
            <td class="min-w-56 text-foreground">{{ row.name }}</td>
            <td class="min-w-56 text-foreground">{{ row.condition }}</td>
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
          <label for="component-dep-name" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.dependency') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="component-dep-name"
            v-model="draft.name"
            :invalid="Boolean(errors.name)"
            :aria-invalid="errors.name ? 'true' : undefined"
            :aria-describedby="errors.name ? 'component-dep-name-error' : undefined"
            :placeholder="t('application.componentDetail.fields.dependency')"
            :options="dependencyNames"
            @update:model-value="errors.name = ''"
          />
          <p v-if="errors.name" id="component-dep-name-error" class="app-field-error" role="alert">
            {{
              t(errors.name, {
                section: t('application.componentDetail.fields.dependency'),
              })
            }}
          </p>
        </div>
        <div>
          <label for="component-dep-condition" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.condition') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="component-dep-condition"
            v-model="draft.condition"
            :invalid="Boolean(errors.condition)"
            :aria-invalid="errors.condition ? 'true' : undefined"
            :aria-describedby="errors.condition ? 'component-dep-condition-error' : undefined"
            :placeholder="t('application.componentDetail.fields.condition')"
            :options="dependencyConditionValues"
            @update:model-value="errors.condition = ''"
          />
          <p
            v-if="errors.condition"
            id="component-dep-condition-error"
            class="app-field-error"
            role="alert"
          >
            {{
              t(errors.condition, {
                section: t('application.componentDetail.fields.dependency'),
              })
            }}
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
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
  import {
    componentDependenciesRequestFromForm,
    componentFormErrorMessage,
    componentFormFromResponse,
    dependencyConditionValues,
    validateDependencyRow,
    type DependencyFieldErrors,
    type DependencyRow,
  } from '../componentForm';

  const props = defineProps<{
    component: VersionComponentResp;
    projectId: string | null;
    versionId: string;
    dependencyNames: string[];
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
  const draft = reactive<DependencyRow>({ name: '', condition: '' });
  const errors = reactive<DependencyFieldErrors>({ name: '', condition: '' });

  const isBusy = computed(() => saving.value || props.busy);
  const rows = computed(() => componentFormFromResponse(props.component).dependencies);
  const dialogTitle = computed(
    () =>
      `${editingIndex.value === null ? t('common.add') : t('common.edit')} ${t('application.componentDetail.fields.dependency')}`
  );

  function resetErrors() {
    Object.assign(errors, { name: '', condition: '' });
    submitError.value = '';
  }

  function openDialog(index?: number) {
    if (isBusy.value) {
      return;
    }
    editingIndex.value = index ?? null;
    Object.assign(draft, index === undefined ? { name: '', condition: '' } : rows.value[index]);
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

  async function persist(nextRows: DependencyRow[], onDialog: boolean) {
    const result = componentDependenciesRequestFromForm({ dependencies: nextRows });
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
      const updated = await applicationApi.updateVersionComponentDependencies(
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
    Object.assign(errors, validateDependencyRow(draft));
    if (errors.name || errors.condition) {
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
