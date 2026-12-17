<template>
  <AppDialog
    :open="open"
    :title="t('assistant.deleteTitle')"
    width-class="w-[min(420px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <p class="text-sm text-foreground">
      {{
        conversationTitle
          ? t('assistant.deleteConfirm', { title: conversationTitle })
          : t('assistant.deleteDescription')
      }}
    </p>
    <p v-if="submitError" class="app-field-error mt-3" role="alert">
      {{ submitError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="busy"
        :confirm-label="t('common.delete')"
        variant="destructive"
        @cancel="handleOpenChange(false)"
        @confirm="handleConfirm"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';

  const props = defineProps<{
    open: boolean;
    conversationTitle?: string;
    busy: boolean;
    submitError?: string;
  }>();

  const emit = defineEmits<{
    'update:open': [value: boolean];
    confirm: [];
  }>();

  const { t } = useI18n();

  function handleOpenChange(nextOpen: boolean) {
    if (!nextOpen && props.busy) {
      return;
    }
    emit('update:open', nextOpen);
  }

  function handleConfirm() {
    if (props.busy) {
      return;
    }
    emit('confirm');
  }
</script>
