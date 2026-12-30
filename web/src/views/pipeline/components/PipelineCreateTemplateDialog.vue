<template>
  <AppDialog
    :open="open"
    :title="t('pipeline.createTemplateTitle')"
    :busy="busy"
    @update:open="emit('update:open', $event)"
  >
    <form class="space-y-4" novalidate @submit.prevent="emit('submit')">
      <div class="space-y-1.5">
        <label for="pipeline-create-name" class="app-field-label block">
          {{ t('common.name') }}
          <span class="text-destructive">*</span>
        </label>
        <AppInput
          id="pipeline-create-name"
          :model-value="name"
          :disabled="busy"
          :class="nameError ? 'app-input-error' : ''"
          :aria-invalid="nameError ? 'true' : undefined"
          :aria-describedby="nameError ? 'pipeline-create-name-error' : undefined"
          @update:model-value="emit('update:name', String($event ?? ''))"
          @input="emit('clear-name-error')"
        />
        <p v-if="nameError" id="pipeline-create-name-error" class="app-field-error" role="alert">
          {{ nameError }}
        </p>
      </div>
      <div class="space-y-1.5">
        <label for="pipeline-create-description" class="app-field-label block">
          {{ t('pipeline.fields.description') }}
        </label>
        <AppInput
          id="pipeline-create-description"
          :model-value="description"
          :disabled="busy"
          @update:model-value="emit('update:description', String($event ?? ''))"
        />
      </div>
      <p v-if="submitError" class="app-field-error" role="alert">{{ submitError }}</p>
    </form>
    <template #footer>
      <AppDialogActions
        :busy="busy"
        @cancel="emit('update:open', false)"
        @confirm="emit('submit')"
      />
    </template>
  </AppDialog>
</template>

<script setup lang="ts">
  import { useI18n } from 'vue-i18n';
  import AppDialog from '@/components/ui/AppDialog.vue';
  import AppDialogActions from '@/components/ui/AppDialogActions.vue';
  import AppInput from '@/components/ui/AppInput.vue';

  defineProps<{
    open: boolean;
    name: string;
    description: string;
    nameError: string;
    submitError: string;
    busy: boolean;
  }>();

  const emit = defineEmits<{
    'update:open': [open: boolean];
    'update:name': [value: string];
    'update:description': [value: string];
    'clear-name-error': [];
    submit: [];
  }>();

  const { t } = useI18n();
</script>
