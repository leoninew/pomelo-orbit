<template>
  <div class="flex shrink-0 items-center gap-1">
    <AppTooltip v-if="state?.gap || state?.truncated" :content="historyMessage">
      <span
        tabindex="0"
        class="inline-flex size-8 items-center justify-center rounded text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        role="img"
        :aria-label="historyMessage"
      >
        <Info class="size-4" aria-hidden="true" />
      </span>
    </AppTooltip>
    <button
      type="button"
      class="app-icon-button"
      :title="t('logs.find')"
      :aria-label="t('logs.find')"
      @click="emit('find')"
    >
      <Search class="size-4" aria-hidden="true" />
    </button>
    <button
      type="button"
      class="app-icon-button"
      :title="t(state?.follow ? 'logs.stopFollowing' : 'logs.follow')"
      :aria-label="t(state?.follow ? 'logs.stopFollowing' : 'logs.follow')"
      :aria-pressed="Boolean(state?.follow)"
      :disabled="!state"
      @click="emit('follow')"
    >
      <ArrowDownToLine v-if="state?.follow" class="size-4" aria-hidden="true" />
      <Pause v-else class="size-4" aria-hidden="true" />
    </button>
  </div>
</template>

<script setup lang="ts">
  import { ArrowDownToLine, Info, Pause, Search } from '@lucide/vue';
  import { computed } from 'vue';
  import { useI18n } from 'vue-i18n';
  import AppTooltip from '@/components/ui/AppTooltip.vue';
  import type { LogState } from '@/composables/useLogStream';

  const props = defineProps<{ state?: LogState }>();
  const emit = defineEmits<{ find: []; follow: [] }>();
  const { t } = useI18n();
  const historyMessage = computed(() => (props.state?.gap ? t('logs.gap') : t('logs.truncated')));
</script>
