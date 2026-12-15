<template>
  <AppBadge variant="status" :tone="appStatusTone(status)">
    {{ status }}
  </AppBadge>
</template>

<script setup lang="ts">
  import AppBadge from '@/components/ui/AppBadge.vue';
  import { appStatusTone } from '@/utils/status';

  defineProps<{ status: string }>();
</script>
