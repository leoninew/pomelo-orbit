<template>
  <DropdownMenuSeparator class="mx-2 my-1 h-px bg-border" v-bind="$attrs" />
</template>

<script setup lang="ts">
  import { DropdownMenuSeparator } from 'reka-ui';

  defineOptions({
    inheritAttrs: false,
  });
</script>
