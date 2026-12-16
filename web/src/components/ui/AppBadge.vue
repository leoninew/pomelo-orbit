<template>
  <span :class="badgeClass" :data-tone="variant === 'status' ? tone : undefined">
    <span v-if="variant === 'status'" class="app-status-dot" aria-hidden="true" />
    <slot />
  </span>
</template>

<script lang="ts">
  export type BadgeTone = 'default' | 'primary' | 'success' | 'error' | 'warning' | 'info';
</script>

<script setup lang="ts">
  import { computed } from 'vue';

  interface Props {
    variant?: 'default' | 'status' | 'category' | 'pill';
    tone?: BadgeTone;
  }

  const props = withDefaults(defineProps<Props>(), {
    variant: 'default',
    tone: 'default',
  });

  const toneTextClasses: Record<BadgeTone, string> = {
    default: 'text-[var(--orbit-signal-neutral-ink)]',
    primary: 'text-[var(--workspace-brand-ink)]',
    success: 'text-[var(--orbit-signal-success-ink)]',
    error: 'text-[var(--orbit-signal-danger-ink)]',
    warning: 'text-[var(--orbit-signal-warning-ink)]',
    info: 'text-[var(--orbit-signal-info-ink)]',
  };

  const toneBgClasses: Record<BadgeTone, string> = {
    default: 'bg-[var(--orbit-signal-neutral-soft)]',
    primary: 'bg-[var(--workspace-brand-soft)]',
    success: 'bg-[var(--orbit-signal-success-soft)]',
    error: 'bg-[var(--orbit-signal-danger-soft)]',
    warning: 'bg-[var(--orbit-signal-warning-soft)]',
    info: 'bg-[var(--orbit-signal-info-soft)]',
  };

  const badgeClass = computed(() => {
    if (props.variant === 'status') {
      return 'app-status-badge';
    }

    const base =
      'inline-flex items-center gap-1.5 whitespace-nowrap rounded py-0.5 text-sm leading-5 font-normal';

    const variants = {
      default: 'px-2',
      category: '',
      pill: 'rounded-full px-2',
    };

    const background = props.variant === 'category' ? '' : toneBgClasses[props.tone];
    return [base, variants[props.variant], toneTextClasses[props.tone], background]
      .filter(Boolean)
      .join(' ');
  });
</script>
