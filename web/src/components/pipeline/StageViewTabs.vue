<template>
  <div
    role="tablist"
    :aria-label="t('stageView.ariaLabel')"
    class="mb-4 flex border-b border-border"
  >
    <button
      v-for="tab in tabs"
      :key="tab.value"
      role="tab"
      type="button"
      :aria-selected="modelValue === tab.value"
      class="app-tab"
      @click="emit('update:modelValue', tab.value)"
    >
      {{ tab.label }}
    </button>
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';

  type ViewMode = 'list' | 'dag';

  defineProps<{ modelValue: ViewMode }>();

  const emit = defineEmits<{
    'update:modelValue': [value: ViewMode];
  }>();

  const { t } = useI18n();
  const tabs = computed(
    () =>
      [
        { value: 'list', label: t('stageView.table') },
        { value: 'dag', label: t('stageView.dag') },
      ] as const
  );
</script>
