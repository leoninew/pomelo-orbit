<template>
  <ToolbarRoot v-bind="$attrs">
    <slot />
  </ToolbarRoot>
</template>

<script setup lang="ts">
  import { ToolbarRoot } from 'reka-ui';

  defineOptions({
    inheritAttrs: false,
  });
</script>
