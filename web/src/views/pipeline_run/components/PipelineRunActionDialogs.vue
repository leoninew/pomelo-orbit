<template>
  <AppDialog
    :open="cancelOpen"
    :title="t('pipelineRun.confirmCancel')"
    width-class="w-[min(420px,calc(100vw-32px))]"
    @update:open="handleCancelOpenChange"
  >
    <p class="text-sm text-foreground">{{ t('pipelineRun.cancelConfirm') }}</p>
    <p v-if="cancelError" class="app-field-error mt-3" role="alert">
      {{ cancelError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="canceling"
        variant="destructive"
        @cancel="handleCancelOpenChange(false)"
        @confirm="emit('confirm-cancel')"
      />
    </template>
  </AppDialog>

  <AppDialog
    :open="deleteOpen"
    :title="t('pipelineRun.confirmDelete')"
    width-class="w-[min(420px,calc(100vw-32px))]"
    @update:open="handleDeleteOpenChange"
  >
    <p class="text-sm text-foreground">
      {{ t('pipelineRun.deleteConfirm', { id: runId }) }}
    </p>
    <p v-if="deleteError" class="app-field-error mt-3" role="alert">
      {{ deleteError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="deleting"
        :confirm-label="t('common.delete')"
        variant="destructive"
        @cancel="handleDeleteOpenChange(false)"
        @confirm="emit('confirm-delete')"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';

  const props = defineProps<{
    cancelOpen: boolean;
    deleteOpen: boolean;
    runId: string;
    canceling: boolean;
    deleting: boolean;
    cancelError: string;
    deleteError: string;
  }>();

  const emit = defineEmits<{
    'update:cancel-open': [open: boolean];
    'update:delete-open': [open: boolean];
    'confirm-cancel': [];
    'confirm-delete': [];
  }>();

  const { t } = useI18n();

  function handleCancelOpenChange(open: boolean) {
    if (!open && props.canceling) {
      return;
    }
    emit('update:cancel-open', open);
  }

  function handleDeleteOpenChange(open: boolean) {
    if (!open && props.deleting) {
      return;
    }
    emit('update:delete-open', open);
  }
</script>
