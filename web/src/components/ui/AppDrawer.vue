<template>
  <DialogRoot v-model:open="openModel">
    <DialogPortal>
      <DialogOverlay class="app-dialog-overlay" />
      <DialogContent
        v-bind="contentA11yAttrs"
        :class="['app-drawer-content', widthClass, contentClass]"
        @open-auto-focus.prevent
        @close-auto-focus.prevent
      >
        <div :class="headerClass">
          <div class="min-w-0">
            <DialogTitle class="break-words text-base font-medium text-foreground">
              <slot name="title">{{ title }}</slot>
            </DialogTitle>
            <DialogDescription v-if="description" class="mt-1 text-sm text-muted-foreground">
              {{ description }}
            </DialogDescription>
            <slot name="description" />
          </div>
          <div class="flex shrink-0 items-center gap-2">
            <slot name="actions" />
            <DialogClose as-child>
              <button
                type="button"
                class="app-icon-button shrink-0"
                :aria-label="t('common.close')"
                :title="t('common.close')"
              >
                <X class="size-4" aria-hidden="true" />
              </button>
            </DialogClose>
          </div>
        </div>
        <div :class="bodyClass">
          <slot />
        </div>
        <div
          v-if="$slots.footer"
          class="flex shrink-0 flex-wrap justify-end gap-2 border-t border-border px-6 py-5"
        >
          <slot name="footer" />
        </div>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<script setup lang="ts">
  import { X } from '@lucide/vue';
  import { computed, useSlots } from 'vue';
  import { useI18n } from 'vue-i18n';
  import {
    DialogClose,
    DialogContent,
    DialogDescription,
    DialogOverlay,
    DialogPortal,
    DialogRoot,
    DialogTitle,
  } from 'reka-ui';

  const props = withDefaults(
    defineProps<{
      open: boolean;
      title: string;
      description?: string;
      widthClass?: string;
      headerClass?: string;
      bodyClass?: string;
      contentClass?: string;
    }>(),
    {
      description: '',
      widthClass: 'w-[min(720px,100vw)]',
      headerClass:
        'flex shrink-0 items-center justify-between gap-4 border-b border-border px-6 py-5',
      bodyClass: 'min-h-0 flex-1 overflow-y-auto px-6 py-4',
      contentClass: '',
    }
  );

  const emit = defineEmits<{
    'update:open': [open: boolean];
  }>();

  const slots = useSlots();
  const { t } = useI18n({ useScope: 'global' });
  const openModel = computed({
    get: () => props.open,
    set: (value) => emit('update:open', value),
  });
  const contentA11yAttrs = computed(() =>
    props.description || slots.description ? {} : { 'aria-describedby': undefined }
  );
</script>
