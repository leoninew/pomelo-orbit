<template>
  <DropdownMenuRoot v-bind="$attrs" @update:open="emit('update:open', $event)">
    <DropdownMenuTrigger :class="triggerClass" :aria-label="triggerAriaLabel" :title="triggerTitle">
      <slot name="trigger" />
    </DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent
        :class="['app-popover-content overflow-y-auto', contentClass]"
        :side="side"
        :align="align"
        :side-offset="sideOffset"
        :collision-padding="collisionPadding"
      >
        <slot />
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
</template>

<script setup lang="ts">
  import {
    DropdownMenuContent,
    DropdownMenuPortal,
    DropdownMenuRoot,
    DropdownMenuTrigger,
  } from 'reka-ui';

  defineOptions({
    inheritAttrs: false,
  });

  withDefaults(
    defineProps<{
      triggerClass?: string | string[];
      triggerAriaLabel?: string;
      triggerTitle?: string;
      contentClass?: string | string[];
      side?: 'top' | 'right' | 'bottom' | 'left';
      align?: 'start' | 'center' | 'end';
      sideOffset?: number;
      collisionPadding?: number;
    }>(),
    {
      triggerClass: undefined,
      triggerAriaLabel: undefined,
      triggerTitle: undefined,
      contentClass: undefined,
      side: undefined,
      align: 'start',
      sideOffset: 8,
      collisionPadding: undefined,
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
  }>();
</script>
