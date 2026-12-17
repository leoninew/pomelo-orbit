<template>
  <AppDialog
    :open="deprecateOpen"
    :title="t('project.deprecateProject')"
    @update:open="handleDeprecateOpenChange"
  >
    <p class="text-sm text-foreground">
      {{ t('project.deprecateConfirmPrefix') }}
      <span>{{ deprecateProjectName }}</span>
      {{ t('project.deprecateConfirmSuffix') }}
    </p>
    <p v-if="deprecateError" class="app-field-error mt-3" role="alert">
      {{ deprecateError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="busy"
        variant="destructive"
        @cancel="handleDeprecateOpenChange(false)"
        @confirm="handleConfirmDeprecate"
      />
    </template>
  </AppDialog>

  <AppDialog
    :open="deleteOpen"
    :title="t('project.deleteProject')"
    @update:open="handleDeleteOpenChange"
  >
    <p class="text-sm text-foreground">
      {{ t('project.deleteConfirm', { name: deleteProjectName ?? '' }) }}
    </p>
    <p v-if="deleteError" class="app-field-error mt-3" role="alert">
      {{ deleteError }}
    </p>
    <template #footer>
      <AppDialogActions
        :busy="busy"
        variant="destructive"
        @cancel="handleDeleteOpenChange(false)"
        @confirm="handleConfirmDelete"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';

  const props = defineProps<{
    deprecateOpen: boolean;
    deleteOpen: boolean;
    deprecateProjectName?: string;
    deleteProjectName?: string;
    busy?: boolean;
    deprecateError?: string;
    deleteError?: string;
  }>();

  const emit = defineEmits<{
    'update:deprecate-open': [value: boolean];
    'update:delete-open': [value: boolean];
    'confirm-deprecate': [];
    'confirm-delete': [];
  }>();

  const { t } = useI18n();

  function handleDeprecateOpenChange(nextOpen: boolean) {
    if (!nextOpen && props.busy) {
      return;
    }
    emit('update:deprecate-open', nextOpen);
  }

  function handleDeleteOpenChange(nextOpen: boolean) {
    if (!nextOpen && props.busy) {
      return;
    }
    emit('update:delete-open', nextOpen);
  }

  function handleConfirmDeprecate() {
    if (props.busy) {
      return;
    }
    emit('confirm-deprecate');
  }

  function handleConfirmDelete() {
    if (props.busy) {
      return;
    }
    emit('confirm-delete');
  }
</script>
