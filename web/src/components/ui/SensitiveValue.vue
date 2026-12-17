<template>
  <div class="flex min-w-0 flex-1 items-start gap-2">
    <span class="min-w-0 whitespace-pre-wrap break-all">
      {{ isVisible ? value : mask }}
    </span>
    <button
      type="button"
      class="shrink-0 p-0.5 text-muted-foreground transition-colors hover:text-foreground"
      :aria-label="toggleLabel"
      :title="toggleLabel"
      :aria-pressed="isVisible"
      @click="isVisible = !isVisible"
    >
      <EyeOff v-if="isVisible" class="size-4" aria-hidden="true" />
      <Eye v-else class="size-4" aria-hidden="true" />
    </button>
  </div>
</template>

<script setup lang="ts">
  import { Eye, EyeOff } from '@lucide/vue';
  import { computed, ref, watch } from 'vue';
  import { useI18n } from 'vue-i18n';

  const props = withDefaults(
    defineProps<{
      value: string;
      label: string;
      mask?: string;
      showLabel?: string;
      hideLabel?: string;
    }>(),
    { mask: '********' }
  );

  const { t } = useI18n();
  const isVisible = ref(false);
  const toggleLabel = computed(() => {
    if (isVisible.value) {
      return props.hideLabel || t('common.hideTarget', { label: props.label });
    }
    return props.showLabel || t('common.showTarget', { label: props.label });
  });

  watch(
    () => props.value,
    () => {
      isVisible.value = false;
    }
  );
</script>
