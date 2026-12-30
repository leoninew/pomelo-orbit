<template>
  <div class="flex flex-wrap items-center justify-end gap-2">
    <button type="button" class="app-button" :disabled="saving" @click="emit('cancel')">
      {{ t('common.cancel') }}
    </button>
    <button type="button" class="app-button" :disabled="disabled" @click="emit('save')">
      <LoaderCircle
        v-if="saving && submitAction === 'save'"
        class="size-4 animate-spin"
        aria-hidden="true"
      />
      {{ t('route.actions.save') }}
    </button>
    <button type="button" class="app-button-primary" :disabled="disabled" @click="emit('sync')">
      <LoaderCircle
        v-if="saving && submitAction === 'saveAndSync'"
        class="size-4 animate-spin"
        aria-hidden="true"
      />
      {{ t('route.actions.saveAndSync') }}
    </button>
  </div>
</template>

<script setup lang="ts">
  import { LoaderCircle } from '@lucide/vue';
  import { useI18n } from 'vue-i18n';

  defineProps<{
    saving: boolean;
    disabled: boolean;
    submitAction: 'save' | 'saveAndSync';
  }>();

  const emit = defineEmits<{
    cancel: [];
    save: [];
    sync: [];
  }>();

  const { t } = useI18n();
</script>
