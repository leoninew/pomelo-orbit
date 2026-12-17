<template>
  <AppDialog
    :open="open"
    :title="t('project.importHandover')"
    width-class="w-[min(600px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form class="space-y-4" novalidate @submit.prevent="handleImport">
      <div class="space-y-1.5">
        <label id="handover-file-label" class="app-field-label block">
          {{ t('project.handoverFile') }}
          <span class="text-destructive">*</span>
        </label>
        <input
          id="handover-file"
          ref="handoverFileInput"
          :key="handoverFileInputKey"
          type="file"
          accept="application/json,.json"
          class="sr-only"
          :disabled="operating"
          :aria-invalid="handoverErrors.file ? 'true' : undefined"
          :aria-labelledby="'handover-file-label'"
          :aria-describedby="handoverErrors.file ? 'handover-file-error' : undefined"
          @change="handleHandoverFile"
        />
        <div
          class="flex min-h-28 flex-col gap-3 rounded-md border border-dashed bg-card p-4 sm:flex-row sm:items-center"
          :class="[
            handoverErrors.file ? 'border-destructive' : 'border-input',
            operating ? 'cursor-not-allowed opacity-60' : 'hover:border-ring',
          ]"
          :aria-labelledby="'handover-file-label'"
          @dragover.prevent
          @drop.prevent="handleHandoverFileDrop"
        >
          <span
            class="flex size-9 shrink-0 items-center justify-center rounded-md bg-[var(--workspace-brand-soft)] text-[var(--workspace-brand-ink)]"
            aria-hidden="true"
          >
            <FileUp class="size-5" />
          </span>
          <template v-if="handoverFile">
            <div class="min-w-0 flex-1">
              <AppTruncatedText
                :text="handoverFile.name"
                class="text-sm font-medium text-foreground"
              />
              <p class="mt-0.5 text-sm text-muted-foreground">
                {{ formatHandoverFileSize(handoverFile.size) }}
              </p>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <button
                type="button"
                class="app-button"
                :disabled="operating"
                @click="selectHandoverFile"
              >
                <FileUp class="size-4" />
                {{ t('project.handoverChooseFile') }}
              </button>
              <button
                type="button"
                class="app-button w-9 p-0"
                :disabled="operating"
                :aria-label="t('common.remove')"
                :title="t('common.remove')"
                @click="clearHandoverFile"
              >
                <X class="size-4" aria-hidden="true" />
              </button>
            </div>
          </template>
          <template v-else>
            <p class="min-w-0 flex-1 text-sm text-muted-foreground">
              {{ t('project.handoverFileEmpty') }}
            </p>
            <button
              type="button"
              class="app-button-primary shrink-0"
              :disabled="operating"
              @click="selectHandoverFile"
            >
              <FileUp class="size-4" />
              {{ t('project.handoverChooseFile') }}
            </button>
          </template>
        </div>
        <p v-if="handoverErrors.file" id="handover-file-error" class="app-field-error" role="alert">
          {{ handoverErrors.file }}
        </p>
      </div>

      <div class="space-y-1.5">
        <label class="app-field-label block" for="handover-decryption-key">
          {{ t('project.handoverDecryptionKey') }}
        </label>
        <AppInput
          id="handover-decryption-key"
          v-model="handoverDecryptionKey"
          type="password"
          autocomplete="off"
          :placeholder="t('project.handoverDecryptionKeyHint')"
          :disabled="operating || !handoverOverrideEnvironment"
        />
      </div>

      <label
        class="flex items-start gap-2 text-sm text-foreground"
        for="handover-override-environment"
      >
        <input
          id="handover-override-environment"
          v-model="handoverOverrideEnvironment"
          type="checkbox"
          class="app-checkbox mt-0.5"
          :disabled="operating"
        />
        <span>{{ t('project.handoverOverrideEnvironment') }}</span>
      </label>

      <div class="space-y-1.5">
        <span id="handover-mode-label" class="app-field-label block">
          {{ t('project.handoverMode') }}
        </span>
        <div
          class="flex h-10 items-center gap-3"
          role="group"
          aria-labelledby="handover-mode-label"
        >
          <button
            type="button"
            class="text-sm transition-colors disabled:cursor-not-allowed disabled:opacity-50"
            :class="handoverMode === 'new' ? 'text-foreground' : 'text-muted-foreground'"
            :disabled="operating"
            @click="setHandoverMode(false)"
          >
            {{ t('project.handoverModeNew') }}
          </button>
          <SwitchRoot
            :model-value="handoverMode === 'replace'"
            class="app-switch-root"
            :disabled="operating"
            :aria-label="t('project.handoverMode')"
            @update:model-value="setHandoverMode"
          >
            <SwitchThumb class="app-switch-thumb" />
          </SwitchRoot>
          <button
            type="button"
            class="text-sm transition-colors disabled:cursor-not-allowed disabled:opacity-50"
            :class="handoverMode === 'replace' ? 'text-foreground' : 'text-muted-foreground'"
            :disabled="operating"
            @click="setHandoverMode(true)"
          >
            {{ t('project.handoverModeReplace') }}
          </button>
        </div>
      </div>

      <template v-if="handoverMode === 'new'">
        <div class="space-y-1.5">
          <label class="app-field-label block" for="handover-project-name">
            {{ t('project.name') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="handover-project-name"
            v-model="handoverForm.name"
            type="text"
            :maxlength="PROJECT_NAME_MAX_LENGTH"
            :class="handoverErrors.name ? 'app-input-error' : ''"
            :disabled="operating"
            :aria-invalid="handoverErrors.name ? 'true' : undefined"
            @input="handoverErrors.name = ''"
          />
          <p v-if="handoverErrors.name" class="app-field-error" role="alert">
            {{ handoverErrors.name }}
          </p>
        </div>
        <div class="space-y-1.5">
          <label class="app-field-label block" for="handover-project-code">
            {{ t('project.code') }}
            <span class="text-destructive">*</span>
          </label>
          <AppInput
            id="handover-project-code"
            v-model="handoverForm.code"
            type="text"
            :class="handoverErrors.code ? 'app-input-error' : ''"
            :placeholder="t('project.codeHint')"
            :disabled="operating"
            :aria-invalid="handoverErrors.code ? 'true' : undefined"
            @input="handoverErrors.code = ''"
          />
          <p v-if="handoverErrors.code" class="app-field-error" role="alert">
            {{ handoverErrors.code }}
          </p>
        </div>
      </template>
      <div v-else class="space-y-1.5">
        <label class="app-field-label block">
          {{ t('project.handoverTargetProject') }}
          <span class="text-destructive">*</span>
        </label>
        <ComboboxSelect
          v-model="handoverTargetProjectId"
          :options="targetOptions"
          :placeholder="t('project.handoverTargetProject')"
          :disabled="operating"
          :invalid="Boolean(handoverErrors.targetProject)"
          @update:model-value="handoverErrors.targetProject = ''"
        />
        <p v-if="handoverErrors.targetProject" class="app-field-error" role="alert">
          {{ handoverErrors.targetProject }}
        </p>
      </div>
      <button type="submit" class="sr-only" tabindex="-1" aria-hidden="true"></button>
    </form>
    <p v-if="handoverSubmitError" class="app-field-error mt-3" role="alert">
      {{ handoverSubmitError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="operating"
        :confirm-label="t('project.importHandover')"
        @cancel="handleOpenChange(false)"
        @confirm="handleImport"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { FileUp, X } from '@lucide/vue';
  import { computed, onUnmounted, reactive, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { SwitchRoot, SwitchThumb } from 'reka-ui';
  import { projectApi } from '@/api/project/project';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import AppTruncatedText from '@/components/ui/AppTruncatedText.vue';
  import ComboboxSelect from '@/components/ui/ComboboxSelect.vue';
  import { useStatusAsync } from '@/composables/useStatusAsync';
  import { useToast } from '@/composables/useToast';
  import type { ProjectResp } from '@/gen/proto/orbit/v1/project/project';
  import { useProjectStore } from '@/stores/project';
  import { useProjectInitializationStore } from '@/stores/projectInitialization';
  import {
    formatHandoverFileSize,
    isJsonHandoverFile,
    PROJECT_NAME_MAX_LENGTH,
    validateProjectCode,
    validateProjectName,
  } from '../projectForm';

  const props = defineProps<{
    open: boolean;
    targetProjects: ProjectResp[];
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    imported: [project: ProjectResp];
  }>();

  const { t } = useI18n();
  const toast = useToast();
  const projectStore = useProjectStore();
  const initializationStore = useProjectInitializationStore();
  const { loading: operating, execute: executeOp } = useStatusAsync();

  let active = true;
  onUnmounted(() => {
    active = false;
  });

  const handoverMode = ref<'new' | 'replace'>('new');
  const handoverFile = ref<File>();
  const handoverFileInput = ref<HTMLInputElement>();
  const handoverFileInputKey = ref(0);
  const handoverForm = reactive({
    name: '',
    code: '',
  });
  const handoverTargetProjectId = ref('');
  const handoverDecryptionKey = ref('');
  const handoverOverrideEnvironment = ref(true);
  const handoverErrors = reactive({
    file: '',
    name: '',
    code: '',
    targetProject: '',
  });
  const handoverSubmitError = ref('');

  const targetOptions = computed(() =>
    props.targetProjects.map((project) => ({
      value: project.id,
      label: project.name,
      description: project.code,
    }))
  );

  function resetState() {
    handoverMode.value = 'new';
    handoverFile.value = undefined;
    handoverFileInputKey.value += 1;
    handoverForm.name = '';
    handoverForm.code = '';
    handoverTargetProjectId.value = '';
    handoverDecryptionKey.value = '';
    handoverOverrideEnvironment.value = true;
    handoverErrors.file = '';
    handoverErrors.name = '';
    handoverErrors.code = '';
    handoverErrors.targetProject = '';
    handoverSubmitError.value = '';
  }

  watch(
    () => props.open,
    (open) => {
      resetState();
      if (!open) {
        handoverSubmitError.value = '';
      }
    }
  );

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && operating.value) {
      return;
    }
    emit('update:open', nextOpen);
  }

  function setHandoverMode(replace: boolean) {
    handoverMode.value = replace ? 'replace' : 'new';
    handoverErrors.name = '';
    handoverErrors.code = '';
    handoverErrors.targetProject = '';
  }

  function setHandoverFile(file?: File) {
    if (!file) {
      return;
    }
    if (!isJsonHandoverFile(file)) {
      handoverErrors.file = t('project.handoverFileInvalid');
      return;
    }
    handoverFile.value = file;
    handoverErrors.file = '';
  }

  function handleHandoverFile(event: Event) {
    setHandoverFile((event.target as HTMLInputElement).files?.[0]);
  }

  function handleHandoverFileDrop(event: DragEvent) {
    if (operating.value) {
      return;
    }
    setHandoverFile(event.dataTransfer?.files?.[0]);
  }

  function selectHandoverFile() {
    if (operating.value || !handoverFileInput.value) {
      return;
    }
    handoverFileInput.value.value = '';
    handoverFileInput.value.click();
  }

  function clearHandoverFile() {
    handoverFile.value = undefined;
    handoverFileInputKey.value += 1;
    handoverErrors.file = '';
  }

  function validate(): boolean {
    handoverErrors.file = handoverFile.value ? '' : t('project.handoverFileRequired');
    if (handoverMode.value === 'new') {
      handoverErrors.name = validateProjectName(handoverForm.name, t('project.nameRequired'));
      handoverErrors.code = validateProjectCode(handoverForm.code, t('project.codeInvalid'));
      handoverErrors.targetProject = '';
    } else {
      handoverErrors.name = '';
      handoverErrors.code = '';
      handoverErrors.targetProject = handoverTargetProjectId.value
        ? ''
        : t('project.handoverTargetRequired');
    }
    return (
      !handoverErrors.file &&
      !handoverErrors.name &&
      !handoverErrors.code &&
      !handoverErrors.targetProject &&
      Boolean(handoverFile.value)
    );
  }

  async function handleImport() {
    if (operating.value) {
      return;
    }
    handoverSubmitError.value = '';
    if (!validate() || !handoverFile.value) {
      return;
    }
    const mode = handoverMode.value;
    const file = handoverFile.value;
    const decryptionKey = handoverOverrideEnvironment.value
      ? handoverDecryptionKey.value.trim()
      : undefined;
    try {
      await executeOp(async () => {
        const project = await projectApi.importHandover(file, {
          mode,
          name: mode === 'new' ? handoverForm.name.trim() : undefined,
          code: mode === 'new' ? handoverForm.code.trim() : undefined,
          targetProjectId: mode === 'replace' ? handoverTargetProjectId.value : undefined,
          decryptionKey,
          overrideEnvironment: handoverOverrideEnvironment.value,
        });
        if (mode === 'replace') {
          initializationStore.clear(project.id);
        }
        await projectStore.fetchProjects();
        projectStore.setActiveProject(project.id);
        if (!active) {
          return;
        }
        toast.success(t('project.handoverImported'));
        emit('update:open', false);
        emit('imported', project);
      });
    } catch (error: unknown) {
      if (!active) {
        return;
      }
      handoverSubmitError.value =
        error instanceof Error ? error.message : t('project.handoverImportFailed');
    }
  }
</script>
