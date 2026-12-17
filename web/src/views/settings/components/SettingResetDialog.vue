<template>
  <AppDialog
    :open="open"
    :title="t('settings.resetDialog.title')"
    width-class="w-[min(420px,calc(100vw-32px))]"
    @update:open="handleOpenChange"
  >
    <div class="space-y-2">
      <p class="text-sm text-muted-foreground">{{ t('settings.resetDialog.description') }}</p>
      <p v-if="settingKey" class="break-all text-sm text-foreground">
        {{ t('settings.resetDialog.confirmKey', { key: settingKey }) }}
      </p>
    </div>
    <template #footer>
      <AppDialogActions
        :busy="busy"
        variant="destructive"
        :confirm-label="t('common.reset')"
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
    settingKey: string;
    busy: boolean;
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
