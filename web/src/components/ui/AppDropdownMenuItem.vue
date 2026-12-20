<template>
  <DropdownMenuItem
    :disabled="disabled"
    class="app-option-item justify-start gap-2"
    v-bind="$attrs"
    @select="emit('select', $event)"
  >
    <slot />
  </DropdownMenuItem>
</template>

<script setup lang="ts">
  import { DropdownMenuItem } from 'reka-ui';

  defineOptions({
    inheritAttrs: false,
  });

  withDefaults(
    defineProps<{
      disabled?: boolean;
    }>(),
    {
      disabled: false,
    }
  );

  const emit = defineEmits<{
    select: [event: Event];
  }>();
</script>
