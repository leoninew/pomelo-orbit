<template>
  <CollapsibleRoot
    :open="open"
    :disabled="disabled"
    v-bind="$attrs"
    @update:open="emit('update:open', $event)"
  >
    <CollapsibleTrigger :class="triggerClass">
      <slot name="trigger" :open="open" />
    </CollapsibleTrigger>
    <CollapsibleContent :class="contentClass">
      <slot />
    </CollapsibleContent>
  </CollapsibleRoot>
</template>

<script setup lang="ts">
  import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from 'reka-ui';

  defineOptions({
    inheritAttrs: false,
  });

  withDefaults(
    defineProps<{
      open: boolean;
      disabled?: boolean;
      triggerClass?: string | string[];
      contentClass?: string | string[];
    }>(),
    {
      disabled: false,
      triggerClass: undefined,
      contentClass: undefined,
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
  }>();
</script>
