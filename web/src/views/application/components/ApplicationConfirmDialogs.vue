<template>
  <AppDialog
    v-if="!versionsOnly"
    :open="deleteAppOpen"
    :title="t('application.detail.dialog.confirmDelete')"
    :busy="busy"
    width-class="w-[min(420px,calc(100vw-32px))]"
    @update:open="emit('update:delete-app-open', $event)"
  >
    <p class="mb-4 text-sm text-muted-foreground">
      {{
        t('application.detail.dialog.deleteApplicationConfirm', {
          name: applicationName || '-',
        })
      }}
    </p>
    <p v-if="deleteAppError" class="app-field-error mt-3" role="alert">
      {{ deleteAppError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="busy"
        :confirm-label="t('common.delete')"
        variant="destructive"
        @cancel="emit('update:delete-app-open', false)"
        @confirm="emit('confirm-delete-app')"
      />
    </template>
  </AppDialog>

  <AppDialog
    :open="deleteVersionOpen"
    :title="t('application.detail.dialog.deleteVersion')"
    :busy="busy"
    width-class="w-[min(420px,calc(100vw-32px))]"
    @update:open="emit('update:delete-version-open', $event)"
  >
    <p class="text-sm text-muted-foreground">
      {{
        t('application.detail.dialog.deleteVersionConfirm', {
          label: pendingVersionLabel || '-',
        })
      }}
    </p>
    <p v-if="deleteVersionError" class="app-field-error" role="alert">
      {{ deleteVersionError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="busy"
        :confirm-label="t('common.delete')"
        variant="destructive"
        @cancel="emit('update:delete-version-open', false)"
        @confirm="emit('confirm-delete-version')"
      />
    </template>
  </AppDialog>

  <AppDialog
    :open="deleteComponentOpen"
    :title="t('application.componentDetail.actions.delete')"
    :busy="busy"
    width-class="w-[min(420px,calc(100vw-32px))]"
    @update:open="emit('update:delete-component-open', $event)"
  >
    <p class="text-sm text-muted-foreground">
      {{
        t('application.componentDetail.deleteDescription', {
          name: pendingComponentName || '-',
        })
      }}
    </p>
    <p v-if="deleteComponentError" class="app-field-error mt-3" role="alert">
      {{ deleteComponentError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="busy"
        :confirm-label="t('common.delete')"
        variant="destructive"
        @cancel="emit('cancel-delete-component')"
        @confirm="emit('confirm-delete-component')"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';

  defineProps<{
    versionsOnly: boolean;
    busy: boolean;
    deleteAppOpen: boolean;
    applicationName?: string;
    deleteAppError: string;
    deleteVersionOpen: boolean;
    pendingVersionLabel?: string;
    deleteVersionError: string;
    deleteComponentOpen: boolean;
    pendingComponentName?: string;
    deleteComponentError: string;
  }>();

  const emit = defineEmits<{
    'update:delete-app-open': [open: boolean];
    'confirm-delete-app': [];
    'update:delete-version-open': [open: boolean];
    'confirm-delete-version': [];
    'update:delete-component-open': [open: boolean];
    'cancel-delete-component': [];
    'confirm-delete-component': [];
  }>();

  const { t } = useI18n();
</script>
