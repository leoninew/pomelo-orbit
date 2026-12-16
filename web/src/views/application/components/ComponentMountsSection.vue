<template>
  <DetailInfoCard :title="t('application.componentDetail.sections.mounts')">
    <template #actions>
      <button
        v-if="editable"
        class="app-button-primary"
        :disabled="busy"
        @click="openMountDialog()"
      >
        <Plus class="size-4" />
        {{ t('common.add') }}
      </button>
    </template>
    <AppEmptyState v-if="rows.length === 0" size="compact" />
    <div v-else class="overflow-x-auto">
      <table class="app-data-table min-w-[760px]">
        <thead>
          <tr>
            <th>{{ t('application.componentDetail.fields.sourceType') }}</th>
            <th>{{ t('application.componentDetail.fields.source') }}</th>
            <th>{{ t('application.componentDetail.fields.target') }}</th>
            <th>{{ t('application.componentDetail.fields.readOnly') }}</th>
            <th>{{ t('application.componentDetail.fields.shared') }}</th>
            <th class="w-48">{{ t('common.operation') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(row, index) in rows" :key="`mount-${index}`">
            <td class="min-w-28 text-foreground">{{ mountTypeLabel(row.source_type) }}</td>
            <td class="min-w-56 break-all text-foreground">{{ row.source }}</td>
            <td class="min-w-56 break-all text-foreground">{{ row.target }}</td>
            <td class="min-w-20 text-foreground">
              {{
                row.source_type === 'controlled_file'
                  ? '-'
                  : row.read_only
                    ? t('common.yes')
                    : t('common.no')
              }}
            </td>
            <td>{{ row.shared ? t('common.yes') : t('common.no') }}</td>
            <td class="app-table-actions w-36">
              <div v-if="editable" class="flex items-center gap-3">
                <button
                  v-if="row.source_type === 'controlled_file'"
                  class="app-link"
                  :disabled="busy"
                  @click="openContentDrawer(index)"
                >
                  {{ t('application.componentDetail.actions.content') }}
                </button>
                <button class="app-link" :disabled="busy" @click="openMountDialog(index)">
                  {{ t('common.edit') }}
                </button>
                <button class="app-link-danger" :disabled="busy" @click="deleteMount(index)">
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
    :open="mountDialogOpen"
    :title="t('application.versionDetail.dialog.componentMounts')"
    width-class="w-[min(760px,calc(100vw-32px))]"
    @update:open="handleMountDialogOpenChange"
  >
    <form novalidate @submit.prevent="saveMount">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div class="sm:col-span-2">
          <label for="component-mount-source-type" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.sourceType') }}
            <span class="text-destructive">*</span>
          </label>
          <SelectControl
            id="component-mount-source-type"
            :model-value="mountForm.source_type"
            :invalid="Boolean(mountErrors.source_type)"
            :aria-invalid="mountErrors.source_type ? 'true' : undefined"
            :aria-describedby="
              mountErrors.source_type ? 'component-mount-source-type-error' : undefined
            "
            :placeholder="t('application.detail.placeholders.mountSourceType')"
            :options="mountSourceTypeValues"
            @update:model-value="updateSourceType"
          />
          <p
            v-if="mountErrors.source_type"
            id="component-mount-source-type-error"
            class="app-field-error"
            role="alert"
          >
            {{ mountErrorText(mountErrors.source_type) }}
          </p>
        </div>
        <div>
          <label for="component-mount-source" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.source') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-mount-source"
            v-model="mountForm.source"
            :class="mountErrors.source ? 'app-input-error' : ''"
            type="text"
            :aria-invalid="mountErrors.source ? 'true' : undefined"
            :aria-describedby="mountErrors.source ? 'component-mount-source-error' : undefined"
            @input="mountErrors.source = ''"
          />
          <p
            v-if="mountErrors.source"
            id="component-mount-source-error"
            class="app-field-error"
            role="alert"
          >
            {{ mountErrorText(mountErrors.source) }}
          </p>
        </div>
        <div>
          <label for="component-mount-target" class="app-field-label mb-1.5 block">
            {{ t('application.componentDetail.fields.target') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-mount-target"
            v-model="mountForm.target"
            :class="mountErrors.target ? 'app-input-error' : ''"
            type="text"
            :aria-invalid="mountErrors.target ? 'true' : undefined"
            :aria-describedby="mountErrors.target ? 'component-mount-target-error' : undefined"
            @input="mountErrors.target = ''"
          />
          <p
            v-if="mountErrors.target"
            id="component-mount-target-error"
            class="app-field-error"
            role="alert"
          >
            {{ mountErrorText(mountErrors.target) }}
          </p>
        </div>
        <label
          v-if="mountForm.source_type !== 'controlled_file'"
          class="flex items-center gap-2 self-end pb-2"
        >
          <input v-model="mountForm.read_only" class="app-checkbox" type="checkbox" />
          <span class="text-sm text-foreground">
            {{ t('application.componentDetail.fields.readOnly') }}
          </span>
        </label>
        <label
          v-if="['directory', 'file'].includes(mountForm.source_type)"
          class="flex items-center gap-2 self-end pb-2"
        >
          <input v-model="mountForm.source_is_host_path" class="app-checkbox" type="checkbox" />
          <span class="text-sm text-foreground">
            {{ t('application.componentDetail.fields.sourceIsHostPath') }}
          </span>
        </label>
        <label
          v-if="mountForm.source_type === 'directory'"
          class="flex items-center gap-2 self-end pb-2"
        >
          <input v-model="mountForm.shared" class="app-checkbox" type="checkbox" />
          <span class="text-sm text-foreground">
            {{ t('application.componentDetail.fields.shared') }}
          </span>
        </label>
      </div>
      <p v-if="mountDialogError" class="app-field-error mt-3" role="alert">
        {{ mountDialogError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="t('common.save')"
        @cancel="closeMountDialog"
        @confirm="saveMount"
      />
    </template>
  </AppDialog>

  <AppDrawer
    :open="contentDrawerOpen"
    :title="t('application.componentDetail.fields.content')"
    width-class="w-[min(960px,100vw)]"
    body-class="min-h-0 flex-1 overflow-hidden p-0"
    @update:open="handleContentDrawerOpenChange"
  >
    <div class="flex h-full min-h-0 flex-col gap-4 p-6 text-sm">
      <div class="shrink-0 space-y-3">
        <div class="space-y-1.5">
          <label for="component-mount-file-mode" class="app-field-label block">
            {{ t('application.componentDetail.fields.fileMode') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="component-mount-file-mode"
            v-model="contentForm.mode"
            :class="contentErrors.mode ? 'app-input-error' : ''"
            inputmode="numeric"
            placeholder="0600"
            :aria-invalid="contentErrors.mode ? 'true' : undefined"
            :aria-describedby="contentErrors.mode ? 'component-mount-file-mode-error' : undefined"
            @input="contentErrors.mode = ''"
          />
          <p
            v-if="contentErrors.mode"
            id="component-mount-file-mode-error"
            class="app-field-error"
            role="alert"
          >
            {{ contentErrors.mode }}
          </p>
        </div>
        <ControlledFileWritePolicy
          id="version-mount-policy"
          v-model="contentForm.ignore_if_exists"
        />
      </div>
      <label class="app-field-label shrink-0">
        {{ t('application.componentDetail.fields.content') }}
      </label>
      <div class="min-h-0 flex-1">
        <MonacoEditor v-model="contentForm.content" language="plaintext" height="100%" />
      </div>
      <p v-if="contentError" class="app-field-error shrink-0" role="alert">
        {{ contentError }}
      </p>
    </div>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="t('common.save')"
        @cancel="closeContentDrawer"
        @confirm="saveContent"
      />
    </template>
  </AppDrawer>
</template>

<script setup lang="ts">
  import { Plus } from '@lucide/vue';
  import { computed, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import ControlledFileWritePolicy from '@/components/application/ControlledFileWritePolicy.vue';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppDrawer from '@/components/ui/AppDrawer.vue';
  import AppEmptyState from '@/components/ui/AppEmptyState.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import DetailInfoCard from '@/components/ui/DetailInfoCard.vue';
  import MonacoEditor from '@/components/ui/MonacoEditor.vue';
  import SelectControl from '@/components/ui/SelectControl.vue';
  import { useToast } from '@/composables/useToast';
  import type { VersionComponentResp } from '@/gen/proto/orbit/v1/application/version';
  import {
    componentFormErrorMessage,
    componentFormFromResponse,
    componentMountsRequestFromForm,
    emptyMountRow,
    isValidControlledFileMode,
    mountSourceTypeValues,
    validateMountRow,
    type MountFieldErrors,
    type MountRow,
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

  const saving = ref(false);
  const mountDialogOpen = ref(false);
  const editingMountIndex = ref<number | null>(null);
  const mountForm = reactive<MountRow>(emptyMountRow());
  const mountDialogError = ref('');
  const mountErrors = reactive<MountFieldErrors>({ source_type: '', source: '', target: '' });

  const contentDrawerOpen = ref(false);
  const contentMountIndex = ref<number | null>(null);
  const contentForm = reactive({
    content: '',
    mode: '0644',
    ignore_if_exists: false,
  });
  const contentError = ref('');
  const contentErrors = reactive({ mode: '' });

  const isBusy = computed(() => saving.value || props.busy);
  const rows = computed(() => componentFormFromResponse(props.component).mounts);

  function mountTypeLabel(value: string): string {
    const labels: Record<string, string> = {
      directory: t('application.componentDetail.mountTypes.directory'),
      file: t('application.componentDetail.mountTypes.file'),
      named_volume: t('application.componentDetail.mountTypes.namedVolume'),
      controlled_file: t('application.componentDetail.mountTypes.controlledFile'),
    };
    return (labels[value] ?? value) || t('common.notSet');
  }

  function mountErrorText(key: string): string {
    if (key === 'application.componentDetail.validation.rowIncomplete') {
      return componentFormErrorMessage(t, 'mounts');
    }
    return t(key);
  }

  function resetMountErrors() {
    Object.assign(mountErrors, { source_type: '', source: '', target: '' });
    mountDialogError.value = '';
  }

  function openMountDialog(index?: number) {
    if (isBusy.value) {
      return;
    }
    const mount = index === undefined ? emptyMountRow() : rows.value[index];
    if (!mount) {
      return;
    }
    Object.assign(mountForm, { ...mount });
    editingMountIndex.value = index ?? null;
    resetMountErrors();
    mountDialogOpen.value = true;
  }

  function closeMountDialog() {
    if (saving.value) {
      return;
    }
    mountDialogOpen.value = false;
    editingMountIndex.value = null;
    resetMountErrors();
  }

  function handleMountDialogOpenChange(open: boolean) {
    if (!open) {
      closeMountDialog();
    }
  }

  function updateSourceType(value: string | number) {
    if (value !== 'directory') {
      mountForm.shared = false;
    }
    mountForm.source_type = String(value);
    if (mountForm.source_type === 'controlled_file') {
      mountForm.read_only = false;
    }
    mountErrors.source_type = '';
    if (mountForm.source_type !== 'directory' && mountForm.source_type !== 'file') {
      mountForm.source_is_host_path = false;
    }
    mountForm.content = '';
    mountForm.mode = mountForm.source_type === 'controlled_file' ? '0644' : '';
    mountForm.ignore_if_exists = false;
  }

  function openContentDrawer(index: number) {
    if (isBusy.value) {
      return;
    }
    const mount = rows.value[index];
    if (!mount || mount.source_type !== 'controlled_file') {
      return;
    }
    contentMountIndex.value = index;
    contentForm.content = mount.content;
    contentForm.mode = mount.mode;
    contentForm.ignore_if_exists = mount.ignore_if_exists;
    contentError.value = '';
    contentErrors.mode = '';
    contentDrawerOpen.value = true;
  }

  function closeContentDrawer() {
    if (saving.value) {
      return;
    }
    contentDrawerOpen.value = false;
    contentMountIndex.value = null;
    contentError.value = '';
    contentErrors.mode = '';
  }

  function handleContentDrawerOpenChange(open: boolean) {
    if (!open) {
      closeContentDrawer();
    }
  }

  async function persistMounts(
    nextMounts: MountRow[]
  ): Promise<{ status: 'saved' | 'invalid' | 'failed'; error?: string }> {
    const result = componentMountsRequestFromForm({ mounts: nextMounts });
    if (!result.valid) {
      return { status: 'invalid' };
    }
    if (!props.projectId) {
      return { status: 'failed', error: t('application.toast.selectProjectRequired') };
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const updated = await applicationApi.updateVersionComponentMounts(
        props.projectId,
        props.versionId,
        props.component.id,
        result.value
      );
      emit('saved', updated);
      toast.success(t('application.toast.updateSuccess'));
      return { status: 'saved' };
    } catch (error) {
      return {
        status: 'failed',
        error: error instanceof Error ? error.message : t('application.toast.updateFailed'),
      };
    } finally {
      saving.value = false;
      emit('update:busy', false);
    }
  }

  async function saveMount() {
    if (isBusy.value) {
      return;
    }
    mountDialogError.value = '';
    Object.assign(mountErrors, validateMountRow(mountForm));
    if (mountErrors.source_type || mountErrors.source || mountErrors.target) {
      return;
    }
    const nextMounts = rows.value.map((row) => ({ ...row }));
    const mount = { ...mountForm };
    if (editingMountIndex.value === null) {
      nextMounts.push(mount);
    } else if (nextMounts[editingMountIndex.value]) {
      nextMounts[editingMountIndex.value] = mount;
    } else {
      return;
    }
    const outcome = await persistMounts(nextMounts);
    if (outcome.status === 'invalid') {
      mountDialogError.value = componentFormErrorMessage(t, 'mounts');
      return;
    }
    if (outcome.status === 'failed') {
      mountDialogError.value = outcome.error ?? t('application.toast.updateFailed');
      return;
    }
    mountDialogOpen.value = false;
    editingMountIndex.value = null;
  }

  async function saveContent() {
    if (isBusy.value || contentMountIndex.value === null) {
      return;
    }
    contentError.value = '';
    contentErrors.mode = isValidControlledFileMode(contentForm.mode)
      ? ''
      : componentFormErrorMessage(t, 'mounts');
    if (contentErrors.mode) {
      return;
    }
    const nextMounts = rows.value.map((row) => ({ ...row }));
    const mount = nextMounts[contentMountIndex.value];
    if (!mount || mount.source_type !== 'controlled_file') {
      return;
    }
    mount.content = contentForm.content;
    mount.mode = contentForm.mode;
    mount.ignore_if_exists = contentForm.ignore_if_exists;
    const outcome = await persistMounts(nextMounts);
    if (outcome.status === 'invalid') {
      contentError.value = componentFormErrorMessage(t, 'mounts');
      return;
    }
    if (outcome.status === 'failed') {
      contentError.value = outcome.error ?? t('application.toast.updateFailed');
      return;
    }
    contentDrawerOpen.value = false;
    contentMountIndex.value = null;
  }

  async function deleteMount(index: number) {
    if (isBusy.value) {
      return;
    }
    const outcome = await persistMounts(rows.value.filter((_, rowIndex) => rowIndex !== index));
    if (outcome.status === 'invalid') {
      toast.error(componentFormErrorMessage(t, 'mounts'));
    } else if (outcome.status === 'failed') {
      toast.error(outcome.error ?? t('application.toast.updateFailed'));
    }
  }

  watch(
    () => [props.projectId, props.versionId, props.component.id] as const,
    () => {
      mountDialogOpen.value = false;
      editingMountIndex.value = null;
      resetMountErrors();
      contentDrawerOpen.value = false;
      contentMountIndex.value = null;
      contentError.value = '';
      contentErrors.mode = '';
    }
  );
</script>
