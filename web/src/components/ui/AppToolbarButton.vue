<template>
  <ToolbarButton v-bind="$attrs">
    <slot />
  </ToolbarButton>
</template>

<script setup lang="ts">
  import { ToolbarButton } from 'reka-ui';

  defineOptions({
    inheritAttrs: false,
  });
</script>
