<template>
  <ToastProvider
    :label="t('toast.providerLabel')"
    swipe-direction="right"
    disable-swipe
    :duration="3000"
  >
    <ToastRoot
      v-for="toast in toasts"
      :key="toast.id"
      class="app-toast-root"
      :class="toastConfig[toast.type].className"
      :duration="toast.duration"
      @update:open="handleOpenChange(toast.id, $event)"
    >
      <component
        :is="toastConfig[toast.type].icon"
        class="mt-0.5 size-5 shrink-0"
        :class="toastConfig[toast.type].iconClass"
        aria-hidden="true"
      />
      <div class="min-w-0 flex-1">
        <ToastTitle class="text-sm font-normal">
          {{ toastConfig[toast.type].title }}
        </ToastTitle>
        <ToastDescription class="mt-1 text-sm leading-5 opacity-90">
          {{ toast.text }}
        </ToastDescription>
      </div>
      <ToastClose as-child>
        <button
          type="button"
          class="-mr-1 rounded p-1 opacity-70 transition-opacity hover:opacity-100"
          :aria-label="t('toast.close')"
        >
          <X class="size-4" aria-hidden="true" />
        </button>
      </ToastClose>
    </ToastRoot>
    <ToastViewport
      class="fixed bottom-4 left-4 right-4 z-[70] flex flex-col gap-2 outline-none md:left-auto md:right-4 md:w-96"
    />
  </ToastProvider>
</template>

<script setup lang="ts">
  import { AlertCircle, AlertTriangle, CheckCircle2, Info, X } from '@lucide/vue';
  import {
    ToastClose,
    ToastDescription,
    ToastProvider,
    ToastRoot,
    ToastTitle,
    ToastViewport,
  } from 'reka-ui';
  import { computed, type Component } from 'vue';
  import { useI18n } from 'vue-i18n';
  import { useToast, type ToastType } from '@/composables/useToast';

  const { toasts, remove } = useToast();
  const { t } = useI18n({ useScope: 'global' });

  const toastStyles = {
    success: {
      container:
        'border-[var(--orbit-signal-success-border)] bg-[var(--orbit-signal-success-soft)] text-[var(--orbit-signal-success-ink)]',
      icon: 'text-[var(--orbit-signal-success)]',
    },
    error: {
      container:
        'border-[var(--orbit-signal-danger-border)] bg-[var(--orbit-signal-danger-soft)] text-[var(--orbit-signal-danger-ink)]',
      icon: 'text-[var(--orbit-signal-danger)]',
    },
    warning: {
      container:
        'border-[var(--orbit-signal-warning-border)] bg-[var(--orbit-signal-warning-soft)] text-[var(--orbit-signal-warning-ink)]',
      icon: 'text-[var(--orbit-signal-warning)]',
    },
    info: {
      container:
        'border-[var(--orbit-signal-info-border)] bg-[var(--orbit-signal-info-soft)] text-[var(--orbit-signal-info-ink)]',
      icon: 'text-[var(--orbit-signal-info)]',
    },
  } as const;

  const toastConfig = computed<
    Record<
      ToastType,
      {
        title: string;
        icon: Component;
        className: string;
        iconClass: string;
      }
    >
  >(() => ({
    success: {
      title: t('toast.success'),
      icon: CheckCircle2,
      className: toastStyles.success.container,
      iconClass: toastStyles.success.icon,
    },
    error: {
      title: t('toast.error'),
      icon: AlertCircle,
      className: toastStyles.error.container,
      iconClass: toastStyles.error.icon,
    },
    warning: {
      title: t('toast.warning'),
      icon: AlertTriangle,
      className: toastStyles.warning.container,
      iconClass: toastStyles.warning.icon,
    },
    info: {
      title: t('toast.info'),
      icon: Info,
      className: toastStyles.info.container,
      iconClass: toastStyles.info.icon,
    },
  }));

  function handleOpenChange(id: number, open: boolean) {
    if (!open) {
      remove(id);
    }
  }
</script>
