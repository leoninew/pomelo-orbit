<template>
  <AppDialog
    :open="open"
    :title="t('application.detail.dialog.forkVersion')"
    width-class="w-[min(420px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <form class="space-y-3" novalidate @submit.prevent="submit">
      <button type="submit" class="sr-only" aria-hidden="true" tabindex="-1" />
      <div class="space-y-1.5">
        <label for="version-fork-label" class="app-field-label block">
          {{ t('application.detail.fields.versionLabel') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="version-fork-label"
          v-model="label"
          type="text"
          :class="labelError ? 'app-input-error' : ''"
          :placeholder="t('application.detail.placeholders.versionLabel')"
          :aria-invalid="labelError ? 'true' : undefined"
          :aria-describedby="labelError ? 'version-fork-label-error' : undefined"
          @input="labelError = ''"
        />
        <p v-if="labelError" id="version-fork-label-error" class="app-field-error" role="alert">
          {{ labelError }}
        </p>
      </div>
      <p v-if="submitError" class="app-field-error" role="alert">
        {{ submitError }}
      </p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="isBusy"
        :confirm-label="t('common.copy')"
        @cancel="close"
        @confirm="submit"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { applicationApi } from '@/api/application/application';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';
  import { useToast } from '@/composables/useToast';
  import type { VersionResp } from '@/gen/proto/orbit/v1/application/version';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      projectId: string | null;
      version: VersionResp | undefined;
      busy?: boolean;
    }>(),
    {
      busy: false,
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
    'update:busy': [busy: boolean];
    forked: [version: VersionResp];
  }>();

  const { t } = useI18n();
  const toast = useToast();

  const saving = ref(false);
  const label = ref('');
  const labelError = ref('');
  const submitError = ref('');

  const isBusy = computed(() => saving.value || props.busy);

  watch(
    () => [props.open, props.version] as const,
    ([open, version]) => {
      labelError.value = '';
      submitError.value = '';
      if (open) {
        label.value = version ? `${version.label}-copy` : '';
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
    const target = props.version;
    if (!target || isBusy.value) {
      return;
    }
    submitError.value = '';
    const trimmedLabel = label.value.trim();
    labelError.value = trimmedLabel ? '' : t('application.validation.versionLabelRequired');
    if (labelError.value) {
      return;
    }
    if (!props.projectId) {
      submitError.value = t('application.toast.selectProjectRequired');
      return;
    }
    saving.value = true;
    emit('update:busy', true);
    try {
      const created = await applicationApi.forkVersion(props.projectId, target.id, {
        label: trimmedLabel,
      });
      emit('forked', created);
      emit('update:open', false);
      toast.success(t('application.toast.forkSuccess'));
    } catch (error) {
      submitError.value =
        error instanceof Error ? error.message : t('application.toast.forkFailed');
    } finally {
      saving.value = false;
      emit('update:busy', false);
    }
  }
</script>
